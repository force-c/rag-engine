// Package profile 提供 Profile 配置管理
package profile

import (
	"fmt"
	"os"
	"path/filepath"

	"gopkg.in/yaml.v3"
)

// Manager Profile 管理器接口
type Manager interface {
	GetProfile(name string) (*Profile, error)
	LoadProfile(name string) error
	ListProfiles() []string
}

// Profile 场景配置
type Profile struct {
	Name            string           `yaml:"name"`
	DisplayName     string           `yaml:"display_name"`
	CollectionName  string           `yaml:"collection_name"`
	Document        DocumentConfig   `yaml:"document"`
	LLM             LLMConfig        `yaml:"llm"`
	RAG             RAGConfig        `yaml:"rag"`
	UI              UIConfig         `yaml:"ui"`
	Features        FeaturesConfig   `yaml:"features"`
}

// DocumentConfig 文档配置
type DocumentConfig struct {
	ChunkSize        int      `yaml:"chunk_size"`
	ChunkOverlap     int      `yaml:"chunk_overlap"`
	SupportedFormats []string `yaml:"supported_formats"`
}

// LLMConfig LLM 配置
type LLMConfig struct {
	Backend        string         `yaml:"backend"`  // LLM 后端: ollama, deepseek
	Model          string         `yaml:"model"`
	Temperature    float32        `yaml:"temperature"`
	MaxTokens      int            `yaml:"max_tokens"`
	PromptTemplate PromptTemplate `yaml:"prompt_template"` // 提示词模板配置
}

// PromptTemplate 提示词模板配置
type PromptTemplate struct {
	Role           string                 `yaml:"role"`             // 角色定义
	Domain         string                 `yaml:"domain"`           // 领域
	SystemTemplate string                 `yaml:"system_template"`  // 系统消息模板
	RAGTemplate    string                 `yaml:"rag_template"`     // RAG 场景模板
	Variables      map[string]interface{} `yaml:"variables"`        // 模板变量
}

// RAGConfig RAG 配置
type RAGConfig struct {
	TopK                int     `yaml:"top_k"`
	SimilarityThreshold float64 `yaml:"similarity_threshold"`
}

// UIConfig UI 配置
type UIConfig struct {
	Title          string `yaml:"title"`
	WelcomeMessage string `yaml:"welcome_message"`
	Placeholder    string `yaml:"placeholder"`
}

// FeaturesConfig 特性配置
type FeaturesConfig struct {
	EnableRAG            *bool `yaml:"enable_rag,omitempty"`            // 是否启用 RAG（nil 表示使用全局配置）
	EnableMemory         *bool `yaml:"enable_memory,omitempty"`         // 是否启用会话记忆（nil 表示使用全局配置）
	EnableSession        bool  `yaml:"enable_session"`                  // 是否启用会话管理
	EnableHistorySummary bool  `yaml:"enable_history_summary"`          // 是否启用历史摘要
	EnableToolCall       bool  `yaml:"enable_tool_call"`                // 是否启用工具调用
}

// manager Profile 管理器实现
type manager struct {
	profilesDir string
	profiles    map[string]*Profile
}

// NewManager 创建 Profile 管理器
// profilesDir: profiles 目录路径，默认为 "./profiles"
func NewManager(profilesDir ...string) (Manager, error) {
	dir := "./profiles"
	if len(profilesDir) > 0 && profilesDir[0] != "" {
		dir = profilesDir[0]
	}

	// 检查目录是否存在
	if _, err := os.Stat(dir); os.IsNotExist(err) {
		return nil, fmt.Errorf("profiles 目录不存在: %s", dir)
	}

	m := &manager{
		profilesDir: dir,
		profiles:    make(map[string]*Profile),
	}

	return m, nil
}

// GetProfile 获取指定 Profile
func (m *manager) GetProfile(name string) (*Profile, error) {
	// 如果已加载，直接返回
	if profile, ok := m.profiles[name]; ok {
		return profile, nil
	}

	// 否则加载后返回
	if err := m.LoadProfile(name); err != nil {
		return nil, err
	}

	return m.profiles[name], nil
}

// LoadProfile 加载指定 Profile
func (m *manager) LoadProfile(name string) error {
	filename := filepath.Join(m.profilesDir, name+".yaml")

	// 读取文件
	data, err := os.ReadFile(filename)
	if err != nil {
		return fmt.Errorf("读取 profile 文件失败: %w", err)
	}

	// 解析 YAML
	var profile Profile
	if err := yaml.Unmarshal(data, &profile); err != nil {
		return fmt.Errorf("解析 profile 配置失败: %w", err)
	}

	// 验证必填字段
	if profile.Name == "" {
		return fmt.Errorf("profile name 不能为空")
	}
	if profile.CollectionName == "" {
		return fmt.Errorf("collection_name 不能为空")
	}

	// 保存到缓存
	m.profiles[name] = &profile

	return nil
}

// ListProfiles 列出所有可用的 Profile
func (m *manager) ListProfiles() []string {
	var names []string

	// 读取目录
	entries, err := os.ReadDir(m.profilesDir)
	if err != nil {
		return names
	}

	// 过滤 yaml 文件
	for _, entry := range entries {
		if !entry.IsDir() && filepath.Ext(entry.Name()) == ".yaml" {
			name := entry.Name()[:len(entry.Name())-5] // 去掉 .yaml 后缀
			names = append(names, name)
		}
	}

	return names
}
