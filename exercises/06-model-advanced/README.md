# 06 · Model 组件进阶

> 目标：掌握调用期 `model.Option`、`ToolCallingChatModel` / `AgenticModel` 接口族、`AgenticMessage` 的块结构，并手写一层重试 / 失败切换的模型封装。

配套讲义：[web/06-model-advanced.html](../../web/06-model-advanced.html)

## 启动练习

在练习册根目录的 `.env` 中配置（格式 `KEY=VALUE`）：

```dotenv
DEEPSEEK_API_KEY=sk-xxxx
```

启动服务：

```bash
cd exercises/06-model-advanced
go run .
```

终端会输出讲义链接，点击打开讲义，再点右下角「问 Eino」即可对话；本课侧边栏走
`POST /api/chat`，不带 `options` 时使用默认配置。启动后也可以打开
`http://127.0.0.1:8080/model-demo.html` 调整调用期选项并观察 `effective_options`。

## 本课接口

| 接口 | 作用 |
|---|---|
| `POST /api/chat` | 用请求里的 `options` 构造调用期选项，跑工具调用闭环，返回回复、生效选项与工具轨迹 |
| `POST /api/agentic` | 通过 `AgenticModel` 适配器调用模型，演示 `AgenticMessage` 形态 |

`POST /api/chat` 的请求：

```json
{
  "messages": [
    {"role": "user", "content": "请调用 char_count 工具统计文本 Eino 的字符数，然后回答。"}
  ],
  "options": {
    "temperature": 0.1,
    "max_tokens": 128,
    "top_p": 1,
    "stop": ["\n\n"],
    "tool_choice": "forced",
    "extra_fields": {"custom_flag": "demo"}
  }
}
```

- `messages` 的最后一条必须是 `user`，可携带前面的 `user` / `assistant` 历史；服务端会在最前面补上固定的 system 提示。
- `options` 可选。`temperature` 范围 `0–2`，`max_tokens` 范围 `1–8192`，`top_p` 范围 `0–1`；`stop` 最多 4 个、每个不超过 32 个字符；`tool_choice` 可为 `allowed` / `forced` / `forbidden`（默认 `allowed`）；`extra_fields` 会通过 `deepseek.WithExtraFields` 合并进请求顶层 JSON。

响应示例：

```json
{
  "reply": "Eino 有 4 个字符。",
  "effective_options": {
    "temperature": 0.1,
    "max_tokens": 128,
    "top_p": 1,
    "tool_choice": "forced",
    "tools": ["char_count"],
    "extra_fields": {"custom_flag": "demo"}
  },
  "tool_calls": [
    {
      "id": "call_0_...",
      "name": "char_count",
      "arguments": "{\"text\":\"Eino\"}",
      "result": "4"
    }
  ],
  "rounds": 2
}
```

`POST /api/agentic` 的请求：

```json
{
  "prompt": "用两句话介绍 Eino 的 AgenticModel。",
  "options": {"temperature": 0.2, "max_tokens": 128}
}
```

响应只有 `{"reply": "..."}`。Agentic 演示不带工具，请求里不能设置 `tool_choice=allowed/forced`。

```bash
# 带调用期选项触发一次工具调用
curl -s http://127.0.0.1:8080/api/chat \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"统计 Eino 的字符数"}],"options":{"temperature":0.1,"max_tokens":128,"tool_choice":"forced"}}'

# 演示 AgenticModel
curl -s http://127.0.0.1:8080/api/agentic \
  -H 'Content-Type: application/json' \
  -d '{"prompt":"用两句话介绍 Eino 的 AgenticModel。","options":{"temperature":0.2,"max_tokens":128}}'
```

## 代码走读

### 走读一：构造模型，准备调用期选项

`model.go` 构造 DeepSeek `ToolCallingChatModel`，并把请求里的 `modelSettings` 翻译成 `[]model.Option`：

