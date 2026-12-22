# 学 Eino · 后续内容编写指南

这份文档给“后续继续写讲义和练习项目”的人（或 AI）使用。目标是让每一课都保持现有 01 课的形态：
**一页叙事式讲义 + 一个独立可运行的 Go 练习项目**，聚焦 Eino，读起来不像 API 文档。

---

## 1. 定位与教学原则

- **读者**：会 Go、了解 LLM 基本概念，想系统掌握 Eino 的开发者。
- **一课的边界**：一个主概念 + 最多两个辅助概念，配 2 段左右的大块代码走读。
- **讲解顺序**：先读完整代码，再在代码块后用连贯文字解释其中首次出现的对象、接口和字段。
- **用到才讲**：不在开头铺 API 清单 / 对象清单；例如 `schema.Message` 在第 1 课讲到消息时介绍，
  `StreamReader` 的复制与合并留到流式课，`ToolCall` 留到工具课。
- **文字为主、图表克制**：细节靠文字讲清楚；全页最多 1–2 个简洁流程图（复用 `.diagram` 等样式），
  不堆字段表、接口方法卡片或满屏方框，避免变成传统 API 文档。
- **知识要真实**：代码以仓库里可运行的项目为准；API 名称、签名、字段名必须与本地
  `git_repo/eino` 源码核对后再写。
- **讲义只讲 Eino**：不写跨域 / CORS、端口占用、部署运维、常见坑、动手练习、参考答案；
  Web 层（Gin、静态托管、`.env` 加载、`/api/chat` 约定）只在“启动练习”和必要的一句代码说明里出现。

---

## 2. 课程总规划：5 个阶段，21 课

