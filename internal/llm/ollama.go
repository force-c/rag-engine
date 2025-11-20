// Package llm 提供 LLM 调用功能（Ollama 实现）
package llm

import (
	"context"
	"io"

	"github.com/cloudwego/eino-ext/components/model/ollama"
	"github.com/cloudwego/eino/schema"
)

type ollamaClient struct {
	chatModel *ollama.ChatModel
}

// NewOllamaClient 创建 Ollama 客户端
// host: Ollama 服务地址
// model: 模型名称
// temperature: 温度参数
// maxTokens: 最大 token 数
func NewOllamaClient(host, model string, temperature float32, maxTokens int) Client {
	cm, _ := ollama.NewChatModel(context.Background(), &ollama.ChatModelConfig{
		BaseURL: host,
		Model:   model,
	})
	return &ollamaClient{chatModel: cm}
}

// Generate 非流式生成
func (c *ollamaClient) Generate(ctx context.Context, messages []*schema.Message) (string, error) {
	resp, err := c.chatModel.Generate(ctx, messages)
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

// GenerateStream 流式生成
func (c *ollamaClient) GenerateStream(ctx context.Context, messages []*schema.Message, writer io.Writer) error {
	stream, err := c.chatModel.Stream(ctx, messages)
	if err != nil {
		return err
	}
	defer stream.Close()

	for {
		chunk, err := stream.Recv()
		if err != nil {
			break
		}
		if chunk.Content != "" {
			if _, werr := writer.Write([]byte(chunk.Content)); werr != nil {
				return werr
			}
		}
	}
	return nil
}
