package main

import (
	"context"
	"errors"
	"fmt"

	"github.com/cloudwego/eino/components/model"
	"github.com/cloudwego/eino/components/tool"
	"github.com/cloudwego/eino/schema"
)

type toolCallTrace struct {
	ID        string `json:"id"`
	Name      string `json:"name"`
	Arguments string `json:"arguments"`
	Result    string `json:"result"`
}

type chatRunResult struct {
	Reply     string
	ToolCalls []toolCallTrace
	Rounds    int
}

// runChat 用同一份调用期选项跑完工具调用闭环：
// 每轮都把这些 model.Option 传给 Generate，工具列表与生成参数都随请求生效。
func runChat(
	ctx context.Context,
	chatModel model.BaseChatModel,
	tools map[string]tool.InvokableTool,
	messages []*schema.Message,
	opts ...model.Option,
) (*chatRunResult, error) {
	messages = append([]*schema.Message(nil), messages...)
	var traces []toolCallTrace

	for round := 1; round <= maxToolRounds; round++ {
		roundOpts := opts
		if round > 1 {
			// 第一轮已经拿到工具请求，后续轮次不再强制调用工具，避免无限循环。
			roundOpts = append(append([]model.Option(nil), opts...), model.WithToolChoice(schema.ToolChoiceAllowed))
		}

		reply, err := chatModel.Generate(ctx, messages, roundOpts...)
		if err != nil {
			return nil, fmt.Errorf("调用模型失败: %w", err)
		}
		if reply == nil {
			return nil, errors.New("模型返回了空消息")
		}

		if len(reply.ToolCalls) == 0 {
			return &chatRunResult{
				Reply:     reply.Content,
				ToolCalls: traces,
				Rounds:    round,
			}, nil
		}

		messages = append(messages, reply)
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
