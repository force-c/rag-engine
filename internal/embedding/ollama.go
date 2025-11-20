// Package embedding 提供向量化服务
package embedding

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"time"
)

// Client Embedding 客户端接口
type Client interface {
	Embed(ctx context.Context, text string) ([]float32, error)
	EmbedBatch(ctx context.Context, texts []string) ([][]float32, error)
}

// ollamaClient Ollama Embedding 客户端实现
type ollamaClient struct {
	host       string
	model      string
	timeout    time.Duration
	maxRetries int           // 最大重试次数
	retryDelay time.Duration // 重试延迟
}

// ollamaEmbedRequest Ollama embedding 请求
type ollamaEmbedRequest struct {
	Model string `json:"model"`
	Input string `json:"input"`
}

// ollamaEmbedResponse Ollama embedding 响应
type ollamaEmbedResponse struct {
	Embedding []float32 `json:"embedding"`
}

// NewOllamaClient 创建 Ollama Embedding 客户端
// host: Ollama 服务地址
// model: Embedding 模型名称
// timeout: 请求超时时间（秒）
func NewOllamaClient(host, model string, timeout int) Client {
	return &ollamaClient{
		host:       host,
		model:      model,
		timeout:    time.Duration(timeout) * time.Second,
		maxRetries: 3,                   // 默认重试 3 次
		retryDelay: 1 * time.Second,     // 重试延迟 1 秒
	}
}

// Embed 向量化单个文本（带重试）
func (c *ollamaClient) Embed(ctx context.Context, text string) ([]float32, error) {
	var lastErr error

	for attempt := 0; attempt <= c.maxRetries; attempt++ {
		// 第一次不延迟，重试时延迟
		if attempt > 0 {
			time.Sleep(c.retryDelay * time.Duration(attempt))
		}

		embedding, err := c.doEmbed(ctx, text)
		if err == nil {
			return embedding, nil
		}

		lastErr = err

		// 如果是上下文取消，不重试
		if ctx.Err() != nil {
			return nil, fmt.Errorf("上下文取消: %w", ctx.Err())
		}

		// 记录重试
		if attempt < c.maxRetries {
			fmt.Printf("向量化失败，第 %d 次重试: %v\n", attempt+1, err)
		}
	}

	return nil, fmt.Errorf("向量化失败，已重试 %d 次: %w", c.maxRetries, lastErr)
}

// doEmbed 执行实际的向量化请求
func (c *ollamaClient) doEmbed(ctx context.Context, text string) ([]float32, error) {
	// 构造请求
	reqBody := ollamaEmbedRequest{
		Model: c.model,
		Input: text,
	}

	data, err := json.Marshal(reqBody)
	if err != nil {
		return nil, fmt.Errorf("序列化请求失败: %w", err)
	}

	// 创建 HTTP 请求
	url := fmt.Sprintf("%s/v1/embeddings", c.host)
	req, err := http.NewRequestWithContext(ctx, "POST", url, bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("创建请求失败: %w", err)
	}

	req.Header.Set("Content-Type", "application/json")

	// 发送请求
	client := &http.Client{Timeout: c.timeout}
	resp, err := client.Do(req)
	if err != nil {
		return nil, fmt.Errorf("发送请求失败: %w", err)
	}
	defer resp.Body.Close()

	// 检查响应状态
	if resp.StatusCode != http.StatusOK {
		body, _ := io.ReadAll(resp.Body)
		return nil, fmt.Errorf("请求失败，状态码: %d, 响应: %s", resp.StatusCode, string(body))
	}

	// 解析响应
	var result ollamaEmbedResponse
	if err := json.NewDecoder(resp.Body).Decode(&result); err != nil {
		return nil, fmt.Errorf("解析响应失败: %w", err)
	}

	return result.Embedding, nil
}

// EmbedBatch 批量向量化文本（带重试）
func (c *ollamaClient) EmbedBatch(ctx context.Context, texts []string) ([][]float32, error) {
	embeddings := make([][]float32, len(texts))

	for i, text := range texts {
		embedding, err := c.Embed(ctx, text)
		if err != nil {
			return nil, fmt.Errorf("向量化第 %d 个文本失败: %w", i, err)
		}
		embeddings[i] = embedding
	}

	return embeddings, nil
}
