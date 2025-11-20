# RAG Engine - 博物馆智能导览

通用的、面向多知识库场景的 RAG（检索增强生成）引擎。

## 功能特性

- ✅ **通用架构**: 代码层面不包含任何垂直业务词汇，通过 Profile 配置支持多场景
- ✅ **多场景支持**: 博物馆导览、法律咨询、游戏攻略等任意场景
- ✅ **LLM 集成**: 基于 Eino 框架，支持 Ollama/Deepseek 等多种 LLM 后端
- ✅ **流式响应**: 支持 SSE 流式输出，实时展示生成结果
- ✅ **Web 界面**: 内置美观的聊天界面

## 快速开始

### 1. 环境准备

**必需**:
- Go 1.24+
- LLM API Key（Deepseek）或本地 Ollama

**完整 RAG 功能需要**:
- Ollama（用于 Embedding - bge-m3，和/或作为 LLM 后端）
- Milvus（向量数据库）
- Redis（会话管理，可选）

#### 安装 Ollama 和 bge-m3

```bash
# 安装 Ollama
curl -fsSL https://ollama.ai/install.sh | sh

# 下载 bge-m3 模型
ollama pull bge-m3

# 验证
ollama list
```

#### 安装 Milvus

使用 Docker 快速启动：

```bash
# 下载 docker-compose.yml
wget https://github.com/milvus-io/milvus/releases/download/v2.4.1/milvus-standalone-docker-compose.yml -O docker-compose.yml

# 启动 Milvus
docker-compose up -d

# 验证
docker-compose ps
```

默认连接信息：
- 地址：localhost:19530
- 用户名：root
- 密码：Milvus

### 2. 配置

复制环境变量模板：

```bash
cp .env.example .env
```

编辑 `.env` 文件，配置 API 密钥：

```bash
# Deepseek 配置（如果使用 Deepseek 后端）
DEEPSEEK_API_KEY=your_actual_deepseek_api_key_here

# Ollama 配置（如果使用 Ollama 后端）
OLLAMA_HOST=http://localhost:11434
```

