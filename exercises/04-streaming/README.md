# 04 · 流式输出

> 目标：从阻塞的 `Generate` 换到 `Stream`，掌握 `schema.StreamReader` 的读取、关闭、`Copy` 与 `MergeStreamReaders`，并用 `schema.ConcatMessages` / `ConcatMessageStream` 把 chunk 合并回完整消息。

配套讲义：[web/04-streaming.html](../../web/04-streaming.html)

## 启动练习

在练习册根目录的 `.env` 中配置（格式 `KEY=VALUE`）：

```dotenv
DEEPSEEK_API_KEY=sk-xxxx
```

启动服务：

```bash
cd exercises/04-streaming
go run .
```

终端会输出讲义链接，点击打开讲义，再点右下角「问 Eino」即可对话；本课侧边栏默认走流式接口 `POST /api/stream`，
回复会在气泡里逐块显示；点侧边栏顶部「流式 / 非流式」可切换到 `POST /api/chat` 对比一次性返回。

本课还提供一个流式演示页：启动服务后打开 `http://127.0.0.1:8080/stream-demo.html`，
可以边收 SSE 事件边看回复逐块出现。

## 本课接口

| 接口 | 作用 |
|---|---|
| `POST /api/chat` | 阻塞式 `Generate`，侧边栏切到「非流式」时使用，也用于对照 |
| `POST /api/stream` | 调用 `Stream`，通过 SSE 逐块推送 chunk，最后推送合并结果（侧边栏默认「流式」） |
| `GET /api/stream/merge-demo` | 不调用模型，用两段数组流演示 `MergeStreamReaders` |

请求体格式与第 01–03 课一致：

```json
{
  "messages": [
    {"role": "user", "content": "分 5 点介绍 Eino 的流式输出，每点用一两句话说明。"}
  ]
}
```

`messages` 的最后一条必须是当前提问（`user`），可携带前面的 `user` / `assistant` 历史；
服务端会在最前面补上固定的 system 提示。

### SSE 事件

`POST /api/stream` 返回 `Content-Type: text/event-stream`，每个事件是一条 `data: {...}\n\n`：

```text
data: {"delta":"Eino"}

data: {"delta":" 的流式输出"}

data: {"done":true,"reply":"Eino 的流式输出……","chunks":12,"usage":{"prompt_tokens":20,"completion_tokens":30,"total_tokens":50}}
```

出错时返回 `data: {"error":"..."}`；请求体校验失败仍返回普通 JSON 400。

```bash
# 逐条观察 SSE（-N 关闭 curl 缓冲）
curl -N http://127.0.0.1:8080/api/stream \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"分 5 点介绍 Eino 的流式输出，每点用一两句话说明。"}]}'

curl -s http://127.0.0.1:8080/api/chat \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"分 5 点介绍 Eino 的流式输出，每点用一两句话说明。"}]}'

curl -s http://127.0.0.1:8080/api/stream/merge-demo
```

## 代码走读

### 走读一：消费一条流，并复制成两份

`stream.go` 里用 `model.BaseChatModel.Stream` 拿到读取器，`Copy(2)` 拆成两份：

```go
reader, err := chatModel.Stream(ctx, messages)
if err != nil {
    return nil, fmt.Errorf("调用模型失败: %w", err)
}
copies := reader.Copy(2)
uiReader, collectReader := copies[0], copies[1]

go func() {
    defer close(collected)
    msg, err := schema.ConcatMessageStream(collectReader)
    collected <- collectResult{msg: msg, err: err}
}()

chunks, err := consumeStream(uiReader, func(chunk *schema.Message) error {
    if chunk == nil || chunk.Content == "" || emit == nil {
        return nil
    }
    return emit(chunk.Content)
})
```

