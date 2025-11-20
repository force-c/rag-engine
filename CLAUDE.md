# CLAUDE.md

本文件为 AI Coding Assistant 提供项目上下文，帮助快速进入研发状态。

---

## 1. 项目概览

- **模块名**：`github.com/force-c/rag-engine`
- **Go 版本**：1.24.0
- **定位**：多 Profile、可配置的检索增强生成（RAG）引擎，当前预置“博物馆导览 / 游戏攻略 / 小说设定”示例。
- **入口**：
  - `cmd/server/main.go` —— 提供 HTTP + SSE 聊天服务，支持多 Profile 并发运行。
  - `cmd/importer/main.go` —— 文档分块 + 向量化 + 写入 Milvus 的离线导入工具。

## 2. 目录速览

```
cmd/server        HTTP 服务入口，负责初始化容器、Profile 与 RAG Service
cmd/importer      数据导入工具，执行文档加载、分块、嵌入、写入
internal/api      Gin Server、SSE 输出、会话相关 REST API
internal/rag      RAG Service：检索、Prompt 构造、LLM 推理、会话记忆
internal/retriever    封装向量检索逻辑（Milvus + Embedding）
internal/document     文档加载 & 分块
internal/embedding    Ollama bge-m3 客户端
internal/vectorstore  Milvus SDK 封装（建表、写入、检索、健康检查）
internal/memory       Redis 会话记忆管理
internal/profile      Profile 管理器，负责解析 profiles/*.yaml
internal/llm          LLM 客户端接口 + Deepseek/Ollama 工厂
internal/config       conf.yaml + .env + 环境变量加载
internal/container    依赖注入容器（提供共享资源）
static/               Web 前端
profiles/             多场景配置文件
docs/requirements     需求说明
```

## 3. 配置体系

1. **`conf.yaml`**：公共配置（端口、日志、RAG 默认参数、文档切片等）。
2. **`.env`**：敏感信息和外部依赖连接（`MILVUS_*`、`REDIS_*`、`OLLAMA_HOST`、`DEEPSEEK_*`）。
3. **`profiles/*.yaml`**：每个场景的知识库、LLM、UI 和特性开关。结构要点：
   - `collection_name`：导入器和检索器使用的 Milvus 集合。
   - `document.chunk_size / chunk_overlap / supported_formats`：导入器分块策略。
   - `llm.backend`：`ollama` 或 `deepseek`，其余参数（模型名、温度、MaxTokens、Prompt 模板）在该节点配置。
   - `rag.top_k`、`rag.similarity_threshold`：Retriever 行为。
   - `features.enable_rag / enable_memory`：是否启用检索增强与会话记忆，未设置时继承 `conf.yaml` 全局值。
   - `ui`：Web 端展示文案（title / welcome_message / placeholder）。

`internal/config.Config` 负责加载配置。顺序是：环境变量（含 `.env`） > `conf.yaml` > 默认值。Profile 通过 `internal/profile/manager.go` 延迟加载并缓存。

## 4. 核心流程

### 4.1 导入器 (`cmd/importer/main.go`)
1. 读取 `conf.yaml` 和 `.env`，初始化日志、Embedding 客户端（Ollama）、Milvus 客户端、Profile 管理器。
2. `document.Processor` 加载 `--data-dir` 中的文件（支持 pdf/txt/docx）。
3. `document.ChunkDocuments` 按 Profile 配置切片。
4. `embedding.Client` 批量向量化（`EmbedBatch`）。
5. `vectorstore.Client` 将块写入 Profile 的 `collection_name`，若集合不存在先 `CreateCollection`。

### 4.2 服务端 (`cmd/server/main.go` + `internal/api/server.go`)
1. 启动阶段创建共享容器：`config.Config`、`logger.Logger`、Redis、Embedding Client、Milvus Client、Profile Manager。
2. 对 `--profiles` 列表逐个构建 RAG Service：
   - `llm.NewClient` 根据 Profile backend 创建 Deepseek 或 Ollama 推理 client。
   - `retriever.NewRetriever` 注入 Embedding Client + Milvus VectorStore。
   - `memory.NewManager`（可选）基于 Redis/TTL/MaxHistory 管理对话历史。