**获取 Deepseek API Key**:
1. 访问 [Deepseek 开放平台](https://platform.deepseek.com/)
2. 注册账号并创建 API Key
3. 复制生成的 API Key
4. 粘贴到 `.env` 文件的 `DEEPSEEK_API_KEY` 字段

**LLM 后端选择**：

LLM 后端不在 `.env` 中配置，而是在 **profile 配置文件** (`profiles/*.yaml`) 中的 `llm.backend` 字段设置：

- 使用 Ollama：设置 `backend: "ollama"`（需安装 Ollama 和模型）
- 使用 Deepseek：设置 `backend: "deepseek"`（需配置 API Key）

其他配置（Milvus、Redis）目前可选，完整 RAG 功能需要时再配置。

### 3. 安装依赖

```bash
go mod tidy
```

### 4. 导入资料到向量数据库

**准备资料**：
将博物馆展品资料（TXT 格式）放入 `data-example/museum/` 目录。项目已包含示例文件：
- 青铜鼎.txt
- 唐三彩.txt
- 兵马俑.txt

**运行导入工具**：

```bash
go run ./cmd/importer --profile=museum --data-dir=./data-example/museum
```

导入过程会：
1. 加载所有文档
2. 自动分块（800字符，100字符重叠）
3. 使用 bge-m3 生成向量
4. 存储到 Milvus 的 `museum_kb` collection

**参数说明**：
- `--profile`: Profile 名称（默认：museum）
- `--data-dir`: 数据目录路径（默认：./data-example）
- `--batch-size`: 批量处理大小（默认：10）

### 5. 运行服务

启动博物馆场景：

```bash
go run ./cmd/server --profile=museum
```

启动默认场景：

```bash
go run ./cmd/server --profile=default
```

### 5. 访问

打开浏览器访问：

```
http://localhost:8080
```

现在你可以：
- 询问博物馆展品相关问题
- 系统会自动检索相关资料
- 基于检索结果用 LLM 生成回答
- 实时流式显示回答内容

**示例问题**：
- "司母戊鼎是什么年代的？"
- "唐三彩有哪些颜色？"
- "兵马俑是在哪里发现的？"
- "青铜器的制作工艺是怎样的？"

## 完整工作流程

```
1. 准备资料 (TXT 文件)
   ↓
2. 运行 importer 导入
   - 文档加载
   - 文本分块
   - bge-m3 向量化
   - 存储到 Milvus
   ↓
3. 启动 server 服务
   ↓
4. 用户提问
   - bge-m3 向量化问题
   - Milvus 检索 Top-K
   - 拼接 Prompt + 参考资料
   - LLM 生成回答
   - SSE 流式返回
```

## 项目结构

```
/rag-engine
├── cmd/
│   ├── importer/              # 资料导入工具
│   └── server/                # 主服务
├── internal/                  # 私有代码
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
│   ├── museum.yaml           # 博物馆场景
│   ├── legal.yaml            # 法律咨询场景（待实现）
│   └── default.yaml          # 默认配置
├── static/
│   └── index.html            # 聊天界面
├── docs/
│   └── requirements/          # 需求文档
├── conf.yaml                  # 系统配置
├── .env                       # 环境变量
└── README.md
```

## 配置说明

### Profile 配置

每个场景对应一个 Profile 配置文件（`profiles/*.yaml`），包含：

- **name**: Profile 名称
- **display_name**: 显示名称
- **collection_name**: Milvus collection 名称
- **document**: 文档处理配置
- **llm**: LLM 配置（模型、温度、系统提示等）
- **rag**: RAG 配置（top_k、相似度阈值）
- **ui**: UI 配置（标题、欢迎语、占位符）
- **features**: 特性开关

示例（`profiles/museum.yaml`）：

```yaml
name: museum
display_name: "博物馆智能导览"
collection_name: "museum_kb"

llm:
  backend: "ollama"         # LLM 后端：ollama 或 deepseek
  model: "qwen2.5:7b"
  temperature: 0.3
  max_tokens: 1500
  system_prompt: |
    你是一个专业的博物馆导览助手...

ui:
  title: "博物馆智能导览"
  welcome_message: "您好！我是博物馆智能导览助手..."
  placeholder: "请输入展品名称或您的问题..."
```

## 添加新场景

1. 在 `profiles/` 目录创建新的配置文件，如 `legal.yaml`
2. 定义场景配置（参考 `museum.yaml`）
3. 启动服务时指定 profile：

```bash
go run ./cmd/server --profile=legal
```

## 当前实现状态

### ✅ 已实现

- 配置管理（config）
- 日志模块（logger）
- 类型定义（types）
- Profile 管理（profile）
- LLM 客户端（Eino）
- HTTP API 服务
- SSE 流式响应
- 静态网页界面

### 🚧 待实现（完整 RAG 功能）

- Embedding 客户端（Ollama bge-m3）
- Milvus 向量存储
- Session 管理（Redis）
- 依赖注入容器（Container）
- RAG 核心逻辑（检索 + 生成）
- 资料导入工具（cmd/importer）

## 当前功能说明

当前版本实现了基于 Eino 框架的**对话功能**，可以：

- ✅ 通过 Web 界面与 LLM 对话
- ✅ 支持多种 LLM 后端（Ollama/Deepseek）
- ✅ 流式显示回答
- ✅ 根据 Profile 配置不同的系统提示
- ✅ 支持多场景切换

**注意**: 完整的 RAG 功能需要：

1. 部署 Ollama（Embedding）和 Milvus
2. 实现向量存储模块
3. 实现文档导入工具
4. 实现 RAG 检索逻辑

## 开发指南

详见 [CLAUDE.md](./CLAUDE.md) 和 [需求文档](./docs/requirements/)。

## License

MIT
