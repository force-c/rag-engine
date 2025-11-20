package main

import (
	"context"
	"fmt"

	"github.com/force-c/rag-engine/internal/config"
	"github.com/force-c/rag-engine/internal/document"
	"github.com/force-c/rag-engine/internal/embedding"
	"github.com/force-c/rag-engine/internal/profile"
)

func main() {
	// 加载配置
	cfg, err := config.Load()
	if err != nil {
		fmt.Printf("加载配置失败: %v\n", err)
		return
	}

	// 加载 Profile
	profileMgr, err := profile.NewManager()
	if err != nil {
		fmt.Printf("创建 Profile 管理器失败: %v\n", err)
		return
	}

	prof, err := profileMgr.GetProfile("museum")
	if err != nil {
		fmt.Printf("加载 Profile 失败: %v\n", err)
		return
	}

	// 加载文档
	docProcessor := document.NewProcessor(prof.Document.SupportedFormats)
	documents, err := docProcessor.LoadDocuments("./data-example/museum")
	if err != nil {
		fmt.Printf("加载文档失败: %v\n", err)
		return
	}

	// 分块
	chunks := document.ChunkDocuments(
		documents,
		prof.Document.ChunkSize,
		prof.Document.ChunkOverlap,
	)

	fmt.Printf("总共有 %d 个文本块\n\n", len(chunks))

	// 创建 embedding 客户端
	ollamaCfg := cfg.GetOllama()
	embCfg := cfg.GetEmbedding()
	client := embedding.NewOllamaClient(
		ollamaCfg.Host,
		embCfg.Model,
		embCfg.Timeout,
	)

	ctx := context.Background()

	// 测试每个文本块
	for i, chunk := range chunks {
		fmt.Printf("=== 测试第 %d 个文本块 ===\n", i+1)
		fmt.Printf("ID: %s\n", chunk.ID)
		fmt.Printf("长度: %d 字节\n", len(chunk.Content))
		if source, ok := chunk.Metadata["source"].(string); ok {
			fmt.Printf("来源: %s\n", source)
		}
		fmt.Printf("前100个字符: %s...\n", chunk.Content[:min(100, len(chunk.Content))])

		vec, err := client.Embed(ctx, chunk.Content)
		if err != nil {
			fmt.Printf("❌ 向量化失败: %v\n\n", err)
		} else {
			fmt.Printf("✅ 向量化成功，维度: %d\n\n", len(vec))
		}
	}
}

func min(a, b int) int {
	if a < b {
		return a
	}
	return b
}
