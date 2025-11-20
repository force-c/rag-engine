package main

import (
	"context"
	"fmt"
	"os"
	"time"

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

	// 读取唐三彩文件
	data, err := os.ReadFile("./data-example/museum/唐三彩.txt")
	if err != nil {
		fmt.Printf("读取文件失败: %v\n", err)
		return
	}

	text := string(data)
	fmt.Printf("文本长度: %d 字节\n\n", len(text))

	ctx := context.Background()

	// 多次测试
	for i := 1; i <= 5; i++ {
		fmt.Printf("第 %d 次测试...\n", i)
		start := time.Now()

		vec, err := client.Embed(ctx, text)
		elapsed := time.Since(start)

		if err != nil {
			fmt.Printf("❌ 失败 (耗时: %v): %v\n\n", elapsed, err)
		} else {
			fmt.Printf("✅ 成功 (耗时: %v)，维度: %d\n\n", elapsed, len(vec))
		}

		// 等待一下再重试
		time.Sleep(2 * time.Second)
	}
}
