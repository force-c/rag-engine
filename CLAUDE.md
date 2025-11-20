# CLAUDE.md

本文件为 AI 助手（Claude Code）提供项目上下文，帮助快速理解和开发本项目。

## 项目概述

**rag-engine** 是一个通用的、面向多知识库场景的 RAG（检索增强生成）引擎。

- **模块名称**: `github.com/force-c/rag-engine`
- **Go 版本**: 1.24.4
- **核心特性**: 通过 Profile 配置支持多场景切换（博物馆、法律、游戏攻略等）

## 核心设计原则

1. **绝对通用性**: 代码层面不包含任何垂直业务词汇（museum、legal、game 等）
2. **配置驱动**: 所有业务差异通过 `profiles/*.yaml` 配置文件解决
3. **统一抽象**: LLM 调用必须使用 Eino 框架，禁止直接调用原始 SDK

## 目录结构

```
/rag-engine
├── cmd/
│   ├── importer/              # 资料导入工具
│   └── server/                # 主服务
├── internal/                  # 私有代码（不能被外部项目导入）
│   ├── config/                # 配置管理
│   ├── container/             # 依赖注入容器
│   ├── embedding/             # 向量化服务
│   ├── vectorstore/           # Milvus 操作
│   ├── llm/                   # LLM 调用（Eino）
│   ├── rag/                   # RAG 核心逻辑
│   ├── session/               # 会话管理
│   ├── profile/               # Profile 管理
│   ├── api/                   # HTTP handlers
│   ├── logger/                # 日志组件
│   └── types/                 # 类型定义
├── profiles/                  # 场景配置文件
│   ├── museum.yaml
│   ├── legal.yaml
│   └── default.yaml
├── static/
│   └── index.html
├── docs/
│   └── requirements/          # 需求文档
├── conf.yaml                  # 系统配置
├── .env                       # 环境变量
└── README.md
```

**说明**：本项目是独立应用，所有代码放在 `internal/` 下，Go 编译器会强制防止外部项目导入。

## 配置系统设计

### 配置分层原则

1. **conf.yaml** - 系统级静态配置
   - 服务端口、日志级别
   - 文件路径、超时时间
   - 不包含敏感信息

2. **.env** - 动态敏感配置（不提交 git）
   - 数据库连接（Milvus、Redis）
   - API Key（Deepseek、Ollama）
   - 密码、Token 等敏感信息