- `Stream(ctx, messages, opts...) (*schema.StreamReader[*schema.Message], error)` 立即返回读取器，模型在后台继续生成。
- `StreamReader.Recv()` 每次返回一个 chunk 或 `io.EOF`；读取器只能由一个 goroutine 消费一次，用完必须 `Close()`（`consumeStream` 里 `defer sr.Close()`）。
- 每个 chunk 仍是 `*schema.Message`，`Content` 通常是增量文本；推理片段在 `ReasoningContent`，结束信息与 token 用量在 `ResponseMeta`。
- `Copy(n)` 把一条流复制成 n 条独立读取器，原读取器不可再用；本课用它同时做 SSE 推送和完整消息合并。
- `schema.ConcatMessageStream` 读完并关闭读取器，再调用 `schema.ConcatMessages` 合并 `Content`、`ReasoningContent`、`ToolCalls`、`ResponseMeta` 等字段。
- `Generate` 是阻塞的“单值进、单值出”（compose 里叫 `Invoke`）；`Stream` 是“单值进、流式出”；`Collect` 是“流式进、单值出”，内部同样通过已注册的 `ConcatMessages` 合并流。

### 走读二：用 SSE 把 chunk 推给页面

`server.go` 的 `handleStream` 在请求校验通过后切到 SSE，每个 chunk 立即写出并 `Flush`：

```go
c.Header("Content-Type", "text/event-stream; charset=utf-8")
c.Header("Cache-Control", "no-cache")
c.Header("Connection", "keep-alive")
c.Header("X-Accel-Buffering", "no")
c.Status(http.StatusOK)
flusher, _ := c.Writer.(http.Flusher)

emit := func(delta string) error {
    return writeSSE(c.Writer, flusher, streamEvent{Delta: delta})
}
summary, err := streamChat(ctx, chatModel, messages, emit)
if err != nil {
    _ = writeSSE(c.Writer, flusher, streamEvent{Error: err.Error()})
    return
}
_ = writeSSE(c.Writer, flusher, streamEvent{
    Done:   true,
    Reply:  summary.Reply,
    Chunks: summary.Chunks,
    Usage:  summary.Usage,
})
```

- 事件格式为 `data: {...}\n\n`，每次写完调用 `Flush`，浏览器才能逐块收到。
- `stream-demo.html` 用原生 `fetch` 读取 `res.body`，按空行解析 SSE 事件，把 `delta` 追加到页面；
  讲义侧边栏 `chat.js` 在 `window.EINO_CHAT_STREAMING = true` 时也用同样方式边收边更新气泡。
- `POST /api/chat` 保留阻塞式 `Generate`，便于与流式接口对照。

### 补充：合并多条流

把多段流接成一段用 `schema.MergeStreamReaders`：

```go
merged := schema.MergeStreamReaders([]*schema.StreamReader[*schema.Message]{first, second})
defer merged.Close()

for {
    chunk, err := merged.Recv()
    if errors.Is(err, io.EOF) {
        break
    }
    if err != nil {
        return nil, err
    }
    contents = append(contents, chunk.Content)
}
```

- 合并流中的元素按到达顺序交错（并发流不保证顺序），所有来源耗尽后才返回 `io.EOF`。
- `Close` 合并读取器会关闭底层来源。
- 需要区分哪个来源结束时用 `MergeNamedStreamReaders`，它会返回 `schema.SourceEOF`。

## 文件说明

| 文件 | 作用 |
|---|---|
| `main.go` | 加载 Key、构造 DeepSeek ChatModel、注册路由、启动 HTTP 服务 |
| `stream.go` | 消息构造、`streamChat`（Stream + Copy + 合并）、`consumeStream`、Merge 演示 |
| `server.go` | `/api/chat`、`/api/stream`（SSE）、`/api/stream/merge-demo`、CORS |
| `stream_test.go` | 消息校验、`ConsumeStream`、`StreamChat`、Copy、Merge 测试（不联网） |
| `server_test.go` | `/api/chat`、SSE 事件、错误事件、Merge 演示与静态站点测试（不联网） |
| `main_test.go` | 空 Key 报错测试 + 真实 DeepSeek 流式冒烟测试（无 Key 或 `-short` 自动跳过） |
| `go.mod` / `go.sum` | 独立 module：`eino`、`eino-ext` 的 deepseek 组件、`gin`、`godotenv`；`replace` 指向本地 Eino 源码 |

## 测试

```bash
go test -short ./...   # 只跑校验测试，不调用真实 API
go test ./...          # 额外真实调用一次 DeepSeek，验证流式读取与 chunk 合并
```

## 下一课

`05-tool`：`BaseTool` / `InvokableTool` / `StreamableTool`、`utils.InferTool`，`BindTools` 与 `WithTools`，跑通一次工具调用闭环。
