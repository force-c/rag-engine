// Package container 提供依赖注入容器
package container

import (
	"github.com/force-c/rag-engine/internal/config"
	"github.com/force-c/rag-engine/internal/embedding"
	"github.com/force-c/rag-engine/internal/logger"
	"github.com/force-c/rag-engine/internal/profile"
	"github.com/force-c/rag-engine/internal/vectorstore"

	"github.com/redis/go-redis/v9"
)

// Container 依赖注入容器接口
type Container interface {
	// 基础资源
	GetConfig() *config.Config
	GetLogger() logger.Logger

	// 数据库连接
	GetRedisClient() *redis.Client

	// AI 服务（通用，不依赖 Profile）
	GetEmbeddingClient() embedding.Client
	GetVectorStore() vectorstore.Client

	// 业务组件
	GetProfileManager() profile.Manager
}

// container 容器实现
type container struct {
	config          *config.Config
	logger          logger.Logger
	redisClient     *redis.Client
	embeddingClient embedding.Client
	vectorStore     vectorstore.Client
	profileManager  profile.Manager
}

// NewContainer 创建容器实例
func NewContainer(
	cfg *config.Config,
	logger logger.Logger,
	redisClient *redis.Client,
	embeddingClient embedding.Client,
	vectorStore vectorstore.Client,
	profileManager profile.Manager,
) Container {
	return &container{
		config:          cfg,
		logger:          logger,
		redisClient:     redisClient,
		embeddingClient: embeddingClient,
		vectorStore:     vectorStore,
		profileManager:  profileManager,
	}
}

// GetConfig 获取配置
func (c *container) GetConfig() *config.Config {
	return c.config
}

// GetLogger 获取日志
func (c *container) GetLogger() logger.Logger {
	return c.logger
}

// GetRedisClient 获取 Redis 客户端
func (c *container) GetRedisClient() *redis.Client {
	return c.redisClient
}

// GetEmbeddingClient 获取 Embedding 客户端
func (c *container) GetEmbeddingClient() embedding.Client {
	return c.embeddingClient
}

// GetVectorStore 获取向量存储
func (c *container) GetVectorStore() vectorstore.Client {
	return c.vectorStore
}

// GetProfileManager 获取 Profile 管理器
func (c *container) GetProfileManager() profile.Manager {
	return c.profileManager
}