3. **profiles/*.yaml** - 场景配置
   - 知识库名称（collection_name）
   - LLM 后端选择（backend: ollama/deepseek）
   - LLM 系统提示词（system_prompt）
   - UI 展示文案（title、welcome_message）
   - RAG 参数（top_k、chunk_size）

### 配置加载优先级

```
环境变量 > .env 文件 > conf.yaml > 默认值
```

## 技术栈

| 组件 | 技术选型 | 说明 |
|------|---------|------|
| Web 框架 | **Eino** | 字节跳动 LLM 应用框架（HTTP/SSE/WebSocket） |
| LLM 调用 | **Eino Client** | 统一 LLM 调用接口（支持 Ollama/Deepseek） |
| Embedding | **bge-m3** | 通过 Ollama 调用 |
| 向量数据库 | **Milvus** | Standalone 模式 |
| 会话存储 | **Redis** | 存储对话历史 |
| 配置管理 | **Viper** | 支持 yaml/env 多来源 |
| 日志 | **Zap** | JSON 格式结构化日志 |

## 核心工作流

### 1. 资料导入流程（cmd/importer）

```bash
go run ./cmd/importer --profile=museum --data-dir=./data-example/museum
```

**执行步骤**:
1. 加载 `profiles/museum.yaml` 获取 `collection_name`
2. 递归读取指定目录的文档（PDF/TXT/DOCX）
3. 文本分块（默认 800 字符 + 100 overlap，可配置）
4. 调用 bge-m3 生成向量
5. 插入 Milvus 对应 collection（自动创建 + HNSW 索引）

### 2. 问答服务流程（cmd/server）

```bash
go run ./cmd/server --profile=museum
```

**API 接口**:
- `GET /` - 返回聊天页面（动态替换 profile 配置）
- `POST /api/chat` - SSE 流式问答（支持 session_id）

**RAG 流程**:
```
用户问题
  → bge-m3 向量化
  → Milvus 检索 Top-K
  → 拼接 Prompt（系统提示 + 参考资料 + 用户问题）
  → Eino 调用 LLM 流式生成
  → SSE 推送响应
```

## 开发规范

### 代码注释要求

- **函数注释**: 中文，简洁明了，说明用途和参数
- **配置字段**: 必须有中文注释，说明用途和示例
- **复杂逻辑**: 关键步骤添加行内注释

**示例**:
```go
// LoadConfig 加载系统配置和指定的 profile 配置
// profile: 场景名称（如 "museum"、"legal"）
func LoadConfig(profile string) (*Config, error) {
    // 先加载 conf.yaml 基础配置
    viper.SetConfigName("conf")
    // 再加载环境变量覆盖敏感信息
    viper.AutomaticEnv()
    ...
}
```

### 错误处理原则

1. **外部依赖**: 必须处理连接失败、超时等错误
2. **日志记录**: 错误信息必须包含上下文（使用 zap.Error）
3. **用户友好**: API 返回的错误信息要对用户友好

### Prompt 模板规范

所有 LLM 系统提示必须严格限定回答范围：

```
你是一个专业的知识库助手。
你只能基于下方《参考资料》回答问题。
如果参考资料中没有相关信息，直接回复"我不知道"或"资料中未提及"。
禁止编造、禁止泛化、禁止加入外部知识。
```

## 依赖注入规范

本项目采用 **Container 模式** 实现依赖注入，统一管理所有中立资源和通用组件。

### Container 设计原则

1. **统一管理**: Container 负责管理所有跨层级、跨模块的公共资源
2. **接口驱动**: Container 定义为接口，便于测试和扩展
3. **单一职责**: Container 只负责资源的存储和获取，不包含业务逻辑
4. **显式传递**: 通过构造函数显式传递 Container，避免隐式依赖

### Container 管理的资源

Container 应该包含以下类型的资源：

- **数据库连接**: Milvus、Redis 等持久化层连接
- **配置管理**: 系统配置、Profile 配置访问接口
- **日志组件**: 统一的日志记录器
- **Embedding 客户端**: 向量化服务（Ollama bge-m3）
- **LLM 客户端**: Eino 客户端实例
- **缓存管理**: 内存缓存、查询结果缓存
- **业务通用组件**: Session 管理、Profile 管理等

### 实现规范

#### 1. Container 接口定义 (internal/container/container.go)

```go
package container

import (
    "rag-engine/internal/config"
    "rag-engine/internal/embedding"
    "rag-engine/internal/llm"
    "rag-engine/internal/logger"
    "rag-engine/internal/profile"
    "rag-engine/internal/session"
    "rag-engine/internal/vectorstore"

    "github.com/redis/go-redis/v9"
)

// Container 依赖注入容器接口
type Container interface {
    // 基础资源
    GetConfig() *config.Config
    GetLogger() *logger.Logger

    // 数据库连接
    GetMilvusClient() vectorstore.Client
    GetRedisClient() *redis.Client

    // AI 服务
    GetEmbeddingClient() embedding.Client
    GetLLMClient() llm.Client

    // 业务通用组件
    GetSessionManager() session.Manager
    GetProfileManager() profile.Manager
}

// container 结构体实现
type container struct {
    config           *config.Config
    logger           *logger.Logger
    milvusClient     vectorstore.Client
    redisClient      *redis.Client
    embeddingClient  embedding.Client
    llmClient        llm.Client
    sessionManager   session.Manager
    profileManager   profile.Manager
}

// NewContainer 创建容器实例
func NewContainer(
    cfg *config.Config,
    logger *logger.Logger,
    milvusClient vectorstore.Client,
    redisClient *redis.Client,
    embeddingClient embedding.Client,
    llmClient llm.Client,
    sessionManager session.Manager,
    profileManager profile.Manager,
) Container {
    return &container{
        config:          cfg,
        logger:          logger,
        milvusClient:    milvusClient,
        redisClient:     redisClient,
        embeddingClient: embeddingClient,
        llmClient:       llmClient,
        sessionManager:  sessionManager,
        profileManager:  profileManager,
    }
}

// 实现接口方法
func (c *container) GetConfig() *config.Config           { return c.config }
func (c *container) GetLogger() *logger.Logger           { return c.logger }
func (c *container) GetMilvusClient() vectorstore.Client { return c.milvusClient }
func (c *container) GetRedisClient() *redis.Client       { return c.redisClient }
func (c *container) GetEmbeddingClient() embedding.Client { return c.embeddingClient }
func (c *container) GetLLMClient() llm.Client             { return c.llmClient }
func (c *container) GetSessionManager() session.Manager   { return c.sessionManager }
func (c *container) GetProfileManager() profile.Manager   { return c.profileManager }
```

#### 2. Container 初始化 (cmd/server/main.go)

```go
package main

import (
    "log"
    "os"
    "os/signal"
    "syscall"

    "rag-engine/internal/api"
    "rag-engine/internal/config"
    "rag-engine/internal/container"
    "rag-engine/internal/embedding"
    "rag-engine/internal/llm"
    "rag-engine/internal/logger"
    "rag-engine/internal/profile"
    "rag-engine/internal/session"
    "rag-engine/internal/vectorstore"

    "github.com/redis/go-redis/v9"
    "go.uber.org/zap"
)

func main() {
    // 1. 加载配置
    cfg, err := config.Load()
    if err != nil {
        log.Fatalf("加载配置失败: %v", err)
    }

    // 2. 初始化基础组件
    logger := logger.New(cfg)
    logger.Info("配置加载成功")

    // 3. 初始化数据库连接
    milvusClient, err := vectorstore.NewMilvusClient(cfg.Milvus, logger)
    if err != nil {
        logger.Fatal("Milvus 连接失败", zap.Error(err))
    }

    redisClient := redis.NewClient(&redis.Options{
        Addr:     cfg.Redis.Addr,
        Password: cfg.Redis.Password,
        DB:       cfg.Redis.DB,
    })

    // 4. 初始化 AI 服务
    embeddingClient := embedding.NewOllamaClient(cfg.Ollama, logger)
    llmClient := llm.NewEinoClient(cfg.Eino, logger)

    // 5. 初始化业务组件
    sessionManager := session.NewManager(redisClient, logger)
    profileManager := profile.NewManager(cfg, logger)

    // 6. 创建 Container
    container := container.NewContainer(
        cfg,
        logger,
        milvusClient,
        redisClient,
        embeddingClient,
        llmClient,
        sessionManager,
        profileManager,
    )

    // 7. 启动服务（传递 Container）
    server := api.NewServer(container)
    go func() {
        if err := server.Start(); err != nil {
            logger.Fatal("服务启动失败", zap.Error(err))
        }
    }()

    // 8. 优雅关闭
    quit := make(chan os.Signal, 1)
    signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
    <-quit

    logger.Info("正在关闭服务...")
    if err := server.Stop(); err != nil {
        logger.Error("关闭服务时出错", zap.Error(err))
    }
}
```

#### 3. 业务层使用 (internal/api/handler.go)

```go
package api

import (
    "context"
    "fmt"

    "rag-engine/internal/container"
    "rag-engine/internal/types"

    "go.uber.org/zap"
)

// ChatHandler 聊天处理器
type ChatHandler struct {
    container container.Container
}

// NewChatHandler 创建聊天处理器
// container: 依赖注入容器，提供所有需要的资源
func NewChatHandler(container container.Container) *ChatHandler {
    return &ChatHandler{
        container: container,
    }
}

// HandleChat 处理聊天请求
func (h *ChatHandler) HandleChat(ctx context.Context, req *types.ChatRequest) (*types.ChatResponse, error) {
    // 通过 Container 获取所需资源
    logger := h.container.GetLogger()
    embClient := h.container.GetEmbeddingClient()
    vectorStore := h.container.GetMilvusClient()
    llmClient := h.container.GetLLMClient()

    logger.Info("处理聊天请求", zap.String("question", req.Question))

    // 1. 向量化用户问题
    embedding, err := embClient.Embed(ctx, req.Question)
    if err != nil {
        logger.Error("向量化失败", zap.Error(err))
        return nil, fmt.Errorf("向量化失败: %w", err)
    }

    // 2. 检索相关文档
    docs, err := vectorStore.Search(ctx, req.CollectionName, embedding, req.TopK)
    if err != nil {
        logger.Error("检索失败", zap.Error(err))
        return nil, fmt.Errorf("检索失败: %w", err)
    }

    // 3. 调用 LLM 生成回答
    response, err := llmClient.Generate(ctx, req.Question, docs)
    if err != nil {
        logger.Error("LLM 生成失败", zap.Error(err))
        return nil, fmt.Errorf("LLM 生成失败: %w", err)
    }

    return response, nil
}
```

#### 4. 服务层使用 (internal/rag/service.go)

```go
// RAGService RAG 核心服务
type RAGService struct {
    container container.Container
}

// NewRAGService 创建 RAG 服务
func NewRAGService(container container.Container) *RAGService {
    return &RAGService{
        container: container,
    }
}

// Query 执行 RAG 查询
func (s *RAGService) Query(ctx context.Context, question string, profileName string) (string, error) {
    // 获取资源
    logger := s.container.GetLogger()
    profileMgr := s.container.GetProfileManager()
    embClient := s.container.GetEmbeddingClient()
    vectorStore := s.container.GetMilvusClient()
    llmClient := s.container.GetLLMClient()

    // 加载 Profile 配置
    profile, err := profileMgr.GetProfile(profileName)
    if err != nil {
        return "", fmt.Errorf("加载 profile 失败: %w", err)
    }

    logger.Info("执行 RAG 查询",
        zap.String("question", question),
        zap.String("profile", profileName),
        zap.String("collection", profile.CollectionName))

    // 执行 RAG 流程...
    // ...

    return "回答内容", nil
}
```

### 最佳实践

#### ✅ 推荐做法

1. **构造函数注入**: 通过 `NewXxx(container container.Container)` 接收 Container
   ```go
   func NewService(container container.Container) *Service {
       return &Service{container: container}
   }
   ```

2. **结构体字段**: 将 Container 保存为结构体字段，便于方法内使用
   ```go
   type Service struct {
       container container.Container
   }
   ```

3. **按需获取**: 在方法内部按需调用 `container.GetXxx()` 获取资源
   ```go
   func (s *Service) DoSomething() {
       logger := s.container.GetLogger()
       client := s.container.GetMilvusClient()
       // 使用资源...
   }
   ```

4. **接口隔离**: 如果只需要 Container 的部分能力，可以定义子接口
   ```go
   // 只需要日志和配置
   type BasicProvider interface {
       GetLogger() *logger.Logger
       GetConfig() *config.Config
   }

   func NewSimpleService(provider BasicProvider) *SimpleService {
       return &SimpleService{provider: provider}
   }
   ```

#### ❌ 避免做法

1. **全局变量**: 避免使用 `var GlobalContainer container.Container`（除非特殊场景如中间件）
   ```go
   // ❌ 不推荐
   var GlobalContainer container.Container

   func SomeFunction() {
       logger := GlobalContainer.GetLogger()
   }
   ```

2. **隐式依赖**: 不要在函数内部隐式访问全局 Container
   ```go
   // ❌ 不推荐
   func ProcessData(data string) {
       logger := container.GlobalInstance.GetLogger()
       logger.Info("processing")
   }

   // ✅ 推荐：显式传递
   func ProcessData(logger *logger.Logger, data string) {
       logger.Info("processing")
   }
   ```

3. **过度抽象**: Container 不应该包含业务逻辑，只负责资源管理
   ```go
   // ❌ 不推荐：Container 包含业务逻辑
   func (c *container) ProcessUserData(userID string) error {
       // 业务逻辑不应该在 Container 中
   }
   ```

4. **循环依赖**: 避免 Container 依赖业务层组件
   ```go
   // ❌ 不推荐：业务服务依赖 Container，Container 又依赖业务服务
   type Container interface {
       GetUserService() *UserService  // 业务服务不应该在 Container 中
   }
   ```

### 测试支持

使用 Container 模式便于编写单元测试：

```go
// 创建 Mock Container
type MockContainer struct {
    mockLogger    *MockLogger
    mockConfig    *config.Config
    mockLLMClient *MockLLMClient
}

func (m *MockContainer) GetLogger() *logger.Logger    { return m.mockLogger }
func (m *MockContainer) GetConfig() *config.Config    { return m.mockConfig }
func (m *MockContainer) GetLLMClient() llm.Client     { return m.mockLLMClient }
// ... 实现其他方法

// 测试中使用 Mock Container
func TestChatHandler(t *testing.T) {
    // 创建 Mock 对象
    mockContainer := &MockContainer{
        mockLogger:    NewMockLogger(),
        mockConfig:    &config.Config{},
        mockLLMClient: NewMockLLMClient(),
    }

    // 创建待测试的 Handler
    handler := NewChatHandler(mockContainer)

    // 执行测试
    req := &types.ChatRequest{Question: "测试问题"}
    resp, err := handler.HandleChat(context.Background(), req)

    // 断言
    assert.NoError(t, err)
    assert.NotNil(t, resp)
}
```

### 扩展 Container

当需要添加新的资源时：

1. **在 Container 接口中添加方法**
   ```go
   type Container interface {
       // ... 现有方法
       GetNewResource() NewResource  // 新增
   }
   ```

2. **在 container 结构体中添加字段**
   ```go
   type container struct {
       // ... 现有字段
       newResource NewResource  // 新增
   }
   ```

3. **更新 NewContainer 构造函数**
   ```go
   func NewContainer(..., newResource NewResource) Container {
       return &container{
           // ... 现有字段
           newResource: newResource,
       }
   }
   ```

4. **实现 Getter 方法**
   ```go
   func (c *container) GetNewResource() NewResource {
       return c.newResource
   }
   ```

### 特殊场景：中间件使用 Container

在 HTTP 中间件中，可以通过上下文传递 Container：

```go
// 中间件：将 Container 注入上下文
func ContainerMiddleware(container container.Container) echo.MiddlewareFunc {
    return func(next echo.HandlerFunc) echo.HandlerFunc {
        return func(c echo.Context) error {
            c.Set("container", container)
            return next(c)
        }
    }
}

// Handler 中获取 Container
func SomeHandler(c echo.Context) error {
    container := c.Get("container").(container.Container)
    logger := container.GetLogger()
    // 使用资源...
}
```

## 常用开发命令

### 构建
```bash
go build ./...
```

### 测试
```bash
# 运行所有测试
go test ./...

# 详细输出
go test -v ./...

# 测试覆盖率
go test -cover ./...
go test -coverprofile=coverage.out ./...
go tool cover -html=coverage.out
```

### 代码检查
```bash
# 格式化代码
go fmt ./...

# 静态检查
go vet ./...

# 使用 golangci-lint（推荐）
golangci-lint run
```

### 依赖管理
```bash
# 添加依赖
go get <package>

# 整理依赖
go mod tidy

# 验证依赖
go mod verify
```

## 环境变量说明

关键环境变量（在 `.env` 中配置）：

```bash
# Milvus 配置
MILVUS_HOST=localhost:19530
MILVUS_USER=root
MILVUS_PASSWORD=Milvus

# Redis 配置
REDIS_ADDR=localhost:6379
REDIS_PASSWORD=
REDIS_DB=0

# Ollama 配置
OLLAMA_HOST=http://localhost:11434

# Deepseek 配置（可选）
DEEPSEEK_API_KEY=your_deepseek_api_key
# DEEPSEEK_BASE_URL=https://api.deepseek.com/  # 可选，自定义 API 端点
```

**注意**: LLM 后端（ollama/deepseek）不在 .env 中配置，而是在各个 Profile 的 `llm.backend` 字段中指定。

## 项目状态

当前处于**初期开发阶段**，核心架构已明确：

- ✅ 架构设计完成
- 🚧 代码实现中
- ⏳ 测试和文档待完善

## 扩展指南

### 添加新 Profile

1. 在 `profiles/` 目录创建 `xxx.yaml`
2. 定义 collection_name、system_prompt、ui 配置
3. 运行 `./cmd/importer --profile=xxx` 导入资料
4. 启动 `./cmd/server --profile=xxx` 测试

### 切换 LLM 后端

在 Profile 配置文件（`profiles/*.yaml`）中设置 `llm.backend`:

**使用 Ollama（本地）**:
```yaml
llm:
  backend: "ollama"
  model: "qwen2.5:7b"
  temperature: 0.3
  max_tokens: 1500
```

**使用 Deepseek（云端 API）**:
```yaml
llm:
  backend: "deepseek"
  model: "deepseek-chat"
  temperature: 0.3
  max_tokens: 1500
```

这样，不同的场景可以使用不同的 LLM 后端：
- 博物馆场景（`museum.yaml`）可以用 Deepseek
- 默认场景（`default.yaml`）可以用 Ollama

