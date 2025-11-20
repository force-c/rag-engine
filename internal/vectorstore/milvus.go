// Package vectorstore 提供向量存储功能
package vectorstore

import (
	"context"
	"fmt"
	"strings"
	"time"

	"github.com/force-c/rag-engine/internal/logger"
	"github.com/force-c/rag-engine/internal/types"

	"github.com/milvus-io/milvus-sdk-go/v2/client"
	"github.com/milvus-io/milvus-sdk-go/v2/entity"
	"go.uber.org/zap"
)

// Client 向量存储客户端接口
type Client interface {
	CreateCollection(ctx context.Context, collectionName string, dimension int) error
	Insert(ctx context.Context, collectionName string, documents []types.Document) error
	Search(ctx context.Context, collectionName string, embedding []float32, topK int) ([]types.Source, error)
	HasCollection(ctx context.Context, collectionName string) (bool, error)
	Close() error
}

// milvusClient Milvus 客户端实现
type milvusClient struct {
	client client.Client
}

// NewMilvusClient 创建 Milvus 客户端（带重试机制）
// host: Milvus 服务地址
// user: 用户名
// password: 密码
// log: 日志记录器
func NewMilvusClient(host, user, password string, log logger.Logger) (Client, error) {
	const (
		maxRetries = 5
		retryDelay = 2 * time.Second
	)

	var c client.Client
	var err error

	for i := 0; i < maxRetries; i++ {
		c, err = client.NewClient(context.Background(), client.Config{
			Address:  host,
			Username: user,
			Password: password,
		})

		if err == nil {
			// 连接成功，测试一下是否真的可用
			ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
			_, checkErr := c.ListCollections(ctx)
			cancel()

			if checkErr == nil {
				return &milvusClient{client: c}, nil
			}
			err = checkErr
		}

		// 如果不是最后一次重试，等待后重试
		if i < maxRetries-1 {
			errMsg := err.Error()
			if strings.Contains(errMsg, "service unavailable") || strings.Contains(errMsg, "Milvus Proxy is not ready") {
				log.Info("Milvus 正在启动中，等待后重试",
					zap.Duration("delay", retryDelay),
					zap.Int("retry", i+1),
					zap.Int("max_retries", maxRetries))
				time.Sleep(retryDelay)
				continue
			}
			// 其他错误直接返回
			break
		}
	}

	return nil, fmt.Errorf("连接 Milvus 失败（已重试 %d 次）: %w\n提示：请确保 Milvus 已完全启动（可通过 curl http://localhost:9091/healthz 检查健康状态）", maxRetries, err)
}

// CreateCollection 创建集合
func (c *milvusClient) CreateCollection(ctx context.Context, collectionName string, dimension int) error {
	// 检查集合是否存在
	has, err := c.client.HasCollection(ctx, collectionName)
	if err != nil {
		return fmt.Errorf("检查集合失败: %w", err)
	}

	if has {
		return nil // 集合已存在，直接返回
	}

	// 定义 schema
	schema := &entity.Schema{
		CollectionName: collectionName,
		Description:    "RAG document collection",
		AutoID:         false,
		Fields: []*entity.Field{
			{
				Name:       "id",
				DataType:   entity.FieldTypeVarChar,
				PrimaryKey: true,
				TypeParams: map[string]string{
					"max_length": "256",
				},
			},
			{
				Name:     "content",
				DataType: entity.FieldTypeVarChar,
				TypeParams: map[string]string{
					"max_length": "65535",
				},
			},
			{
				Name:     "embedding",
				DataType: entity.FieldTypeFloatVector,
				TypeParams: map[string]string{
					"dim": fmt.Sprintf("%d", dimension),
				},
			},
		},
	}

	// 创建集合
	if err := c.client.CreateCollection(ctx, schema, entity.DefaultShardNumber); err != nil {
		return fmt.Errorf("创建集合失败: %w", err)
	}

	// 创建索引
	idx, err := entity.NewIndexHNSW(entity.L2, 8, 200)
	if err != nil {
		return fmt.Errorf("创建索引参数失败: %w", err)
	}

	if err := c.client.CreateIndex(ctx, collectionName, "embedding", idx, false); err != nil {
		return fmt.Errorf("创建索引失败: %w", err)
	}

	// 加载集合
	if err := c.client.LoadCollection(ctx, collectionName, false); err != nil {
		return fmt.Errorf("加载集合失败: %w", err)
	}

	return nil
}

// Insert 插入文档
func (c *milvusClient) Insert(ctx context.Context, collectionName string, documents []types.Document) error {
	if len(documents) == 0 {
		return nil
	}

	// 准备数据
	ids := make([]string, len(documents))
	contents := make([]string, len(documents))
	embeddings := make([][]float32, len(documents))

	for i, doc := range documents {
		ids[i] = doc.ID
		contents[i] = doc.Content
		embeddings[i] = doc.Embedding
	}

	// 构造列
	idColumn := entity.NewColumnVarChar("id", ids)
	contentColumn := entity.NewColumnVarChar("content", contents)
	embeddingColumn := entity.NewColumnFloatVector("embedding", len(embeddings[0]), embeddings)

	// 插入数据
	if _, err := c.client.Insert(ctx, collectionName, "", idColumn, contentColumn, embeddingColumn); err != nil {
		return fmt.Errorf("插入数据失败: %w", err)
	}

	// Flush 确保数据持久化
	if err := c.client.Flush(ctx, collectionName, false); err != nil {
		return fmt.Errorf("刷新数据失败: %w", err)
	}

	return nil
}

// Search 搜索相似文档
func (c *milvusClient) Search(ctx context.Context, collectionName string, embedding []float32, topK int) ([]types.Source, error) {
	// 构造搜索向量
	vectors := []entity.Vector{entity.FloatVector(embedding)}

	// 搜索参数
	sp, _ := entity.NewIndexHNSWSearchParam(16)

	// 执行搜索
	results, err := c.client.Search(
		ctx,
		collectionName,
		nil,
		"",
		[]string{"content"},
		vectors,
		"embedding",
		entity.L2,
		topK,
		sp,
	)

	if err != nil {
		return nil, fmt.Errorf("搜索失败: %w", err)
	}

	// 解析结果
	var sources []types.Source
	for _, result := range results {
		for i := 0; i < result.ResultCount; i++ {
			content, err := result.Fields.GetColumn("content").Get(i)
			if err != nil {
				continue
			}

			score := result.Scores[i]

			sources = append(sources, types.Source{
				Content: content.(string),
				Score:   score,
			})
		}
	}

	return sources, nil
}

// HasCollection 检查集合是否存在
func (c *milvusClient) HasCollection(ctx context.Context, collectionName string) (bool, error) {
	return c.client.HasCollection(ctx, collectionName)
}

// Close 关闭客户端
func (c *milvusClient) Close() error {
	return c.client.Close()
}