```go
func newChatModel(ctx context.Context, apiKey string) (model.ToolCallingChatModel, error) {
    if strings.TrimSpace(apiKey) == "" {
        return nil, errors.New("DEEPSEEK_API_KEY 为空：请在练习册根目录 .env 中配置，或先 export DEEPSEEK_API_KEY")
    }
    return deepseek.NewChatModel(ctx, newDeepSeekConfig(apiKey))
}

func buildModelOptions(settings modelSettings, toolInfos []*schema.ToolInfo) ([]model.Option, effectiveOptions, error) {
    if err := validateModelSettings(settings, toolInfos); err != nil {
        return nil, effectiveOptions{}, err
    }
    temperature, maxTokens, topP := defaultTemperature, defaultMaxTokens, defaultTopP
    effective := effectiveOptions{Temperature: &temperature, MaxTokens: &maxTokens, TopP: &topP}
    var opts []model.Option
    if settings.Temperature != nil {
        t := *settings.Temperature
        opts = append(opts, model.WithTemperature(t))
        effective.Temperature = &t
    }
    if settings.MaxTokens != nil {
        n := *settings.MaxTokens
        opts = append(opts, model.WithMaxTokens(n))
        effective.MaxTokens = &n
    }
    if settings.TopP != nil {
        p := *settings.TopP
        opts = append(opts, model.WithTopP(p))
        effective.TopP = &p
    }
    if len(settings.Stop) > 0 {
        stop := append([]string(nil), settings.Stop...)
        opts = append(opts, model.WithStop(stop))
        effective.Stop = stop
    }
    if len(toolInfos) > 0 {
        opts = append(opts, model.WithTools(toolInfos))
        names := make([]string, 0, len(toolInfos))
        for _, info := range toolInfos {
            names = append(names, info.Name)
        }
        effective.Tools = names
    }
    choice := strings.ToLower(strings.TrimSpace(settings.ToolChoice))
    if choice == "" && len(toolInfos) > 0 {
        choice = string(schema.ToolChoiceAllowed)
    }
    if choice != "" {
        opts = append(opts, model.WithToolChoice(schema.ToolChoice(choice)))
        effective.ToolChoice = choice
    }
    if len(settings.ExtraFields) > 0 {
        opts = append(opts, deepseek.WithExtraFields(settings.ExtraFields))
        effective.ExtraFields = settings.ExtraFields
    }
    return opts, effective, nil
}
```

- `BaseModel[M]` 只有 `Generate` 与 `Stream` 两个方法，`M` 只能是 `*schema.Message` 或 `*schema.AgenticMessage`。
- `BaseChatModel = BaseModel[*schema.Message]`；`ToolCallingChatModel` 在此之上增加 `WithTools`，返回新实例；`AgenticModel = BaseModel[*schema.AgenticMessage]`，没有 `WithTools`，工具通过调用期 `model.WithTools` 传入。
- `model.Option` 是调用期选项：常用有 `WithTemperature`、`WithMaxTokens`、`WithTopP`、`WithStop`、`WithTools`、`WithToolChoice`。组件内部用 `model.GetCommonOptions(base, opts...)` 合并，后传的覆盖先传的；`WithTools(nil)` 会规范化为非 nil 空切片。
- 实现专属选项用 `model.WrapImplSpecificOptFn` 定义、`model.GetImplSpecificOptions` 读取；DeepSeek 的 `deepseek.WithExtraFields` 把字段合并进请求顶层 JSON，和通用选项可以混用。
- `effectiveOptions` 是练习自己记录的最终生效配置，不是 Eino 类型；参数范围校验也是应用层逻辑，Eino 只负责把选项交给模型组件。

### 走读二：带选项跑完工具调用闭环

`chat.go` 的 `runChat` 把同一组 `opts` 透传给每一轮 `Generate`：

```go
func runChat(ctx context.Context, chatModel model.BaseChatModel, tools map[string]tool.InvokableTool, messages []*schema.Message, opts ...model.Option) (*chatRunResult, error) {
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
            return &chatRunResult{Reply: reply.Content, ToolCalls: traces, Rounds: round}, nil
        }
        messages = append(messages, reply)
        for _, call := range reply.ToolCalls {
            trace, err := runToolCall(ctx, tools, call)
            if err != nil {
                return nil, err
            }
            traces = append(traces, trace)
            messages = append(messages, schema.ToolMessage(trace.Result, call.ID, schema.WithToolName(call.Function.Name)))
        }
    }
    return nil, fmt.Errorf("工具调用超过最大轮数 %d", maxToolRounds)
}
```

`tool_choice=forced` 只在第一轮强制调用工具；后续轮次追加 `model.WithToolChoice(schema.ToolChoiceAllowed)`，
因为 `Option` 按顺序应用、后面的覆盖前面的，这样既保留了温度等其他选项，又不会让模型在拿到工具结果后继续被强制调用工具。

### 走读三：重试 / 失败切换封装

`wrapper.go` 的 `resilientChatModel` 只依赖 `model.BaseChatModel` 接口：先对主模型按次数指数退避重试，
耗尽后切到备用模型；`Generate` 与 `Stream` 都支持，`Stream` 只对建立流失败时重试（流中途错误需要
额外处理，见下文）。

为什么 `Stream` 不能只看 `target.Stream(...)` 返回的 `err`？因为流正常返回只代表“流建立了”，
中途错误发生在后续 `Recv()` 上；而 `StreamReader` 只能消费一次，封装层不能自己读完再交给下游，
也不能等下游报错再重试（下游已经收到半截内容）。Eino ADK 的 `streamWithShouldRetry` 的做法是在任何
`Recv` 前先 `stream.Copy(2)`：`checkCopy` 由封装层同步消费到 `io.EOF` 或错误，并合并已收到的 chunk
得到 `OutputMessage`；`returnCopy` 留给调用方。封装层把 `OutputMessage` 和 `Err` 交给 `ShouldRetry`，
决定重试就 `Close` 掉 `returnCopy`、应用输入/选项修改和退避后重试，决定接受才把 `returnCopy` 返回。
ADK 还通过 `eventSenderModel` 的额外 Copy 与 `retryVerdictSignal` 让事件流能实时发出、同时在失败尝试
结束处返回 `WillRetryError` 供下游跳过。本课的最小封装没有实现这部分，只重试建立流阶段的错误。

