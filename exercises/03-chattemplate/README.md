# 03 · ChatTemplate

> 目标：用 `ChatTemplate` 把 system 提示、变量和对话历史拼装成 `[]*schema.Message`，掌握 `prompt.FromMessages`、`Format` 与 `MessagesPlaceholder`，并把模板接进 `/api/chat`。

配套讲义：[web/03-chattemplate.html](../../web/03-chattemplate.html)

## 启动练习

在练习册根目录的 `.env` 中配置（格式 `KEY=VALUE`）：

```dotenv
DEEPSEEK_API_KEY=sk-xxxx
```

启动服务：

```bash
cd exercises/03-chattemplate
go run .
```

终端会输出讲义链接，点击打开讲义，再点右下角「问 Eino」即可对话：

```
讲义入口（点击打开）：http://127.0.0.1:8080/
```

侧边栏调用 `POST /api/chat`，请求体会先经过 `ChatTemplate` 渲染，再交给模型。本课只演示文本消息。

## 本课接口

| 接口 | 作用 |
|---|---|
| `POST /api/chat` | 渲染模板后调用 DeepSeek，供侧边栏调用 |
| `POST /api/template` | 只渲染模板并返回 `[]*schema.Message`，不调用模型 |

请求体格式：

```json
{
  "messages": [
    {"role": "user", "content": "记住：我最喜欢的颜色是青色。"},
    {"role": "assistant", "content": "好的，我记住了。"},
    {"role": "user", "content": "我最喜欢什么颜色？"}
  ],
  "variables": {
    "assistant_name": "小艾",
    "language": "中文",
    "tone": "活泼地"
  }
}
```

`messages` 的最后一条必须是当前提问（`user`），前面的消息作为历史；`variables` 可省略，省略时使用默认变量：
`assistant_name=Eino 助教`、`language=中文`、`tone=简洁、友好地`。

```bash
curl -s http://127.0.0.1:8080/api/template \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"记住：我最喜欢的颜色是青色。"},{"role":"assistant","content":"好的，我记住了。"},{"role":"user","content":"我最喜欢什么颜色？"}],"variables":{"assistant_name":"小艾","tone":"活泼地"}}'

curl -s http://127.0.0.1:8080/api/chat \
  -H 'Content-Type: application/json' \
  -d '{"messages":[{"role":"user","content":"用一句话介绍 Eino。"}],"variables":{"assistant_name":"小艾","language":"英文"}}'
```

## 代码走读

### 走读一：构造 ChatTemplate

`template.go` 里用 `prompt.FromMessages` 把 system、历史占位符和 user 消息模板串成一个模板：

```go
const systemPromptTemplate = "你是{assistant_name}，请用{language}{tone}回答，尽量不超过三句话。"

func newChatTemplate() *prompt.DefaultChatTemplate {
    return prompt.FromMessages(schema.FString,
        schema.SystemMessage(systemPromptTemplate),
        schema.MessagesPlaceholder("history", true),
        schema.UserMessage("{question}"),
    )
}

func defaultVariables() map[string]any {
    return map[string]any{
        "assistant_name": "Eino 助教",
        "language":       "中文",
        "tone":           "简洁、友好地",
    }
}
```

`prompt.FromMessages(formatType, templates...)` 返回 `*prompt.DefaultChatTemplate`，实现 `prompt.ChatTemplate` 接口：

```go
Format(ctx context.Context, vs map[string]any, opts ...Option) ([]*schema.Message, error)
```

- `formatType` 支持 `schema.FString`（`{name}`）、`schema.GoTemplate`（`{{.name}}`）、`schema.Jinja2`（`{{ name }}`）。
- 模板里的变量缺失不会在编译期报错，而是在 `Format` 时返回错误。
- `schema.Message` 本身实现 `schema.MessagesTemplate`，所以 `schema.SystemMessage` / `schema.UserMessage` 可以直接作为模板项。
- `schema.MessagesPlaceholder(key, optional)` 从变量表取出 `[]*schema.Message` 并就地展开；`optional=true` 时缺失 key 渲染为空，`false` 时缺失或值类型不对都会报错。

### 走读二：注入变量并渲染消息

`buildMessages` 把请求整理成变量表，再调用 `Format` 得到最终消息：

```go
func buildMessages(ctx context.Context, tmpl *prompt.DefaultChatTemplate, req chatRequest) ([]*schema.Message, error) {
    if len(req.Messages) == 0 {
        return nil, errors.New("messages 不能为空")
    }
    if len(req.Messages) > maxHistoryMessages {
        return nil, fmt.Errorf("messages 过多（最多 %d 条）", maxHistoryMessages)
    }

    // 最后一条是当前提问，前面的消息作为历史。
    last := req.Messages[len(req.Messages)-1]
    if last.Role != string(schema.User) {
        return nil, fmt.Errorf("最后一条消息必须是 user（当前提问），实际是 %q", last.Role)
    }
    if len(last.Images) > 0 {
        return nil, errors.New("本课 ChatTemplate 演示只处理文本消息")
    }
    question := strings.TrimSpace(last.Content)
    if question == "" {
        return nil, errors.New("当前提问内容为空")
    }
    history, err := toSchemaMessages(req.Messages[:len(req.Messages)-1])
    if err != nil {
        return nil, err
    }

    // 默认值 → 请求覆盖 → 当前提问 / 历史消息。
    vars := defaultVariables()
    if req.Variables != nil {
        overrideVariables(vars, req.Variables)
    }
    vars["question"] = question
    if len(history) > 0 {
        vars["history"] = history
    }

    return tmpl.Format(ctx, vars)
}
```

- `Format` 输出顺序是 system → 历史消息（按条展开）→ 当前 user 提问。
- 没有历史时不放 `history` 键，靠 `MessagesPlaceholder("history", true)` 的可选语义渲染为空。
- 每次 `Format` 返回新的消息切片，模板可以只构造一次并在所有请求间复用。
- `POST /api/chat` 渲染后调用 `chatModel.Generate`；`POST /api/template` 只返回渲染结果，便于对照观察。

## 文件说明

| 文件 | 作用 |
|---|---|
| `main.go` | 加载 Key、构造 DeepSeek ChatModel 与 ChatTemplate、启动 HTTP 服务 |
| `template.go` | 模板定义、变量默认值与覆盖、`buildMessages` 历史转换 |
| `server.go` | `POST /api/chat`、`POST /api/template`、CORS |
| `template_test.go` | 变量注入、占位符展开、错误输入与三种模板语法测试（不联网） |
| `server_test.go` | 接口渲染结果、请求校验、模型入参与静态站点测试（不联网） |
| `main_test.go` | 空 Key 报错测试 + 真实模板对话冒烟测试（无 Key 或 `-short` 自动跳过） |
| `go.mod` / `go.sum` | 独立 module：`eino`、`eino-ext` 的 deepseek 组件、`gin`、`godotenv`；`replace` 指向本地 Eino 源码 |

## 测试

```bash
go test -short ./...   # 只跑校验测试，不调用真实 API
go test ./...          # 额外真实调用一次 DeepSeek（消耗少量 token）
```

## 下一课

`04-streaming`：`Stream` / `Invoke` / `Collect` 的取舍，`StreamReader` 的读取、关闭、复制与 chunk 合并。
