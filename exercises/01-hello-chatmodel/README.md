# 01 · 你好，ChatModel

> 目标：用真实的 DeepSeek 模型跑通一次对话：准备消息 → 调用模型 → 读取回复。先读完整代码，再认识其中出现的对象和接口。

配套讲义：[web/01-hello-chatmodel.html](../../web/01-hello-chatmodel.html)

## 启动练习

在练习册根目录的 `.env` 中配置（格式 `KEY=VALUE`）：

```dotenv
DEEPSEEK_API_KEY=sk-xxxx
```

启动服务：

```bash
cd exercises/01-hello-chatmodel
go run .
```

终端会输出讲义链接，点击打开讲义，再点右下角「问 Eino」即可对话：

```
讲义入口（点击打开）：http://127.0.0.1:8080/
```

侧边栏除了文字，也支持点击 📎 上传、直接粘贴或拖拽图片（JPEG / PNG / GIF / WebP）：
浏览器会先把图片缩小并转成 base64，再随对话历史一起发给本地 Go 服务。

## 代码走读

在侧边栏发一句“用一句话介绍 Eino”，请求会经过两段关键代码：先在 `main.go` 里构造模型，再在 `server.go` 里完成一次对话。两段都先看完整代码，再解释用到的对象和接口。

### 走读一：构造模型

```go
func newChatModel(ctx context.Context, apiKey string) (model.BaseChatModel, error) {
    if apiKey == "" {
        return nil, errors.New("DEEPSEEK_API_KEY 为空")
    }
    cm, err := deepseek.NewChatModel(ctx, &deepseek.ChatModelConfig{
        APIKey:    apiKey,
        Model:     "deepseek-chat", // 可换成 deepseek-reasoner
        Timeout:   60 * time.Second,
        MaxTokens: 512,
    })
    if err != nil {
        return nil, err
    }
    return cm, nil
}
```

这段代码里新出现的是 `deepseek.NewChatModel` 和 `deepseek.ChatModelConfig`：前者是 `eino-ext` 提供的 DeepSeek 模型构造函数，后者是它的配置对象（`APIKey` 必填，`Model` 指定模型，其余按需设置）。

返回值类型 `model.BaseChatModel` 是 Eino 的聊天模型接口，也就是 `model.BaseModel[*schema.Message]` 的别名：

```go
type BaseModel[M messageType] interface {
    Generate(ctx context.Context, input []M, opts ...Option) (M, error)
    Stream(ctx context.Context, input []M, opts ...Option) (*schema.StreamReader[M], error)
}
```

它只有两个方法：`Generate` 阻塞到模型返回完整消息；`Stream` 返回流式读取器 `schema.StreamReader[*schema.Message]`（流式细节留到后续课程）。返回接口而不是具体的 DeepSeek 类型，是为了以后换模型时只改这一个构造函数。`deepseek.ChatModel` 还实现了带 `WithTools` 的 `model.ToolCallingChatModel` 接口，所以能直接当 `BaseChatModel` 用。

### 走读二：一次对话

```go
func handleChat(chatModel model.BaseChatModel) gin.HandlerFunc {
    return func(c *gin.Context) {
        var req chatRequest
        if err := c.ShouldBindJSON(&req); err != nil {
            c.JSON(http.StatusBadRequest, errorResponse{Error: "请求体不是合法的 JSON"})
            return
        }

        // 1. 把 JSON 里的 role / content 转成 Eino 消息
        messages, err := toSchemaMessages(req.Messages)
        if err != nil {
            c.JSON(http.StatusBadRequest, errorResponse{Error: err.Error()})
            return
        }

        // 2. 服务端补上 system 提示；对话历史由浏览器携带
        messages = append([]*schema.Message{schema.SystemMessage(systemPrompt)}, messages...)

        ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
        defer cancel()

        // 3. 调用模型，阻塞直到拿到完整的 assistant 消息
        reply, err := chatModel.Generate(ctx, messages)
        if err != nil {
            log.Printf("generate failed: %v", err)
            c.JSON(http.StatusBadGateway, errorResponse{Error: "调用模型失败：" + err.Error()})
            return
        }

        // 4. 读取回复文本
        c.JSON(http.StatusOK, chatResponse{Reply: reply.Content})
    }
}
```

这段代码做四件事：解析请求 → 转成消息 → 调用模型 → 写回回复。

浏览器发来的是 JSON，`c.ShouldBindJSON(&req)` 先把它解析成 Go 结构体，再交给 `toSchemaMessages` 转成 Eino 的消息切片 `[]*schema.Message`。这里的 `schema.Message` 就是 Eino 里“一条对话消息”：system / user 消息、模型回复、工具结果都是同一种结构。用构造函数造一条 user 消息，相当于：

