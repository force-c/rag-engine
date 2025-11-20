// Package config 提供配置管理功能
package config

import (
	"fmt"
	"os"

	"github.com/joho/godotenv"
	"github.com/spf13/viper"
)

// Config 系统配置结构
type Config struct {
	v *viper.Viper
}

// ServerConfig 服务配置
type ServerConfig struct {
	Port            string `mapstructure:"port"`
	ReadTimeout     int    `mapstructure:"read_timeout"`
	WriteTimeout    int    `mapstructure:"write_timeout"`
	ShutdownTimeout int    `mapstructure:"shutdown_timeout"`
}

// LogConfig 日志配置
type LogConfig struct {
	Level    string `mapstructure:"level"`
	Format   string `mapstructure:"format"`
	Output   string `mapstructure:"output"`
	FilePath string `mapstructure:"file_path"`
}

// EmbeddingConfig Embedding 配置
type EmbeddingConfig struct {
	Model     string `mapstructure:"model"`
	Dimension int    `mapstructure:"dimension"`
	BatchSize int    `mapstructure:"batch_size"`
	Timeout   int    `mapstructure:"timeout"`
}

// RAGConfig RAG 配置
type RAGConfig struct {
	DefaultTopK         int     `mapstructure:"default_top_k"`
	SimilarityThreshold float64 `mapstructure:"similarity_threshold"`
	MaxContextLength    int     `mapstructure:"max_context_length"`
	EnableRAG           bool    `mapstructure:"enable_rag"`    // 是否启用检索增强
	EnableMemory        bool    `mapstructure:"enable_memory"` // 是否启用会话记忆
}

// SessionConfig 会话配置
type SessionConfig struct {
	TTL        int  `mapstructure:"ttl"`
	MaxHistory int  `mapstructure:"max_history"`
	Enabled    bool `mapstructure:"enabled"` // 是否启用会话管理
}

// DocumentConfig 文档处理配置
type DocumentConfig struct {
	DefaultChunkSize    int      `mapstructure:"default_chunk_size"`
	DefaultChunkOverlap int      `mapstructure:"default_chunk_overlap"`
	SupportedFormats    []string `mapstructure:"supported_formats"`
}

// MilvusConfig Milvus 配置（从环境变量读取）
type MilvusConfig struct {
	Host     string
	User     string
	Password string
}

// RedisConfig Redis 配置（从环境变量读取）
type RedisConfig struct {
	Addr     string
	Password string
	DB       int
}

// OllamaConfig Ollama 配置（从环境变量读取）
type OllamaConfig struct {
    Host string
}

// DeepseekConfig Deepseek 配置（从环境变量读取）
type DeepseekConfig struct {
    APIKey  string
    BaseURL string // 可选，默认为 https://api.deepseek.com/
}

// EinoConfig Eino 配置
type EinoConfig struct {
	LogLevel string `mapstructure:"log_level"`
}

// Load 加载配置
// configPath: 配置文件路径，默认为当前目录
func Load(configPath ...string) (*Config, error) {
	// 加载 .env 文件（如果存在）
	if _, err := os.Stat(".env"); err == nil {
		if err := godotenv.Load(".env"); err != nil {
			return nil, fmt.Errorf("加载 .env 文件失败: %w", err)
		}
	}

	v := viper.New()

	// 设置配置文件
	v.SetConfigName("conf")
	v.SetConfigType("yaml")

	if len(configPath) > 0 && configPath[0] != "" {
		v.AddConfigPath(configPath[0])
	} else {
		v.AddConfigPath(".")
	}

	// 读取配置文件
	if err := v.ReadInConfig(); err != nil {
		return nil, fmt.Errorf("读取配置文件失败: %w", err)
	}

	// 读取环境变量（会覆盖配置文件中的值）
	v.AutomaticEnv()

	return &Config{v: v}, nil
}

// GetServer 获取服务配置
func (c *Config) GetServer() ServerConfig {
	var cfg ServerConfig
	c.v.UnmarshalKey("server", &cfg)
	return cfg
}

// GetLog 获取日志配置
func (c *Config) GetLog() LogConfig {
	var cfg LogConfig
	c.v.UnmarshalKey("log", &cfg)
	return cfg
}

// GetEmbedding 获取 Embedding 配置
func (c *Config) GetEmbedding() EmbeddingConfig {
	var cfg EmbeddingConfig
	c.v.UnmarshalKey("embedding", &cfg)
	return cfg
}

// GetRAG 获取 RAG 配置
func (c *Config) GetRAG() RAGConfig {
	var cfg RAGConfig
	c.v.UnmarshalKey("rag", &cfg)
	return cfg
}

// GetSession 获取会话配置
func (c *Config) GetSession() SessionConfig {
	var cfg SessionConfig
	c.v.UnmarshalKey("session", &cfg)
	return cfg
}

// GetDocument 获取文档配置
func (c *Config) GetDocument() DocumentConfig {
	var cfg DocumentConfig
	c.v.UnmarshalKey("document", &cfg)
	return cfg
}

// GetMilvus 获取 Milvus 配置（从环境变量）
func (c *Config) GetMilvus() MilvusConfig {
	return MilvusConfig{
		Host:     c.v.GetString("MILVUS_HOST"),
		User:     c.v.GetString("MILVUS_USER"),
		Password: c.v.GetString("MILVUS_PASSWORD"),
	}
}

// GetRedis 获取 Redis 配置（从环境变量）
func (c *Config) GetRedis() RedisConfig {
	return RedisConfig{
		Addr:     c.v.GetString("REDIS_ADDR"),
		Password: c.v.GetString("REDIS_PASSWORD"),
		DB:       c.v.GetInt("REDIS_DB"),
	}
}

// GetOllama 获取 Ollama 配置（从环境变量）
func (c *Config) GetOllama() OllamaConfig {
	return OllamaConfig{
		Host: c.v.GetString("OLLAMA_HOST"),
	}
}

// GetDeepseek 获取 Deepseek 配置（从环境变量）
func (c *Config) GetDeepseek() DeepseekConfig {
    return DeepseekConfig{
        APIKey:  c.v.GetString("DEEPSEEK_API_KEY"),
        BaseURL: c.v.GetString("DEEPSEEK_BASE_URL"), // 可选，为空则使用默认值
    }
}

// GetEino 获取 Eino 配置（从 conf.yaml）
func (c *Config) GetEino() EinoConfig {
    var cfg EinoConfig
    c.v.UnmarshalKey("eino", &cfg)
    return cfg
}

// GetString 获取字符串配置
func (c *Config) GetString(key string) string {
	return c.v.GetString(key)
}

// GetInt 获取整数配置
func (c *Config) GetInt(key string) int {
	return c.v.GetInt(key)
}

// GetBool 获取布尔配置
func (c *Config) GetBool(key string) bool {
	return c.v.GetBool(key)
}
