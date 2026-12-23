# 学 Eino

一本围绕 [CloudWeGo Eino](https://github.com/cloudwego/eino) 的交互式练习册：**每一课 = 一页叙事式讲义 + 一个独立可运行的 Go 练习项目**，直接调用真实 DeepSeek 模型，边读边跑。

课程共 5 个阶段、21 课，覆盖 ChatModel、消息与模板、流式输出、Tool / RAG、compose 编排、ADK 智能体和综合实战。当前已开放第 01、02、03、04、05、06 课，其余课程按 [GUIDE.md](GUIDE.md) 的规划逐步补充。

## 界面预览

![课程目录与使用方法](docs/screenshots/course-home.webp)

![第 02 课「对话与消息」讲义](docs/screenshots/lesson-02-conversation.webp)

## 项目结构

```text
learn_eino/
├── README.md
├── GUIDE.md                  # 后续课程编写指南与分支约定
├── docs/screenshots/         # README 界面预览截图
│   ├── course-home.webp
│   └── lesson-02-conversation.webp
├── web/                      # 讲义站点：目录页、各课 HTML、共享样式与侧边栏
│   ├── index.html
│   ├── 01-hello-chatmodel.html
│   ├── 02-conversation.html
│   ├── 03-chattemplate.html
│   ├── 04-streaming.html
│   ├── stream-demo.html     # 第 04 课的流式演示页
│   ├── 05-tools.html
│   ├── tool-demo.html       # 第 05 课的工具调用演示页
│   ├── 06-model-advanced.html
│   ├── model-demo.html      # 第 06 课的模型配置演示页
│   ├── style.css
│   ├── app.js
│   └── chat.js
└── exercises/                # 每课一个独立 Go module
    ├── 01-hello-chatmodel/
    │   ├── go.mod / go.sum
    │   ├── main.go / server.go / vision.go
    │   ├── *_test.go
    │   └── README.md
    ├── 02-conversation/
    │   ├── go.mod / go.sum
    │   ├── main.go / message.go / reason.go / server.go / vision.go
    │   ├── *_test.go
    │   └── README.md
    ├── 03-chattemplate/
    │   ├── go.mod / go.sum
    │   ├── main.go / template.go / server.go
    │   ├── *_test.go
    │   └── README.md
    ├── 04-streaming/
    │   ├── go.mod / go.sum
    │   ├── main.go / stream.go / server.go
    │   ├── *_test.go
    │   └── README.md
    ├── 05-tools/
        ├── go.mod / go.sum
        ├── main.go / tool.go / server.go
        ├── *_test.go
        └── README.md
    └── 06-model-advanced/
        ├── go.mod / go.sum
        ├── main.go / model.go / wrapper.go / agentic.go / chat.go / tool.go / server.go
        ├── *_test.go
        └── README.md
```

## 快速开始

1. 在仓库根目录创建 `.env`（已被 gitignore，不会提交）：

   ```dotenv
   DEEPSEEK_API_KEY=sk-xxxx
   ```

2. 启动第 06 课的练习服务（前五课同理，把目录换成 `01-hello-chatmodel` / `02-conversation` / `03-chattemplate` / `04-streaming` / `05-tools`）：

   ```bash
   cd exercises/06-model-advanced
   go run .
   ```

3. 打开终端输出的讲义地址：

   ```text
   讲义入口（点击打开）：http://127.0.0.1:8080/
   ```

   在讲义页点击右下角「问 Eino」，即可在侧边栏和真实模型对话。
   第 06 课的 `POST /api/chat` 支持在 `options` 里传调用期 `model.Option`（温度、长度、停止词、工具选择等），
   并通过 `POST /api/agentic` 演示 `AgenticModel` / `AgenticMessage`；可以打开 `/model-demo.html` 调整选项，
   第 05 课也可以打开 `/tool-demo.html` 查看每次工具调用的参数与结果；
   第 04 课侧边栏默认走流式接口 `POST /api/stream`（SSE），回复逐块显示，顶部可切换「流式 / 非流式」，
   另外提供演示页 `/stream-demo.html` 与 `GET /api/stream/merge-demo`。

> 说明：练习项目的 `go.mod` 通过 `replace` 指向本地 Eino 源码，方便在 IDE 中跳转阅读框架实现；
> 如果本地源码不在默认位置，请按实际路径调整 `replace`。服务默认监听 `127.0.0.1:8080`，可用 `PORT` 环境变量覆盖。

## 测试与验证

在对应练习目录中执行：

```bash
go test -short ./...   # 只跑不联网的校验测试
go test ./...          # 额外真实调用 DeepSeek（消耗少量 token；无 Key 时自动跳过）
```

写新课时的完整交付清单与写作规范见 [GUIDE.md](GUIDE.md)。

## 课程目录

| 阶段 | 内容 | 课程 |
|---|---|---|
| 阶段 1 · 基础入门 | ChatModel、消息、模板、流式 | 01 ✅、02 ✅、03 ✅、04 ✅ |
| 阶段 2 · 组件与 RAG | Tool、Model 进阶、Embedding / Indexer、Retriever | 05 ✅、06 ✅、07–08 |
| 阶段 3 · 编排引擎 compose | Graph、Chain / Workflow、Branch / State、子图与中断 | 09–14 |
| 阶段 4 · 智能体 ADK | Runner、中间件、中断恢复、多智能体、容错 | 15–19 |
| 阶段 5 · 综合实战 | RAG + Tools + Graph、Agent + 流式 + 中断恢复 | 20–21 |

第 01 课说明见 [exercises/01-hello-chatmodel/README.md](exercises/01-hello-chatmodel/README.md)。
第 02 课说明见 [exercises/02-conversation/README.md](exercises/02-conversation/README.md)。
第 03 课说明见 [exercises/03-chattemplate/README.md](exercises/03-chattemplate/README.md)。
第 04 课说明见 [exercises/04-streaming/README.md](exercises/04-streaming/README.md)。
第 05 课说明见 [exercises/05-tools/README.md](exercises/05-tools/README.md)。
第 06 课说明见 [exercises/06-model-advanced/README.md](exercises/06-model-advanced/README.md)。

## 分支约定

- `main` 保持每课完成后的稳定状态。
- 每新增一课都先同步远端 `main`，再切出新分支，命名 `lesson/NN-slug`（如 `lesson/02-conversation`），
  在该分支完成讲义、练习项目和目录更新，提交并推送到远端，在 GitHub 上开 PR 合并到 `main`。
- **本地 `main` 只从远端 pull**：`git switch main && git pull --ff-only`。
  不要在本地执行 `git merge` / `git rebase` 把特性分支合并进 `main`，也不要直接在 `main` 上提交。
- 不要把多课混在同一个分支；课程合并后删除特性分支，再开始下一课。
