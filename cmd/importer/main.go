package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"time"

	"github.com/force-c/rag-engine/internal/config"
	"github.com/force-c/rag-engine/internal/container"
	"github.com/force-c/rag-engine/internal/document"
	"github.com/force-c/rag-engine/internal/embedding"
	"github.com/force-c/rag-engine/internal/logger"
	"github.com/force-c/rag-engine/internal/profile"
	"github.com/force-c/rag-engine/internal/types"
	"github.com/force-c/rag-engine/internal/vectorstore"

	"go.uber.org/zap"
)

var (
	profileName = flag.String("profile", "novel", "Profile 名称")
	dataDir     = flag.String("data-dir", "./data-example/novel", "数据目录")
	batchSize   = flag.Int("batch-size", 10, "批量处理大小")
)

func main() {
	flag.Parse()

	// 初始化容器（importer 不需要 LLM 客户端）
	c, prof, err := initContainer()
	if err != nil {
		log.Fatalf("❌ 初始化失败: %v", err)
	}
	defer c.GetVectorStore().Close()

	logger := c.GetLogger()

	logger.Info("🚀 RAG Engine - 资料导入工具")

	// 确保向量集合存在
	if err := ensureCollection(c, prof); err != nil {
		logger.Fatal("确保集合存在失败", zap.Error(err))
	}

	// 加载并处理文档
	documents, err := loadDocuments(c, prof)
	if err != nil {
		logger.Fatal("加载文档失败", zap.Error(err))
	}

	if len(documents) == 0 {
		logger.Warn("未找到任何文档，请检查数据目录", zap.String("dir", *dataDir))
		return
	}

	// 分块文档
	chunks := chunkDocuments(c, prof, documents)

	// 向量化并导入
	importChunks(c, chunks, prof.CollectionName)
}

// initContainer 初始化容器（仅初始化 importer 需要的组件）
func initContainer() (container.Container, *profile.Profile, error) {
	// 加载配置
	cfg, err := config.Load()
	if err != nil {
		return nil, nil, fmt.Errorf("加载配置失败: %w", err)
	}

	// 初始化日志
	logCfg := cfg.GetLog()
	logger := logger.New(logCfg.Level, logCfg.Format)
	logger.Info("配置加载成功")

	// 加载 Profile
	profileMgr, err := profile.NewManager()
	if err != nil {
		return nil, nil, fmt.Errorf("创建 Profile 管理器失败: %w", err)
	}

	prof, err := profileMgr.GetProfile(*profileName)
	if err != nil {
		return nil, nil, fmt.Errorf("加载 Profile 失败: %w", err)
	}

	logger.Info("Profile 加载成功",
		zap.String("profile", prof.Name),
		zap.String("collection", prof.CollectionName))

	// 创建 Ollama Embedding 客户端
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

	// 创建 Milvus 客户端
	milvusCfg := cfg.GetMilvus()
	vectorClient, err := vectorstore.NewMilvusClient(
		milvusCfg.Host,
		milvusCfg.User,
		milvusCfg.Password,
		logger,
	)
	if err != nil {
		return nil, nil, fmt.Errorf("创建 Milvus 客户端失败: %w", err)
	}

	logger.Info("Milvus 客户端创建成功", zap.String("host", milvusCfg.Host))

	// 创建容器（importer 不需要 LLM 客户端和 Redis 客户端）
	c := container.NewContainer(
		cfg,
		logger,
		nil, // importer 不需要 Redis 客户端
		embClient,
		vectorClient,
		profileMgr,
	)

	return c, prof, nil
}

// ensureCollection 确保向量集合存在
func ensureCollection(c container.Container, prof *profile.Profile) error {
	ctx := context.Background()
	logger := c.GetLogger()
	vectorClient := c.GetVectorStore()
	embCfg := c.GetConfig().GetEmbedding()

	has, err := vectorClient.HasCollection(ctx, prof.CollectionName)
	if err != nil {
		return fmt.Errorf("检查集合失败: %w", err)
	}

	if !has {
		logger.Info("集合不存在，开始创建...", zap.String("collection", prof.CollectionName))
		if err := vectorClient.CreateCollection(ctx, prof.CollectionName, embCfg.Dimension); err != nil {
			return fmt.Errorf("创建集合失败: %w", err)
		}
		logger.Info("集合创建成功", zap.String("collection", prof.CollectionName))
	} else {
		logger.Info("集合已存在", zap.String("collection", prof.CollectionName))
	}

	return nil
}

