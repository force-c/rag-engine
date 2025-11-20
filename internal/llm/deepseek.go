package llm

import (
	"context"
	"io"

	"github.com/cloudwego/eino-ext/components/model/deepseek"
	"github.com/cloudwego/eino/schema"
)

type deepseekClient struct {
	chatModel *deepseek.ChatModel
}

// NewDeepseekClient 创建 Deepseek 客户端
// apiKey: API 密钥
// baseURL: API 端点（可选，为空则使用默认值 https://api.deepseek.com/）
// model: 模型名称
// temperature: 温度参数
// maxTokens: 最大 token 数
func NewDeepseekClient(apiKey, baseURL, model string, temperature float32, maxTokens int) (Client, error) {
	config := &deepseek.ChatModelConfig{
		APIKey:      apiKey,
		Model:       model,
		Temperature: temperature,
		MaxTokens:   maxTokens,
	}

	// 如果指定了 BaseURL，则使用自定义端点
	if baseURL != "" {
		config.BaseURL = baseURL
	}

	cm, err := deepseek.NewChatModel(context.Background(), config)
	if err != nil {
		return nil, err
	}
	return &deepseekClient{chatModel: cm}, nil
}

// Generate 非流式生成
func (c *deepseekClient) Generate(ctx context.Context, messages []*schema.Message) (string, error) {
	resp, err := c.chatModel.Generate(ctx, messages)
	if err != nil {
		return "", err
	}
	return resp.Content, nil
}

// GenerateStream 流式生成
func (c *deepseekClient) GenerateStream(ctx context.Context, messages []*schema.Message, writer io.Writer) error {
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