3. Gin 路由：
   - `GET /` & `/static/*`：前端页面。
   - `GET /api/config`：返回 UI 文案。
   - `GET /api/profiles`：列出可用 Profile。
   - `POST /api/chat`：SSE 流式对话（必须携带 `user_id`、`profile_name`、`question`，可选 `session_id`）。
   - `/api/auth`、`/api/session/*`：面向前端的会话管理接口。
4. `rag.Service.QueryStream`：根据 `enable_rag` 选择 `buildRAGMessages` 或 `buildDirectMessages`，可选地从 Redis 读取/写入历史，再调用 `llm.Client.GenerateStream` 把输出推到 SSE 流。

## 5. 关键模块

- **`internal/container`**：容器暴露 `GetConfig / GetLogger / GetRedisClient / GetEmbeddingClient / GetVectorStore / GetProfileManager`，server 与 importer 共用。
- **Embedding (`internal/embedding`)**：当前实现 `OllamaClient`，封装 `Embed` 与 `EmbedBatch`，参数来自 `conf.yaml.embedding` + `.env` 的 `OLLAMA_HOST`。
- **VectorStore (`internal/vectorstore`)**：对 milvus-sdk-go 的轻封装，提供 `CreateCollection`、`HasCollection`、`Insert`、`Search`、`Close`。
- **Retriever (`internal/retriever`)**：整合 Embedding 与 VectorStore，负责 Query -> embedding -> Milvus search，返回 `[]types.Document`。
- **Prompt (`internal/prompt`)**：根据 Profile 中的模板与变量构造系统消息、RAG 信息块，支持直答与 RAG 两种模式。
- **Memory (`internal/memory`)**：包装 Redis List，提供 `GetHistoryWithUser`、`AddMessagesWithUser` 等方法，history 保存为 Eino `schema.Message`。
- **LLM (`internal/llm`)**：接口定义 + 工厂。Deepseek 使用 API Key + BaseURL，Ollama 直连本地模型。对外暴露 `Generate` / `GenerateStream`。
- **API (`internal/api/server.go`)**：SSE 输出通过 `responseCollector` 同时收集文本与补全，必要时写会话历史，强制要求 profile/user ID 避免数据串场。

## 6. 常用命令

```bash
# 导入示例数据
go run ./cmd/importer --profile=museum --data-dir=./data-example/museum

# 启动多场景服务
go run ./cmd/server --profiles=museum,game,novel --default=museum

# 运行单元测试
go test ./...
```

## 7. 开发提示

- **调试 Profile**：修改 `profiles/*.yaml` 后需要重启 server/importer；后续可考虑热加载。
- **Milvus 连接**：`MILVUS_HOST` 需包含端口（例如 `localhost:19530`）。若在 Docker 中运行 Milvus，记得给 Go 程序访问权限。
- **Redis 可选**：如果关闭会话记忆，可暂时不提供 Redis 配置；RAG Service 会跳过 memory 初始化。
- **Prompt 校验**：Profile 里的 prompt 模板交由 `internal/prompt/manager.go` 渲染，确保模板字段在 `variables` 中全部提供。
- **日志**：Zap Logger 的 level/format 在 `conf.yaml.log` 中设置，生产中建议使用 JSON 格式方便收集。

## 8. 待扩展方向

1. Milvus 索引/分区管理与健康检查。
2. Profile 热更新与状态探针。
3. VectorStore 抽象层，支持其他数据库（Chroma/PGVector）。
4. 工具调用/函数调用能力，扩展 profile 的 `features`.
5. 监控指标（向量检索耗时、LLM Token、导入进度等）。

---

如需更多业务背景或产品需求，请参考 `docs/requirements` 目录。
