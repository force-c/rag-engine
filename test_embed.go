package main

import (
	"context"
	"fmt"
	"os"

	"github.com/force-c/rag-engine/internal/config"
	"github.com/force-c/rag-engine/internal/embedding"
)

func main() {
	// 加载配置
	cfg, err := config.Load()
	if err != nil {
		fmt.Printf("加载配置失败: %v\n", err)
		return
	}

	// 创建 embedding 客户端
	ollamaCfg := cfg.GetOllama()
	embCfg := cfg.GetEmbedding()

	client := embedding.NewOllamaClient(
		ollamaCfg.Host,
		embCfg.Model,
		embCfg.Timeout,
	)

	// 读取测试文件
	data, err := os.ReadFile("./data-example/museum/兵马俑.txt")
	if err != nil {
		fmt.Printf("读取文件失败: %v\n", err)
		return
	}

	text := string(data)
	fmt.Printf("测试文本长度: %d 字节\n", len(text))
	fmt.Printf("Ollama Host: %s\n", ollamaCfg.Host)
	fmt.Printf("Embedding Model: %s\n", embCfg.Model)
	fmt.Println("\n开始向量化...")

	// 测试向量化
	ctx := context.Background()
	vec, err := client.Embed(ctx, text)
	if err != nil {
		fmt.Printf("❌ 向量化失败: %v\n", err)

		// 尝试测试简单文本
		fmt.Println("\n测试简单文本...")
		vec2, err2 := client.Embed(ctx, "hello world")
		if err2 != nil {
			fmt.Printf("❌ 简单文本也失败: %v\n", err2)
		} else {
			fmt.Printf("✅ 简单文本成功，向量维度: %d\n", len(vec2))
		}
		return
	}

	fmt.Printf("✅ 向量化成功，维度: %d\n", len(vec))
	fmt.Printf("前10个值: %v\n", vec[:10])
}
