package llm

import (
	"context"
	"io"

	"github.com/cloudwego/eino/schema"
)

// Client LLM 客户端接口（基于 Eino）
type Client interface {
	// Generate 非流式生成
	// messages: Eino 标准消息格式
	Generate(ctx context.Context, messages []*schema.Message) (string, error)

	// GenerateStream 流式生成
	// messages: Eino 标准消息格式
	// writer: 输出流
	GenerateStream(ctx context.Context, messages []*schema.Message, writer io.Writer) error
}