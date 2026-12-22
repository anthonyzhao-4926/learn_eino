# 02 · 对话与消息

> 目标：把对话理解成有序的 `[]*schema.Message`，掌握角色、多轮历史、多模态片段与 `ReasoningContent`，并用 `deepseek-reasoner` 跑通一次推理对话。

配套讲义：[web/02-conversation.html](../../web/02-conversation.html)

## 启动练习

在练习册根目录的 `.env` 中配置（格式 `KEY=VALUE`）：

```dotenv
DEEPSEEK_API_KEY=sk-xxxx
```

启动服务：

```bash
cd exercises/02-conversation
go run .
```

终端会输出讲义链接，点击打开讲义，再点右下角「问 Eino」即可进行多轮对话：

```
讲义入口（点击打开）：http://127.0.0.1:8080/
```

侧边栏支持点击 📎 上传、粘贴或拖拽图片（JPEG / PNG / GIF / WebP），图片会随对话历史一起发给本地 Go 服务。

本课侧边栏默认开启「推理模式」：会调用 `POST /api/reason`（`deepseek-reasoner`），并在回复气泡里展示
`ReasoningContent` 思考过程；点击顶部「推理模式」按钮可切回普通 `deepseek-chat` 对话（`POST /api/chat`）。
推理模式只演示文本消息，图片消息请在普通模式下发送。

## 本课接口

| 接口 | 作用 |
|---|---|
| `POST /api/chat` | 多轮对话（`deepseek-chat`），支持文本与图片消息，供侧边栏调用 |
| `POST /api/reason` | 推理对话（`deepseek-reasoner`），额外返回 `reasoning_content` 和 token `usage` |
| `POST /api/messages` | 只把请求转换成 `[]*schema.Message` 并返回，不调用模型 |
| `GET /api/messages/example` | 返回一组固定的示例消息，便于对照查看字段 |

```bash
curl -s http://127.0.0.1:8080/api/messages/example

curl -s http://127.0.0.1:8080/api/messages \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"你好"},{"role":"assistant","content":"你好！"}]}'

curl -s http://127.0.0.1:8080/api/reason \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"9.11 和 9.9 哪个大？只回答结论。"}]}'
```

## 代码走读

### 走读一：把对话历史构造为消息

`message.go` 里的 `buildMessages` 把请求里的历史转成 `[]*schema.Message`，并在最前面补上服务端固定的 system 提示：

```go
func buildMessages(in []chatMessage) ([]*schema.Message, error) {
    // 1. 把每条历史转成 Eino 消息。
    messages, err := toSchemaMessages(in)
    if err != nil {
        return nil, err
    }
    // 2. system 提示固定放在最前面；后面的 user / assistant 保持原始顺序。
    return append([]*schema.Message{schema.SystemMessage(systemPrompt)}, messages...), nil
}
```

`toSchemaMessages` 按 `role` 分支：

- `user` 且没有图片：`schema.UserMessage(content)`。
- `user` 且带图片：组装 `&schema.Message{Role: schema.User, UserInputMultiContent: parts}`，文本片段用 `schema.ChatMessagePartTypeText`，图片片段用 `schema.ChatMessagePartTypeImageURL`。
- `assistant`：`schema.AssistantMessage(content, nil)`；本课不使用工具调用，所以 `ToolCalls` 传 `nil`。
- 其他角色（`system` / `tool`）直接报错；system 由服务端补齐，tool 消息留到工具课。

`schema.Message` 的关键字段：

| 字段 | 含义 |
|---|---|
| `Role` | `schema.RoleType`：`System` / `User` / `Assistant` / `Tool` |
| `Content` | 纯文本内容 |
| `UserInputMultiContent` | 用户侧多模态输入片段 `[]schema.MessageInputPart` |
| `AssistantGenMultiContent` | 模型侧多模态输出片段 `[]schema.MessageOutputPart` |
| `ReasoningContent` | 推理模型返回的思考过程 |
| `ToolCalls` / `ToolCallID` / `ToolName` | 工具调用相关，工具课使用 |
| `ResponseMeta` | 结束原因、token 用量等元信息 |
| `Extra` | 模型实现自定义信息 |

图片片段的结构是 `MessageInputPart{Type: "image_url", Image: &schema.MessageInputImage{...}}`，图片数据放在内嵌的 `MessagePartCommon`：`URL`（http(s) 链接）、`Base64Data` + `MIMEType`（内联图片）或 `FileID` 三选一，`Detail` 可取 `high` / `low` / `auto`。旧的 `MultiContent` 已废弃，新代码统一用 `UserInputMultiContent` / `AssistantGenMultiContent`。

`toSchemaMessages` 里调用的 `buildImagePart` 负责把图片引用转成 `MessageInputPart`：

