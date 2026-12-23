# 05 · Tool 与工具调用

> 目标：用 `utils.InferTool` 把普通 Go 函数包装成 `InvokableTool`，通过 `ToolCallingChatModel.WithTools` 绑定给模型，再手写一遍“模型请求工具 → 本地执行 → `ToolMessage` 回填 → 模型回答”的闭环。

配套讲义：[web/05-tools.html](../../web/05-tools.html)

## 启动练习

在练习册根目录的 `.env` 中配置（格式 `KEY=VALUE`）：

```dotenv
DEEPSEEK_API_KEY=sk-xxxx
```

启动服务：

```bash
cd exercises/05-tools
go run .
```

终端会输出讲义链接，点击打开讲义，再点右下角「问 Eino」即可对话；本课侧边栏走 `POST /api/chat`，
服务端已经给模型绑定了 `calculator` 工具，问“23 乘 47 等于多少？”即可触发工具调用。

本课还提供一个演示页：启动服务后打开 `http://127.0.0.1:8080/tool-demo.html`，
可以看到每次工具调用的名称、参数、结果，以及最终回复。

## 本课接口

| 接口 | 作用 |
|---|---|
| `POST /api/chat` | 跑完工具调用闭环，返回最终回复、工具调用轨迹与模型轮数（侧边栏与演示页共用） |

请求体格式与第 01–04 课一致：

```json
{
  "messages": [
    {"role": "user", "content": "请用 calculator 工具算一下 23 乘 47 等于多少。"}
  ]
}
```

`messages` 的最后一条必须是当前提问（`user`），可携带前面的 `user` / `assistant` 历史；
服务端会在最前面补上固定的 system 提示。

响应在 `reply` 之外多出 `tool_calls` 和 `rounds`：

```json
{
  "reply": "23 乘 47 等于 1081。",
  "tool_calls": [
    {
      "id": "call_0_...",
      "name": "calculator",
      "arguments": "{\"a\":23,\"b\":47,\"op\":\"multiply\"}",
      "result": "1081"
    }
  ],
  "rounds": 2
}
```

没有触发工具调用时，`tool_calls` 会省略，`rounds` 为 `1`。

```bash
# 触发一次真实工具调用（配置了 Key 并启动服务后）
curl -s http://127.0.0.1:8080/api/chat \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"请用 calculator 工具算一下 23 乘 47 等于多少。"}]}'
```

## 代码走读

### 走读一：定义工具并绑定给模型

`tool.go` 用结构体标签描述工具参数，再通过 `utils.InferTool` 生成可执行的 `InvokableTool`：

```go
type calculatorInput struct {
    A  float64 `json:"a" jsonschema:"required" jsonschema_description:"左操作数"`
    B  float64 `json:"b" jsonschema:"required" jsonschema_description:"右操作数"`
    Op string  `json:"op" jsonschema:"required,enum=add,enum=subtract,enum=multiply,enum=divide" jsonschema_description:"运算类型：add 加、subtract 减、multiply 乘、divide 除"`
}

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
```

- `utils.InferTool[T, D]` 从 `T` 的字段和标签推断参数 JSON Schema；调用时模型给的 JSON 参数会自动解码进 `T`，函数返回值 `D` 转成字符串（`string` 原样返回，其他类型 JSON 编码）。
- `tool.BaseTool` 只有 `Info(ctx) (*schema.ToolInfo, error)`，返回工具名、描述和 `ParamsOneOf` 参数 Schema；只把 `BaseTool` 交给模型时，模型能生成调用请求，但工具还不能执行。
- `tool.InvokableTool` 在 `BaseTool` 之上增加 `InvokableRun(ctx, argumentsInJSON string, opts ...tool.Option) (string, error)`，由调用方按模型给出的参数 JSON 执行工具。
- `tool.StreamableTool` 把执行方法换成 `StreamableRun(...) (*schema.StreamReader[string], error)`，用于流式返回结果的工具，通常配合 `utils.InferStreamTool` 使用。

`tool.go` 的 `bindTool` 通过 `ToolCallingChatModel.WithTools` 绑定工具，`main.go` 调用它：

```go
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
```

- `model.ToolCallingChatModel.WithTools(tools)` 返回带工具的新模型实例，原实例不变，可安全共享与派生不同工具集。
- 已弃用的 `ChatModel.BindTools` 会就地修改模型实例，并发请求下容易出现工具列表互相覆盖。

### 补充：`model.WithTools(toolInfos)` 是什么、怎么用

`model.WithTools(toolInfos)` 是 `components/model` 包里的函数，签名是
`func WithTools(tools []*schema.ToolInfo) Option`：它返回一个**调用期选项** `model.Option`，
不是模型实例，也不是模型接口上的方法。把它和消息一起传给 `Generate` / `Stream`，模型实现
（例如 DeepSeek 组件）会通过 `model.GetCommonOptions` 合并选项，把 `Options.Tools` 转成这次请求的
工具列表：