| # | 课程 | 核心 Eino 内容 | 主要源码位置 | 练习形态建议 |
|---|---|---|---|---|
| **阶段 1 · 基础入门** |
| 01 | 你好，ChatModel ✅ | `schema.Message`、`model.BaseChatModel`、`Generate`、DeepSeek 组件 | `schema/`、`components/model`、`eino-ext/components/model/deepseek` | 已完成：最小对话服务 |
| 02 | 对话与消息 | 角色、多轮历史、多模态消息字段、`ReasoningContent` | `schema/message.go` | 多轮对话 + 消息构造演示（可含图片消息） |
| 03 | ChatTemplate | `ChatTemplate.Format`、变量注入、`MessagesPlaceholder` | `components/prompt`、`schema/message.go` | 系统提示 + 模板拼装接口 |
| 04 | 流式输出 | `Stream` / `Invoke`、`Collect`、`StreamReader` 的 Copy / Close / Merge、chunk 合并 | `schema/stream.go`、`compose/stream_concat.go` | 流式输出接口 + 简单流式页面演示 |
| **阶段 2 · 组件与 RAG** |
| 05 | Tool 与工具调用 | `BaseTool` / `InvokableTool` / `StreamableTool`、`utils.InferTool`、`BindTools` vs `WithTools` | `components/tool`、`components/tool/utils`、`schema/tool.go` | 一个自定义工具 + 工具调用闭环 |
| 06 | Model 组件进阶 | 调用期 `model.Option`、`ToolCallingChatModel`、`AgenticModel` / `AgenticMessage`、重试/失败切换封装 | `components/model`、`adk/retry_chatmodel.go`、`adk/failover_chatmodel.go` | 模型配置与工具绑定接口 |
| 07 | Embedding、Indexer 与 Document | `schema.Document`、Embedding 接口、Indexer、DocumentLoader、分块 | `components/embedding`、`components/indexer`、`components/document`、`schema/document.go` | 内存索引构建接口 |
| 08 | Retriever 与 RAG 管线 | `Retriever` 接口、`flow/retriever` 的 parent / multiquery / router、RAG 编排 | `components/retriever`、`flow/retriever/*` | 最小 RAG 问答接口 |
| **阶段 3 · 编排引擎 compose** |
| 09 | Graph 编排入门 | `compose.Graph`、节点/边、`AddLambdaNode`、`Compile`、`Invoke` / `Stream` | `compose/graph.go`、`compose/runnable.go` | 校验 → 模型 → 格式化的小图 |
| 10 | Chain、Workflow 与 DAG | 三种编排 API 的差异与适用场景、字段映射 | `compose/chain.go`、`compose/workflow.go`、`compose/dag.go`、`compose/field_mapping.go` | 同一流程的多种编排对比 |
| 11 | Branch 与 State | `AddBranch` 条件路由、`WithState` / `WithGenLocalState`、状态读写 | `compose/branch.go`、`compose/state.go` | 带路由与状态计数的图 |
| 12 | 图内流式与 StreamReader | 图内流式传递、`Collect`、`StreamReader` 的 Copy / Merge、流式边界 | `compose/pregel.go`、`schema/stream.go` | 图内流式节点演示 |
| 13 | ToolsNode 与 ReAct | `compose.ToolsNode`、`ToolsNodeConfig`、`flow/agent/react` | `compose/tool_node.go`、`flow/agent/react` | 用图实现工具调用的智能体 |
| 14 | 子图、FieldMapping 与 Checkpoint | `AddGraphNode` 嵌套子图、输入输出映射、checkpoint、`Interrupt` / `Resume` | `compose/graph.go`、`compose/checkpoint.go`、`compose/interrupt.go` | 可中断恢复的图流程 |
| **阶段 4 · 智能体 ADK** |
| 15 | ADK 入门：ChatModelAgent 与 Runner | `ChatModelAgentConfig`、`adk.NewRunner`、`Runner.Query` 事件流、回合循环 | `adk/chatmodel.go`、`adk/runner.go`、`adk/flow.go` | 带事件的智能体接口 |
| 16 | 中间件与 Callbacks | ADK 中间件（摘要、裁剪、技能、工具搜索等）、`callbacks` 埋点与追踪 | `adk/middlewares/*`、`callbacks/` | 接入中间件的智能体 |
| 17 | Interrupt / Resume 与文件系统 | ADK 中断恢复、checkpoint、`filesystem` 后端、`plantask` | `adk/interrupt.go`、`adk/filesystem`、`adk/middlewares/plantask` | 需要人工确认的流程 |
| 18 | 多智能体协作 | `adk/prebuilt` 的 supervisor / deep / plan-execute、Agent 作为工具、确定性转交 | `adk/prebuilt/*`、`adk/agent_tool.go` | 主从多智能体接口 |
| 19 | ADK 进阶：容错与上下文工程 | retry / failover ChatModel、上下文压缩、`agentsmd`、摘要中间件组合 | `adk/retry_chatmodel.go`、`adk/failover_chatmodel.go`、`adk/middlewares/*` | 带容错配置的智能体 |
| **阶段 5 · 综合实战** |
| 20 | 端到端项目（一）：RAG + Tools + Graph | 检索 + 工具 + 编排组合 | 综合 `components/*`、`flow/*`、`compose/` | 可检索、可调用工具的业务流程 |
| 21 | 端到端项目（二）：Agent + 流式 + 中断恢复 | ADK + 流式 + 人工确认 + 观测 | 综合 `adk/`、`callbacks/`、`schema/stream.go` | 完整的端到端小应用 |

> 说明：可以按需拆成更多小节，但不建议再减少——少于 18 课会挤掉 RAG / compose 细节 / ADK 中后段内容；
> 也不建议每课只讲一个函数，否则会退回 API 文档的感觉。

---

## 3. 每课的交付物

新增第 `NN` 课时，需要交付并更新下面几处：

0. **在本课的新分支上开发**：先切到 `main` 并只从远端拉取（`git switch main && git pull --ff-only`），
   再切出 `lesson/NN-slug` 分支（如 `lesson/02-conversation`），本课所有文件改动都提交在这个分支上；
   不要把多课混在同一个分支，也不直接往 `main` 提交。
