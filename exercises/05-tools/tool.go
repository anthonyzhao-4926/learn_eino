package main

import (
	"context"
	"errors"
	"fmt"
	"strconv"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/components/tool/utils"
	"github.com/cloudwego/eino/schema"
)

const systemPrompt = "你是一个会使用工具的助手。遇到需要精确算术的问题时，先调用 calculator 工具，再根据工具返回的结果用中文简洁回答。"

const (
	maxRequestBodyBytes = 1 << 20 // 1 MiB：本课只处理文本消息
	maxHistoryMessages  = 100
	maxToolRounds       = 5 // 防止模型无限请求工具
)

// calculatorInput 是 calculator 工具的参数结构。
// utils.InferTool 会根据字段和标签推断出 JSON Schema 交给模型。
type calculatorInput struct {
	A  float64 `json:"a" jsonschema:"required" jsonschema_description:"左操作数"`
	B  float64 `json:"b" jsonschema:"required" jsonschema_description:"右操作数"`
	Op string  `json:"op" jsonschema:"required,enum=add,enum=subtract,enum=multiply,enum=divide" jsonschema_description:"运算类型：add 加、subtract 减、multiply 乘、divide 除"`
}

// newCalculatorTool 用 utils.InferTool 把一个普通 Go 函数包装成 InvokableTool：
// 模型给出的 JSON 参数会自动解码进 calculatorInput，返回值会作为工具结果字符串回填给模型。
func newCalculatorTool() (tool.InvokableTool, error) {
	return utils.InferTool(
		"calculator",
		"计算两个数字的加、减、乘、除；需要精确算术时使用。",
		func(_ context.Context, in calculatorInput) (string, error) {
			var result float64
			switch in.Op {
			case "add":
				result = in.A + in.B
			case "subtract":
				result = in.A - in.B
			case "multiply":
				result = in.A * in.B
			case "divide":
				if in.B == 0 {
					return "", errors.New("除数不能为 0")
				}
				result = in.A / in.B
			default:
				return "", fmt.Errorf("不支持的运算类型: %q", in.Op)
			}
			return strconv.FormatFloat(result, 'f', -1, 64), nil
		},
	)
}

// bindTool 把工具元信息绑定到模型上，返回一个带工具的新模型实例。
// 这里用 ToolCallingChatModel.WithTools，而不是已弃用的 ChatModel.BindTools：
// WithTools 不修改 base，多个请求可以安全地共享同一个 base 模型。
func bindTool(ctx context.Context, base model.ToolCallingChatModel, tl tool.BaseTool) (model.ToolCallingChatModel, error) {
	info, err := tl.Info(ctx)
	if err != nil {
		return nil, fmt.Errorf("读取工具信息失败: %w", err)
	}
	bound, err := base.WithTools([]*schema.ToolInfo{info})
	if err != nil {
		return nil, fmt.Errorf("绑定工具失败: %w", err)
	}
	return bound, nil
}

// toolCallTrace 记录一次工具调用的参数与结果，既方便页面展示，也方便测试断言。
type toolCallTrace struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Result    string `json:"result"`
}

type toolRunResult struct {
	Reply     string          `json:"reply"`
	ToolCalls []toolCallTrace `json:"tool_calls,omitempty"`
	Rounds    int             `json:"rounds"`
}

// runWithTools 跑完一次工具调用闭环：
// 模型请求工具 → 本地执行 → 把结果作为 ToolMessage 回填 → 再次调用模型，直到没有新的 ToolCalls。
// opts 会透传给每一轮 Generate，例如调用期传入 model.WithTools(toolInfos)。
func runWithTools(
	ctx context.Context,
	chatModel model.BaseChatModel,
	tools map[string]tool.InvokableTool,
	messages []*schema.Message,
	opts ...model.Option,
) (*toolRunResult, error) {
	// 复制一份历史，避免向调用方传入的切片追加时产生意外共享。
	messages = append([]*schema.Message(nil), messages...)
	var traces []toolCallTrace

	for round := 1; round <= maxToolRounds; round++ {
		reply, err := chatModel.Generate(ctx, messages, opts...)
		if err != nil {
			return nil, fmt.Errorf("调用模型失败: %w", err)
		}
		if reply == nil {
			return nil, errors.New("模型返回了空消息")
		}

		// 没有 ToolCalls 说明模型给出了最终文本回复，闭环结束。
		if len(reply.ToolCalls) == 0 {
			return &toolRunResult{
				Reply:     reply.Content,
				ToolCalls: traces,
				Rounds:    round,
			}, nil
		}

		// 1. 先把模型这条带 ToolCalls 的 assistant 消息放回历史。
		messages = append(messages, reply)

		// 2. 逐个执行工具，并把结果作为 ToolMessage 追加到历史。
		for _, call := range reply.ToolCalls {
			trace, err := runToolCall(ctx, tools, call)
			if err != nil {
				return nil, err
			}
			traces = append(traces, trace)
			messages = append(messages, schema.ToolMessage(
				trace.Result,
				call.ID,
				schema.WithToolName(call.Function.Name),
			))
		}
	}

	return nil, fmt.Errorf("工具调用超过最大轮数 %d", maxToolRounds)
}

// runToolCall 按名字找到工具并执行，arguments 是模型生成的 JSON 字符串。
func runToolCall(ctx context.Context, tools map[string]tool.InvokableTool, call schema.ToolCall) (toolCallTrace, error) {
	trace := toolCallTrace{
		ID:        call.ID,
		Name:      call.Function.Name,
		Arguments: call.Function.Arguments,
	}

	tl, ok := tools[call.Function.Name]
	if !ok {
		return trace, fmt.Errorf("未注册的工具: %q", call.Function.Name)
	}

	result, err := tl.InvokableRun(ctx, call.Function.Arguments)
	if err != nil {
		return trace, fmt.Errorf("执行工具 %s 失败: %w", call.Function.Name, err)
	}
	trace.Result = result
	return trace, nil
}