// loadDocuments 加载文档
func loadDocuments(c container.Container, prof *profile.Profile) ([]types.Document, error) {
	logger := c.GetLogger()

	logger.Info("📂 开始加载文档", zap.String("dir", *dataDir))

	docProcessor := document.NewProcessor(prof.Document.SupportedFormats)
	documents, err := docProcessor.LoadDocuments(*dataDir)
	if err != nil {
		return nil, err
	}

	logger.Info("✅ 文档加载完成", zap.Int("count", len(documents)))

	return documents, nil
}

// chunkDocuments 分块文档
func chunkDocuments(c container.Container, prof *profile.Profile, documents []types.Document) []types.Document {
	logger := c.GetLogger()

	logger.Info("✂️  开始文档分块",
		zap.Int("chunk_size", prof.Document.ChunkSize),
		zap.Int("chunk_overlap", prof.Document.ChunkOverlap))

	chunks := document.ChunkDocuments(
		documents,
		prof.Document.ChunkSize,
		prof.Document.ChunkOverlap,
	)

	logger.Info("✅ 文档分块完成", zap.Int("chunks", len(chunks)))

	return chunks
}

// importChunks 向量化并导入文档块
func importChunks(c container.Container, chunks []types.Document, collectionName string) {
	ctx := context.Background()
	logger := c.GetLogger()
	embClient := c.GetEmbeddingClient()
	vectorClient := c.GetVectorStore()

	logger.Info("🧮 开始向量化并导入到 Milvus")

	totalChunks := len(chunks)
	importedCount := 0
	startTime := time.Now()

	for i := 0; i < totalChunks; i += *batchSize {
		end := i + *batchSize
		if end > totalChunks {
			end = totalChunks
		}

		batch := chunks[i:end]
		batchNum := i / *batchSize + 1
		totalBatches := (totalChunks + *batchSize - 1) / *batchSize

		logger.Info("📦 处理批次",
			zap.Int("batch", batchNum),
			zap.Int("total_batches", totalBatches),
			zap.Int("range_start", i+1),
			zap.Int("range_end", end),
			zap.Int("total", totalChunks))

		// 处理单个批次
		if processBatch(ctx, logger, embClient, vectorClient, batch, collectionName, batchNum) {
			importedCount += len(batch)
		}

		progress := float64(importedCount) / float64(totalChunks) * 100
		logger.Info("导入进度",
			zap.Int("imported", importedCount),
			zap.Int("total", totalChunks),
			zap.Float64("progress", progress))
	}

	// 打印统计信息
	printStats(logger, totalChunks, importedCount, time.Since(startTime))
}

// processBatch 处理单个批次（向量化 + 插入）
func processBatch(
	ctx context.Context,
	logger logger.Logger,
	embClient embedding.Client,
	vectorClient vectorstore.Client,
	batch []types.Document,
	collectionName string,
	batchNum int,
) bool {
	// 批量向量化
	texts := make([]string, len(batch))
	for j, chunk := range batch {
		texts[j] = chunk.Content
	}

	embeddings, err := embClient.EmbedBatch(ctx, texts)
	if err != nil {
		logger.Error("向量化失败",
			zap.Int("batch", batchNum),
			zap.Error(err))
		return false
	}

	// 将向量添加到文档
	for j := range batch {
		batch[j].Embedding = embeddings[j]
	}

	// 插入到 Milvus
	if err := vectorClient.Insert(ctx, collectionName, batch); err != nil {
		logger.Error("插入失败",
			zap.Int("batch", batchNum),
			zap.Error(err))
		return false
	}

	logger.Info("批次处理完成",
		zap.Int("batch", batchNum),
		zap.Int("count", len(batch)))

	return true
}

// printStats 打印导入统计信息
func printStats(logger logger.Logger, total, imported int, elapsed time.Duration) {
	failed := total - imported

	logger.Info("🎉 导入完成",
		zap.Int("total", total),
		zap.Int("imported", imported),
		zap.Int("failed", failed),
		zap.Duration("elapsed", elapsed))
}