1. `web/NN-slug.html`：讲义页面。
2. `exercises/NN-slug/`：独立可运行的 Go module。
3. `web/index.html`：
   - 把该课对应的 `.lesson-row.placeholder` 改成 `<a class="lesson-row available" href="NN-slug.html">`；
   - 状态从「待建」改成「可学习」；
   - 更新该阶段 `module-meta`（如 `1 / 4 已开放`）和进度条宽度、页头统计；
   - 补全 `data-search` 关键词；
   - 如新增阶段，仿照现有 `<details class="module">` 添加。
4. 相邻课程的 pager 链接（上一课 / 下一课）。
5. 对应练习目录的 `README.md`（讲义的精简文字版）。

> 分支约定：课程分支统一命名为 `lesson/NN-slug`，与讲义文件名一致；完成后把特性分支推送到远端，
> 在 GitHub 上开 PR 合并到远端 `main`。**本地 `main` 只从远端 pull（推荐 `git pull --ff-only`），
> 不要在本地执行 `git merge` / `git rebase` 把特性分支合并进 `main`**；合并完成后切回 `main`
> 拉取最新代码，再开始下一课。
>
> **给 AI / 协作者的额外约定**：完成本课改动并推送本课分支后就停留在该分支上，
> 不要自动切回本地 `main`，也不要自动在本地合并、rebase 或改写本地 `main`；
> 只有用户明确要求，或远端 PR 已合并后需要同步时，才切回 `main` 并执行 `git pull --ff-only`。

---

## 4. 讲义页面规范

### 4.1 页面骨架

沿用 `web/01-hello-chatmodel.html` 的结构：

```html
<header class="topbar"> ... </header>
<main>
  <div class="hero">
    <span class="eyebrow">Lesson NN</span>
    <h1>课程标题</h1>
    <p class="lead">...</p>
  </div>

  <h2 id="goals">本课目标</h2>
  <ul>3 条，用中文说清能做什么，不堆术语</ul>

  <h2 id="start">启动练习</h2>
  <p>API Key / 如何启动；终端会输出讲义链接</p>

  <h2 id="walkthrough">代码走读</h2>
  <!-- 1 个简洁流程图（可选） -->
  <div class="diagram"> ... </div>

  <h3>走读一：...</h3>
  <pre><code>完整的一段代码</code></pre>
  <p>代码后集中解释：首次出现的对象 / 接口 / 字段</p>

  <h3>走读二：...</h3>
  <pre><code>完整的一段代码</code></pre>
  <p>代码后集中解释</p>

  <h2 id="verify">运行与验证</h2>
  <pre><code>go test -short ./...
go test ./...</code></pre>

  <h2 id="next">下一课</h2>
  <p>预告</p>

  <nav class="pager">
    <a href="NN-prev.html">← 上一课</a>
    <a href="NN-next.html">下一课 →</a>
  </nav>
</main>
<footer>...</footer>
<script src="chat.js"></script>
<script src="app.js"></script>
```

### 4.2 写作要求（来自已确认的偏好）

1. **代码先行，大块走读**：每课 2 段左右完整、可读的代码块（如“构造组件”和“一次调用/一次图执行”），
   不要把同一段逻辑拆成很多小步骤、小代码块。必要时可在 `<details>` 中放完整函数供对照。
2. **走读之后再介绍**：对象、接口、字段在代码块之后的文字里首次解释，结合刚看到的代码说明；
   不要提前做“对象一览 / 核心 API 表”。
3. **不要传统 API 文档**：避免字段表、接口方法卡片、满屏方框；文字能讲清的用文字讲。
   流程类内容可以配一张简洁流程图（`.diagram` + `.flow`），但全页控制在 1–2 张以内。
4. **不用写**：跨域 / CORS、端口冲突、部署、常见坑、动手练习、参考答案（这些已经被明确移出讲义）。
5. **聚焦 Eino**：Gin / HTTP / 静态托管等 Web 层只做必要说明（一两句话或一段简短 callout），
   核心篇幅给 Eino 的模型、消息、组件、编排、智能体。