```go
func buildImagePart(raw string) (schema.MessageInputPart, error) {
    raw = strings.TrimSpace(raw)
    if raw == "" {
        return schema.MessageInputPart{}, errors.New("图片为空")
    }

    lower := strings.ToLower(raw)
    if strings.HasPrefix(lower, "data:") {
        // 内联图片：data:image/...;base64,... 拆成 Base64Data + MIMEType。
        if len(raw) > maxImageDataURLBytes {
            return schema.MessageInputPart{}, fmt.Errorf("图片过大（data URL 最多 %d MiB）", maxImageDataURLBytes>>20)
        }
        mimeType, base64Data, err := parseImageDataURL(raw)
        if err != nil {
            return schema.MessageInputPart{}, err
        }
        return schema.MessageInputPart{
            Type: schema.ChatMessagePartTypeImageURL,
            Image: &schema.MessageInputImage{
                MessagePartCommon: schema.MessagePartCommon{
                    Base64Data: &base64Data,
                    MIMEType:   mimeType,
                },
                Detail: schema.ImageURLDetailAuto,
            },
        }, nil
    }

    if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") {
        // 远程图片：只校验 URL 合法性，把链接原样放进 URL 字段。
        if len(raw) > maxImageURLLength {
            return schema.MessageInputPart{}, fmt.Errorf("图片链接过长（最多 %d 个字符）", maxImageURLLength)
        }
        u, err := url.Parse(raw)
        if err != nil || u.Host == "" {
            return schema.MessageInputPart{}, errors.New("图片链接不合法")
        }
        imageURL := raw
        return schema.MessageInputPart{
            Type: schema.ChatMessagePartTypeImageURL,
            Image: &schema.MessageInputImage{
                MessagePartCommon: schema.MessagePartCommon{
                    URL: &imageURL,
                },
                Detail: schema.ImageURLDetailAuto,
            },
        }, nil
    }

    // 其他来源（本地路径、不支持的 scheme）直接拒绝。
    return schema.MessageInputPart{}, errors.New("图片格式不支持：只允许 data:image/(jpeg|png|gif|webp);base64,... 或 http(s) 链接")
}
```

`parseImageDataURL` 继续拆解 `data:image/png;base64,...`：校验 MIME 类型、解码 base64 并返回规范化后的类型和数据。两条路径最终都构造出 `schema.MessageInputPart`，区别只是图片数据放在 `Base64Data` 还是 `URL`。

消息切片的顺序就是模型看到的上下文顺序。每次请求由浏览器带上完整历史，模型没有跨请求记忆；服务端拒绝浏览器直接传 system / tool 角色。

图片消息构造后由 `vision.go` 的最小视觉适配器发送给 DeepSeek（`eino-ext` 的 deepseek 组件 v0.1.7 只接受文本片段，会拒绝 `image_url`），纯文本仍走原来的 DeepSeek ChatModel。

### 走读二：调用推理模型，读取思考过程

`reason.go` 里构造 `deepseek-reasoner`：

```go
func newReasoningModel(ctx context.Context, apiKey string) (model.BaseChatModel, error) {
    if apiKey == "" {
        return nil, errors.New("DEEPSEEK_API_KEY 为空：请在练习册根目录 .env 中配置，或先 export DEEPSEEK_API_KEY")
    }

    cm, err := deepseek.NewChatModel(ctx, &deepseek.ChatModelConfig{
        APIKey:    apiKey,
        Model:     "deepseek-reasoner", // 推理模型：返回 Content + ReasoningContent
        Timeout:   120 * time.Second,
        MaxTokens: 2048, // 思考过程也占 token，预留更充足的上限
    })
    if err != nil {
        return nil, err
    }
    return cm, nil
}
```

`handleReason` 复用 `buildMessages` 准备消息后调用 `reasoner.Generate(ctx, messages)`。推理模型的返回仍是 `*schema.Message`：

- `reply.Content`：最终答案。
- `reply.ReasoningContent`：思考过程。
- `reply.ResponseMeta.FinishReason`：结束原因。
- `reply.ResponseMeta.Usage`：`PromptTokens` / `CompletionTokens` / `TotalTokens`。

所以 `POST /api/reason` 返回：

```json
{
  "reply": "9.9 更大。",
  "reasoning_content": "比较两个小数：9.11 < 9.9……",
  "usage": {
    "prompt_tokens": 20,
    "completion_tokens": 120,
    "total_tokens": 140
  }
}
```

`ReasoningContent` 只用于展示与调试，下一轮历史只保留 assistant 的 `Content`，不要把上一轮的 `reasoning_content` 再发回请求。侧边栏也是这样保存历史的。

## 文件说明

| 文件 | 作用 |
|---|---|
| `main.go` | 加载 Key、构造对话与推理模型、启动 HTTP 服务与路由 |
| `message.go` | 请求类型、`buildMessages` / `toSchemaMessages`、多模态图片片段构造、示例消息 |
| `reason.go` | 推理模型构造与 `POST /api/reason` 处理 |
| `server.go` | `POST /api/chat`、`POST /api/messages`、`GET /api/messages/example`、CORS |
| `vision.go` | 图片消息的最小 DeepSeek 视觉适配器 + 文本 / 图片路由（实现 `model.BaseChatModel`） |
| `message_test.go` | 消息构造、多轮顺序、图片片段与示例消息测试（不联网） |
| `server_test.go` | 请求校验、接口返回、推理字段与静态站点测试（不联网） |
| `vision_test.go` | 视觉请求构造与 `Generate` 的 HTTP 测试（不联网） |
| `main_test.go` | 空 Key 报错测试 + 真实多轮对话 / 推理模型冒烟测试（无 Key 或 `-short` 自动跳过） |
| `go.mod` / `go.sum` | 独立 module：`eino`、`eino-ext` 的 deepseek 组件、`gin`、`godotenv`；`replace` 指向本地 Eino 源码 |

## 测试

```bash
go test -short ./...   # 只跑校验测试，不调用真实 API
go test ./...          # 额外真实调用多轮对话和 deepseek-reasoner（消耗少量 token）
```

## 下一课

`03-chattemplate`：用 `ChatTemplate` 把系统提示、变量和消息历史拼装成消息切片，认识 `prompt.FromMessages` 与 `MessagesPlaceholder`。