```go
schema.UserMessage("用一句话介绍 Eino")
// 等价于：
&schema.Message{Role: schema.User, Content: "用一句话介绍 Eino"}
```

`Role` 的类型是 `schema.RoleType`，取值有 `schema.System` / `schema.User` / `schema.Assistant` / `schema.Tool`；`Content` 是文本内容。所以 `schema.SystemMessage`、`schema.UserMessage`、`schema.AssistantMessage(content, toolCalls)` 都只是构造 `*schema.Message` 的便捷函数；`toolCalls` 本课传 `nil`。`toSchemaMessages` 的核心逻辑就是按 `role` 的值选择对应的构造函数。

当 user 消息带有 `images` 字段时，`toSchemaMessages` 会改用 Eino 的多模态字段 `UserInputMultiContent` 组装消息：文本部分是可选的 `text` 片段，图片部分是 `image_url` 片段（内联 base64 放进 `Base64Data` + `MIMEType`，也可以直接传 http(s) 链接）：

```json
{
  "role": "user",
  "content": "这张图里有什么？",
  "images": ["data:image/png;base64,iVBORw0KGgo..."]
}
```

服务端只接受 `user` / `assistant` 角色，assistant 消息不能带图片；每条消息最多 4 张图片，总请求体限制 12 MiB。纯文本消息仍然交给 `eino-ext` 的 DeepSeek ChatModel；带图片的消息由 `vision.go` 里的最小 `model.BaseChatModel` 适配器发送，因为 `eino-ext/components/model/deepseek v0.1.7` 目前只支持文本内容片段，会拒绝 `image_url`。两者都通过同一个 `model.BaseChatModel` 接口被 `handleChat` 调用，所以 `server.go` 不需要关心具体走哪条路径。

接着 `messages = append([]*schema.Message{schema.SystemMessage(systemPrompt)}, messages...)` 把 system 提示放在最前面。这个切片的顺序就是模型看到的上下文顺序；user / assistant 历史由浏览器每次带上，所以服务端不需要保存会话。

消息准备好后，`chatModel.Generate(ctx, messages)` 把 `[]*schema.Message` 交给模型。它是阻塞调用，等到完整回复后返回一条新的 `*schema.Message`。第一个参数是 `context.Context`，这里用 `context.WithTimeout` 限制最多等 60 秒；后面还可以传调用期选项 `opts ...model.Option`，例如 `model.WithTemperature(0.2)`。

最后从回复里取出文本写出 JSON。回复还是刚才认识的 `schema.Message`，只是 `Role` 变成了 `schema.Assistant`；文本在 `reply.Content`，角色在 `reply.Role`。如果模型换成 `deepseek-reasoner`，思考过程会单独放在 `reply.ReasoningContent`，`Content` 仍是最终答案。

代码里出现的 `gin.HandlerFunc` 和 `*gin.Context` 是 Gin 的处理器类型与请求上下文：`c.ShouldBindJSON` 解析请求体，`c.JSON` 写 JSON 响应；它们只负责搬运请求和响应。

## 文件说明

| 文件 | 作用 |
|---|---|
| `main.go` | 加载 Key、构造 DeepSeek ChatModel、启动 HTTP 服务 |
| `server.go` | 请求转 `[]*schema.Message`（文本 / 图片）→ 补 system 提示 → 调用 `Generate` |
| `vision.go` | 图片消息的最小 DeepSeek 视觉适配器 + 文本 / 图片路由（仍实现 `model.BaseChatModel`） |
| `server_test.go` | 消息转换、图片校验、请求校验测试（不联网） |
| `vision_test.go` | 视觉请求构造与 `Generate` 的 HTTP 测试（不联网） |
| `main_test.go` | 空 Key 报错测试 + 真实 DeepSeek 文本 / 图片冒烟测试（无 Key 或 `-short` 自动跳过） |
| `go.mod` / `go.sum` | 独立 module：`eino`、`eino-ext` 的 deepseek 组件、`gin`、`godotenv`；`replace` 指向本地 Eino 源码 |

## 测试

```bash
go test -short ./...   # 只跑校验测试，不调用真实 API
go test ./...          # 额外真实调用一次 DeepSeek（消耗少量 token）
```

## 下一课

`02-conversation`：深入消息角色与多轮上下文——理解 system / user / assistant / tool 四种消息各司其职，认识多模态片段与 `ReasoningContent`。
