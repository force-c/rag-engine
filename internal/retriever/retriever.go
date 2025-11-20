// Package retriever 提供文档检索功能
package retriever

import (
	"context"
	"fmt"

	"github.com/force-c/rag-engine/internal/embedding"
	"github.com/force-c/rag-engine/internal/types"
	"github.com/force-c/rag-engine/internal/vectorstore"
)

// Retriever 文档检索器
type Retriever struct {
	embeddingClient embedding.Client
	vectorStore     vectorstore.Client
	collectionName  string
	topK            int
}

// Config 检索器配置
type Config struct {
	EmbeddingClient embedding.Client
	VectorStore     vectorstore.Client
	CollectionName  string
	TopK            int
}

// NewRetriever 创建检索器
func NewRetriever(cfg *Config) *Retriever {
	return &Retriever{
		embeddingClient: cfg.EmbeddingClient,
		vectorStore:     cfg.VectorStore,
		collectionName:  cfg.CollectionName,
		topK:            cfg.TopK,
	}
}

// Retrieve 检索相关文档
// ctx: 上下文
// query: 用户查询
// returns: 检索到的文档列表
func (r *Retriever) Retrieve(ctx context.Context, query string) ([]types.Document, error) {
	// 1. 向量化查询
	queryEmbedding, err := r.embeddingClient.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("向量化查询失败: %w", err)
	}

	// 2. 向量检索
	sources, err := r.vectorStore.Search(ctx, r.collectionName, queryEmbedding, r.topK)
	if err != nil {
		return nil, fmt.Errorf("向量检索失败: %w", err)
	}

	// 3. 转换 Source 为 Document
	docs := make([]types.Document, len(sources))
	for i, src := range sources {
		docs[i] = types.Document{
			Content:  src.Content,
			Metadata: src.Metadata,
		}
	}

	return docs, nil
}

// RetrieveWithScore 检索相关文档（带相似度分数）
func (r *Retriever) RetrieveWithScore(ctx context.Context, query string) ([]types.DocumentWithScore, error) {
	// 1. 向量化查询
	queryEmbedding, err := r.embeddingClient.Embed(ctx, query)
	if err != nil {
		return nil, fmt.Errorf("向量化查询失败: %w", err)
	}

	// 2. 向量检索
	sources, err := r.vectorStore.Search(ctx, r.collectionName, queryEmbedding, r.topK)
	if err != nil {
		return nil, fmt.Errorf("向量检索失败: %w", err)
	}

	// 3. 转换为 DocumentWithScore
	docs := make([]types.DocumentWithScore, len(sources))
	for i, src := range sources {
		docs[i] = types.DocumentWithScore{
			Document: types.Document{
				Content:  src.Content,
				Metadata: src.Metadata,
			},
			Score: src.Score,
		}
	}

	return docs, nil
}