6. **首次出现的对象必须讲清楚**：例如 `schema.Message` 讲 `Role` / `Content` / 构造函数；
   `model.BaseChatModel` 讲接口两个方法；`schema.StreamReader` 讲读取、关闭、只能消费一次；
   `model.Option` 讲调用期选项。后续课程再次遇到时直接引用，不再重复展开。
7. **代码块与高亮**：`web/app.js` 会根据内容自动识别 Go / Bash / JSON / dotenv 并着色；
   目录树和流程图（含 `├──`、`▼`、`│`）不参与高亮。代码中如出现 `<`、`&` 记得 HTML 转义。
8. **可复用的样式类**：`hero` / `eyebrow` / `lead` / `callout` / `callout warn` / `steps` / `grid-cards` /
   `card-box` / `diagram` / `flow` / `flow-node` / `msg-strip` / `struct-box` 等都在 `web/style.css` 中；
   新增样式请追加到 `style.css`，保持同一套配色与间距。

### 4.3 讲义文件命名

- `web/NN-kebab-slug.html`（如 `02-conversation.html`、`04-streaming.html`）。
- 讲义页中不要放真实 API Key。

---

## 5. Go 练习项目规范

### 5.1 目录与独立 module

- 目录：`exercises/NN-kebab-slug/`，与讲义同名。
- 每个目录都是独立 Go module，有自己的 `go.mod` / `go.sum`，不依赖其他课的代码。

`go.mod` 参考 01 课：

```go
module learn_eino/NN-kebab-slug

go 1.25.0

require (
    github.com/cloudwego/eino v0.7.13
    github.com/cloudwego/eino-ext/components/model/deepseek v0.1.7
    github.com/gin-gonic/gin v1.12.0
    github.com/joho/godotenv v1.5.1
)

// 指向本地 Eino 源码，方便 IDE 直接跳转阅读框架实现
replace github.com/cloudwego/eino => ../../../../git_repo/eino
```

按课程需要引入 `eino-ext` 的其他组件（如 embedding、retriever、indexer、document loader 等），
版本与本地环境一致即可。

### 5.2 推荐文件结构

```
exercises/NN-kebab-slug/
├── go.mod
├── go.sum
├── main.go           # 加载 .env、构造模型/组件、启动 Gin 服务、打印讲义链接
├── server.go         # 请求/响应结构、处理函数；按课扩展接口
├── <feature>.go      # 该课核心逻辑（tool.go / graph.go / rag.go / agent.go ...）
├── server_test.go    # 不联网的校验测试
├── main_test.go      # 配置/构造测试 + 真实 DeepSeek 冒烟测试（无 Key 或 -short 跳过）
└── README.md         # 讲义的精简文字版
```

复用 01 课的脚手架约定：

- **服务**：Gin 托管 `web/` 讲义（`r.StaticFS("/", http.Dir(webDir))`），注册 `POST /api/chat`；
  保留 `withCORS()` 中间件（功能需要，讲义不写它）。
- **定位讲义**：`webRoot()` 依次找 `../../web` 与 `web`（含 `index.html`），在练习目录或根目录
  运行 `go run` 都能启动；启动时打印 `讲义入口（点击打开）：http://127.0.0.1:8080/`。
- **Key 读取**：`loadDotEnv()` 先加载当前目录 `.env`，没有则回退 `../../.env`；
  只从服务端读取，绝不写进前端或日志。
- **端口**：默认 `127.0.0.1:8080`，支持 `PORT` 环境变量覆盖。
- **侧边栏**：`web/chat.js` 是共享侧边栏，自动探测同源 `/api/chat`，回退 `http://127.0.0.1:8080/api/chat`。

### 5.3 一课一个核心演示接口

