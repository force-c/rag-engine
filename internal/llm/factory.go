// Package llm 提供 LLM 客户端工厂
package llm

import (
	"fmt"

	"github.com/force-c/rag-engine/internal/config"
	"github.com/force-c/rag-engine/internal/profile"
)

// NewClient 根据配置创建 LLM 客户端
// cfg: 系统配置
// prof: Profile 配置（包含 backend 选择）
func NewClient(cfg *config.Config, prof *profile.Profile) (Client, error) {
    // 从 profile 读取 backend 配置
    backend := prof.LLM.Backend
    if backend == "" {
        backend = "ollama" // 默认使用 ollama
    }

    switch backend {
    case "ollama":
        return newOllamaClient(cfg, prof)
    case "deepseek":
        return newDeepseekClient(cfg, prof)
    default:
        return nil, fmt.Errorf("不支持的 LLM 后端: %s，支持的后端: ollama, deepseek", backend)
    }
}

// newOllamaClient 创建 Ollama 客户端
func newOllamaClient(cfg *config.Config, prof *profile.Profile) (Client, error) {
    ollamaCfg := cfg.GetOllama()
    if ollamaCfg.Host == "" {
        return nil, fmt.Errorf("OLLAMA_HOST 未配置")
    }

    return NewOllamaClient(
        ollamaCfg.Host,
        prof.LLM.Model,
        prof.LLM.Temperature,
        prof.LLM.MaxTokens,
    ), nil
}

// newDeepseekClient 创建 Deepseek 客户端
func newDeepseekClient(cfg *config.Config, prof *profile.Profile) (Client, error) {
    ds := cfg.GetDeepseek()
    if ds.APIKey == "" {
        return nil, fmt.Errorf("DEEPSEEK_API_KEY 未配置")
    }

    return NewDeepseekClient(
        ds.APIKey,
        ds.BaseURL,
        prof.LLM.Model,
        prof.LLM.Temperature,
        prof.LLM.MaxTokens,
    )
}