```go
info, err := calcTool.Info(ctx)
if err != nil {
    return err
}
toolInfos := []*schema.ToolInfo{info}

// 方式 A：模型实例绑定（本课 main.go 的做法）。
// bound 是带工具的新实例，适合工具集合固定、反复调用的场景。
bound, err := baseModel.WithTools(toolInfos)
if err != nil {
    return err
}
reply, err := bound.Generate(ctx, messages)

// 方式 B：调用期选项，只为这一次请求提供工具，不派生也不修改模型。
// 适合按用户权限、租户或轮次动态决定工具集合。
reply, err = baseModel.Generate(ctx, messages, model.WithTools(toolInfos))

// Stream 同样接受 model.Option；拿到 ToolCalls 后的执行与回填流程不变。
reader, err := baseModel.Stream(ctx, messages, model.WithTools(toolInfos))
```

- `model.ToolCallingChatModel.WithTools(toolInfos)`（方法）返回新实例，绑定失败会返回 error。
- `model.WithTools(toolInfos)`（`model.Option`）不创建新实例，每次 `Generate` / `Stream` 都可以传不同的工具列表。
- 已弃用的 `ChatModel.BindTools` 会就地修改实例，并发下工具列表会互相覆盖。
- 调用期选项优先于实例绑定的工具：DeepSeek 组件检查 `options.Tools != nil` 后改用调用期的列表；不传选项时继续使用实例工具。
- `model.WithTools(nil)` 会把 `nil` 规范化为非 `nil` 的空切片，语义是“这次请求不提供工具”，可临时屏蔽实例上已绑定的工具。
- 它只负责把工具 Schema 告诉模型，不会执行工具；模型返回 `ToolCalls` 后仍要走下面的执行与 `ToolMessage` 回填。
- 可以和 `model.WithToolChoice(...)` 等调用期选项组合；后续 React / ADK 课程里也会看到框架内部用 `model.WithTools(toolInfos)` 传工具。
- 本课 `runWithTools` 的 `opts ...model.Option` 会把选项透传给每一轮 `Generate`，测试里有方式 B 的用例。

### 走读二：跑通工具调用闭环

`runWithTools` 循环“调用模型 → 执行工具 → 回填 `ToolMessage`”，直到模型不再返回 `ToolCalls`：

```go
for round := 1; round <= maxToolRounds; round++ {
    reply, err := chatModel.Generate(ctx, messages, opts...)
    if err != nil {
        return nil, fmt.Errorf("调用模型失败: %w", err)
    }
    if reply == nil {
        return nil, errors.New("模型返回了空消息")
    }
    if len(reply.ToolCalls) == 0 {
        return &toolRunResult{Reply: reply.Content, ToolCalls: traces, Rounds: round}, nil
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
```

- 模型决定调用工具时，`reply.Content` 通常为空，要读取 `reply.ToolCalls`：每个 `schema.ToolCall` 包含 `ID`、`Type` 和 `Function`（`Name` 是工具名，`Arguments` 是 JSON 字符串）。
- 必须先把这条带 `ToolCalls` 的 assistant 消息放回历史，再追加工具结果；一个 assistant 消息可以同时包含多个 `ToolCalls`。
- `runToolCall` 按 `Function.Name` 找到 `tool.InvokableTool`，把 `Function.Arguments` 原样交给 `InvokableRun`，返回字符串就是工具结果。
- `schema.ToolMessage(result, call.ID, schema.WithToolName(name))` 构造 `Role = schema.Tool` 的消息，`ToolCallID` 与调用 ID 一一对应，模型据此把结果和请求对上。
- 再次 `Generate` 时，模型同时看到“请求调用”和“工具结果”，不再产生 `ToolCalls` 时返回最终回答；`maxToolRounds` 防止无限循环。
- `runWithTools` 的 `opts ...model.Option` 原样透传给每一轮 `Generate`：使用实例绑定时不传；使用调用期 `model.WithTools(toolInfos)` 时作为 `opts` 传入即可。
- `/api/chat` 复用前几课的消息校验，把 `buildMessages` 的结果交给 `runWithTools`，响应附带 `tool_calls` 与 `rounds`；共享侧边栏只读 `reply`，演示页展示完整轨迹。

## 文件说明

| 文件 | 作用 |
|---|---|
| `main.go` | 加载 Key、构造 DeepSeek ChatModel 与 calculator 工具、绑定工具、启动 HTTP 服务 |
| `tool.go` | 工具参数结构与 `newCalculatorTool`、`bindTool`、`runWithTools` / `runToolCall` 闭环 |
| `server.go` | 请求校验、`buildMessages`、`/api/chat`、CORS |
| `tool_test.go` | Schema 推断、工具执行、返回新实例的 `WithTools`、调用期 `model.WithTools` 选项透传、多调用回填与错误路径测试（不联网） |
| `server_test.go` | `/api/chat` 工具闭环、普通回复、校验失败、工具失败与静态站点测试（不联网） |
| `main_test.go` | 空 Key 报错测试 + 真实 DeepSeek 工具调用冒烟测试（无 Key 或 `-short` 自动跳过） |
| `go.mod` / `go.sum` | 独立 module：`eino`、`eino-ext` 的 deepseek 组件、`gin`、`godotenv`；`replace` 指向本地 Eino 源码 |

## 测试

```bash
go test -short ./...   # 只跑校验测试，不调用真实 API
go test ./...          # 额外真实调用一次 DeepSeek，验证 calculator 工具调用闭环
```

## 下一课

第 06 课「Model 组件进阶」：调用期 `model.Option`、`ToolCallingChatModel`、
`AgenticModel` / `AgenticMessage`，以及重试 / 失败切换等模型封装。