- 默认复用侧边栏的 `POST /api/chat`（单轮/多轮由前端携带 `messages`）。
- 如果该课要演示不同能力（流式、工具调用、检索、中断等），可以：
  - 增加一个轻量接口（如 `POST /api/stream`、`POST /api/tool`、`POST /api/rag`），
    在讲义里给出对应的 curl 示例或简单页面演示；
  - 需要特殊交互时，优先在练习项目里用少量原生 HTML/JS 或复用 `web/` 的样式完成，不要引入前端框架；
  - 保持已有 `/api/chat` 可用，避免破坏共享侧边栏。
- 练习保持“小而聚焦”，不要把多课内容塞进一个项目。

### 5.4 测试约定

- `server_test.go`：不联网的输入校验、类型转换、图结构 / 编译测试等。
- `main_test.go`：空 Key 报错测试 + 真实 DeepSeek 冒烟测试；
  冒烟测试在未配置 Key 或 `go test -short` 时 `t.Skip`，避免无谓消耗。
- 每课至少保证：`go test -short ./...` 全部通过，且 `go vet ./...`、`gofmt -l .` 干净。

---

## 6. 新增一课的操作清单

0. **建分支**：`git switch main && git pull --ff-only` 同步远端后再切出本课分支
   `git switch -c lesson/NN-slug`，后续改动都在这个分支上完成。
1. **读源码**：先在本地 `git_repo/eino` 中核对本课涉及的接口、构造器和示例（测试文件是最好的用法参考）。
2. **建练习项目**：
   - 复制 01 课的服务脚手架（main/server/tests），按本课主题改名 module；
   - 实现核心 Eino 逻辑与接口，补充不联网测试；
   - 确保启动后打印讲义链接，访问 `/` 能看到讲义。
3. **写讲义**：
   - 从 `web/01-hello-chatmodel.html` 复制骨架；
   - 更新标题、目标、启动方式、2 段走读代码、代码后的文字介绍、运行验证、下一课；
   - 不自作主张加入“常见坑 / 动手练习 / 跨域”等内容。
4. **更新目录页**：
   - `web/index.html`：把对应行改为可点击、更新阶段进度与统计；
   - 若本课新增了阶段，添加新的 `<details class="module">`。
5. **更新相邻课的 pager**（上一课下一课链接）。
6. **验证**（全部通过才算完成）：
   - `gofmt -l .` 无输出、`go vet ./...` 通过；
   - `go test -short ./...` 通过、`go test ./...` 通过（或真实调用成功）；
   - 实际启动服务：`GET /` 返回讲义、`POST /api/chat`（或本课接口）返回预期结果；
   - `node --check web/app.js web/chat.js` 通过；
   - 讲义 HTML 标签平衡（可用 Python `html.parser` 检查）；
   - 扫描工作区确认没有把 API Key 写进任何非 `.env` 文件；
   - 验证完停掉本地服务，确保 8080 端口释放；
   - 不破坏已有课程页面及其链接。
7. **提交与合并**：在本课分支上提交全部改动并推送到远端，在 GitHub 上开 PR 合并到远端 `main`；
   合并后本地切回 `main` 执行 `git pull --ff-only` 同步，**不要在本地把特性分支 merge 进 `main`**。
   若 PR 尚未合并，完成推送后就留在本课分支，不要自动切回本地 `main`。

---

## 7. 常见写作节奏建议

- **每课开场**：一句话说清这一课要跑通什么（对应到一次调用 / 一个图 / 一个智能体）。
- **走读一**：组件 / 模型的构造与配置（如构造 ChatModel、Tool、Embedder、Indexer、Graph）。
- **走读二**：一次真正的执行（Generate / Stream / Graph.Invoke / Runner.Query），
  代码后依次讲清：用到的接口与字段 → 数据怎么流动 → 返回值怎么读。
- **篇幅控制**：正文 600–1200 字左右 + 2 段核心代码；宁可聚焦一个点讲透，也不要塞满。
- **回扣前课**：复用前课出现的类型和方法（如 `schema.Message`、`model.BaseChatModel`）时直接使用，
  需要时用一句话指出“这就是第 01 课认识的……”。
