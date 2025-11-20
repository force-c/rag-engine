package main

import (
	"context"
	"flag"
	"log"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/force-c/rag-engine/internal/api"
	"github.com/force-c/rag-engine/internal/config"
	"github.com/force-c/rag-engine/internal/container"
	"github.com/force-c/rag-engine/internal/embedding"
	"github.com/force-c/rag-engine/internal/logger"
	"github.com/force-c/rag-engine/internal/profile"
	"github.com/force-c/rag-engine/internal/vectorstore"

	"github.com/redis/go-redis/v9"
	"go.uber.org/zap"
)

var (
	profilesFlag   = flag.String("profiles", "museum,game,novel", "要加载的 Profile 列表（逗号分隔）")
	defaultProfile = flag.String("default", "museum", "默认激活的 Profile")
)

func main() {
	flag.Parse()

	// 加载配置
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("加载配置失败: %v", err)
	}

	// 初始化日志
	logCfg := cfg.GetLog()
	logger := logger.New(logCfg.Level, logCfg.Format)
	logger.Info("配置加载成功")

	// 解析要加载的 Profile 列表
	profileNames := strings.Split(*profilesFlag, ",")
	for i := range profileNames {
		profileNames[i] = strings.TrimSpace(profileNames[i])
	}

	logger.Info("准备加载 Profiles",
		zap.Strings("profiles", profileNames),
		zap.String("default", *defaultProfile))

	// 加载 Profile 管理器
	profileMgr, err := profile.NewManager()
	if err != nil {
		logger.Fatal("创建 Profile 管理器失败", zap.Error(err))
	}

	// 初始化 Ollama Embedding 客户端
	ollamaCfg := cfg.GetOllama()
	embCfg := cfg.GetEmbedding()

	embClient := embedding.NewOllamaClient(
		ollamaCfg.Host,
		embCfg.Model,
		embCfg.Timeout,
	)

	logger.Info("Embedding 客户端创建成功",
		zap.String("model", embCfg.Model),
		zap.String("host", ollamaCfg.Host))

	// 初始化 Milvus 客户端
	milvusCfg := cfg.GetMilvus()
	vectorClient, err := vectorstore.NewMilvusClient(
		milvusCfg.Host,
		milvusCfg.User,
		milvusCfg.Password,
		logger,
	)
	if err != nil {
		logger.Fatal("创建 Milvus 客户端失败", zap.Error(err))
	}
	defer vectorClient.Close()

	logger.Info("Milvus 客户端创建成功", zap.String("host", milvusCfg.Host))

	// 初始化 Redis 客户端（统一管理，供所有 Profile 共享）
	redisCfg := cfg.GetRedis()
	redisClient := redis.NewClient(&redis.Options{
		Addr:     redisCfg.Addr,
		Password: redisCfg.Password,
		DB:       redisCfg.DB,
	})

	// 测试 Redis 连接
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()

	if err := redisClient.Ping(ctx).Err(); err != nil {
		logger.Fatal("Redis 连接失败", zap.String("addr", redisCfg.Addr), zap.Error(err))
	}

	logger.Info("Redis 客户端创建成功", zap.String("addr", redisCfg.Addr))

	// 创建依赖注入容器（不再包含特定 Profile 的资源）
	containerInstance := container.NewContainer(
		cfg,
		logger,
		redisClient,
		embClient,
		vectorClient,
		profileMgr,
	)

	logger.Info("依赖注入容器创建成功")

	// 创建 API 服务器（传入所有 Profile 和默认 Profile）
	server, err := api.NewServer(containerInstance, profileNames, *defaultProfile)
	if err != nil {
		logger.Fatal("创建 Server 失败", zap.Error(err))
	}

	// 在 goroutine 中启动服务
	go func() {
		if err := server.Start(); err != nil {
			logger.Fatal("服务启动失败", zap.Error(err))
		}
	}()

	// 等待中断信号
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, os.Interrupt, syscall.SIGTERM)
	<-quit

	logger.Info("正在关闭服务...")

	// 优雅关闭服务器
	if err := server.Stop(); err != nil {
		logger.Error("关闭服务失败", zap.Error(err))
	}

	// 关闭 Redis 客户端
	if err := redisClient.Close(); err != nil {
		logger.Error("关闭 Redis 连接失败", zap.Error(err))
	}

	logger.Info("服务已关闭")
}