```go
type resilientChatModel struct {
    primary     model.BaseChatModel
    fallback    model.BaseChatModel
    maxRetries  int
    baseDelay   time.Duration
    shouldRetry func(ctx context.Context, err error) bool
}

func (r *resilientChatModel) Generate(ctx context.Context, input []*schema.Message, opts ...model.Option) (*schema.Message, error) {
    msg, err := r.generateWithRetry(ctx, r.primary, input, opts...)
    if err == nil {
        return msg, nil
    }
    if r.fallback == nil {
        return nil, fmt.Errorf("主模型调用失败: %w", err)
    }
    fallbackMsg, fallbackErr := r.generateWithRetry(ctx, r.fallback, input, opts...)
    if fallbackErr == nil {
        return fallbackMsg, nil
    }
    return nil, fmt.Errorf("主模型失败: %w；备用模型也失败: %w", err, fallbackErr)
}
```

`main.go` 中 `fallback` 传 `nil`、重试 2 次、基础退避 200ms；测试里用桩模型验证重试后成功、重试耗尽切备用、
上下文取消不再重试，以及两个底层错误都能被 `errors.Is` 匹配。

对应的 Eino 官方配置在 `adk.ChatModelAgentConfig` 里：

- `ModelRetryConfig`（`TypedModelRetryConfig[M]`）：`MaxRetries`、`ShouldRetry`、`BackoffFunc` 等；耗尽时返回 `*adk.RetryExhaustedError`（`errors.Is(err, adk.ErrExceedMaxRetries)`，`LastErr` 是最后一次错误）。
- `ModelFailoverConfig[M]`：`MaxRetries`、`ShouldFailover`、`GetFailoverModel`；`FailoverContext` 提供本次尝试序号、原始消息、上次输出和上次错误，并可返回改写后的消息。

### 补充：AgenticModel 与 AgenticMessage

`agenticAdapter` 把消息式的 `BaseChatModel` 适配成 `AgenticModel`：

```go
func (a *agenticAdapter) Generate(ctx context.Context, input []*schema.AgenticMessage, opts ...model.Option) (*schema.AgenticMessage, error) {
    msgs, err := agenticInputToMessages(input)
    if err != nil {
        return nil, err
    }
    reply, err := a.inner.Generate(ctx, msgs, opts...)
    if err != nil {
        return nil, fmt.Errorf("调用模型失败: %w", err)
    }
    if reply == nil {
        return nil, errors.New("模型返回了空消息")
    }
    return &schema.AgenticMessage{
        Role: schema.AgenticRoleTypeAssistant,
        ContentBlocks: []*schema.ContentBlock{
            schema.NewContentBlock(&schema.AssistantGenText{Text: reply.Content}),
        },
    }, nil
}
```

- `AgenticMessage` 的角色只有 `AgenticRoleTypeSystem` / `AgenticRoleTypeUser` / `AgenticRoleTypeAssistant`，内容放在 `ContentBlocks` 切片里：`UserInputText`、`AssistantGenText`、`Reasoning`、`FunctionToolCall`、`FunctionToolResult`、服务端工具和 MCP 相关块等；`schema.NewContentBlock` 会自动填好块类型，流式合并用 `schema.ConcatAgenticMessages`。
- `AgenticModel` 没有 `WithTools`，工具在调用时通过 `model.WithTools` 传入，由原生 agentic 模型在模型侧完成工具调用循环；ADK 的 `ChatModelAgent` 对 agentic 消息走单次调用。
- DeepSeek 组件 v0.1.7 实现的是 `ToolCallingChatModel`，所以这里用适配器把文本块转成 `schema.Message` 再调用底层模型；`Stream` 方法用 `schema.StreamReaderWithConvert` 逐块转换并用 `schema.ErrNoValue` 跳过空 chunk。

## 测试

```bash
go test -short ./...   # 只跑校验测试，不调用真实 API
go test ./...          # 额外真实调用 DeepSeek，验证选项与 char_count 工具调用
```

不联网测试包括：`TestBuildModelOptions`（选项构造与默认值）、`TestBuildModelOptionsDefaultsAndValidation`
（参数校验）、`TestDeepSeekOptionsReachRequest`（用 `httptest` 抓包验证通用选项与 `deepseek.WithExtraFields`
确实进入请求体）、`TestResilientModel*`（重试、失败切换、取消、Stream）、`TestRunAgenticConvertsMessages`
与 `TestAgenticAdapterStreamAndErrors`、`TestHandleChat*` / `TestHandleAgentic*`（接口与校验）。
