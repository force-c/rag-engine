// Package types 定义公共类型
package types

// ChatRequest 聊天请求
type ChatRequest struct {
	UserID      string `json:"user_id"`      // 用户ID
	SessionID   string `json:"session_id"`   // 会话ID
	Question    string `json:"question"`     // 用户问题
	ProfileName string `json:"profile_name"` // Profile 名称
}

// ChatResponse 聊天响应
type ChatResponse struct {
	Answer    string   `json:"answer"`     // 回答
	SessionID string   `json:"session_id"` // 会话ID
	Sources   []Source `json:"sources"`    // 参考来源
}

// Source 参考来源
type Source struct {
	Content  string                 `json:"content"` // 内容
	Score    float32                `json:"score"`   // 相似度分数
	Metadata map[string]interface{} `json:"metadata,omitempty"` // 元数据
}

// Document 文档
type Document struct {
	ID       string                 `json:"id"`                  // 文档ID
	Content  string                 `json:"content"`             // 文档内容
	Metadata map[string]interface{} `json:"metadata,omitempty"`  // 元数据
	Embedding []float32             `json:"embedding,omitempty"` // 向量
}

// DocumentWithScore 带分数的文档
type DocumentWithScore struct {
	Document Document `json:"document"`
	Score    float32  `json:"score"`
}

// Message 消息
type Message struct {
	Role    string `json:"role"`    // 角色：user, assistant, system
	Content string `json:"content"` // 内容
}

// SessionHistory 会话历史
type SessionHistory struct {
	SessionID string    `json:"session_id"` // 会话ID
	Messages  []Message `json:"messages"`   // 消息列表
	CreatedAt int64     `json:"created_at"` // 创建时间（Unix 时间戳）
	UpdatedAt int64     `json:"updated_at"` // 更新时间（Unix 时间戳）
}

// ========== 会话管理相关类型 ==========

// UserAuthRequest 用户认证请求
type UserAuthRequest struct {
	UserID string `json:"user_id"` // 用户ID
}

// UserAuthResponse 用户认证响应
type UserAuthResponse struct {
	Success bool   `json:"success"` // 是否成功
	Message string `json:"message"` // 消息
	UserID  string `json:"user_id"` // 用户ID
}

// ListSessionsRequest 列出会话请求
type ListSessionsRequest struct {
	UserID      string `json:"user_id"`      // 用户ID
	ProfileName string `json:"profile_name"` // Profile 名称
}

// SessionListItem 会话列表项
type SessionListItem struct {
	SessionID    string `json:"session_id"`    // 会话ID
	ProfileName  string `json:"profile_name"`  // Profile 名称
	MessageCount int    `json:"message_count"` // 消息数量
	LastActive   string `json:"last_active"`   // 最后活跃时间
}

// NewSessionRequest 新建会话请求
type NewSessionRequest struct {
	UserID      string `json:"user_id"`      // 用户ID
	ProfileName string `json:"profile_name"` // Profile 名称
}

// NewSessionResponse 新建会话响应
type NewSessionResponse struct {
	SessionID string `json:"session_id"` // 会话ID
}

// ClearSessionRequest 清空会话请求
type ClearSessionRequest struct {
	UserID      string `json:"user_id"`      // 用户ID
	ProfileName string `json:"profile_name"` // Profile 名称
	SessionID   string `json:"session_id"`   // 会话ID
}

// DeleteSessionRequest 删除会话请求
type DeleteSessionRequest struct {
	UserID      string `json:"user_id"`      // 用户ID
	ProfileName string `json:"profile_name"` // Profile 名称
	SessionID   string `json:"session_id"`   // 会话ID
}

// GetHistoryRequest 获取历史请求
type GetHistoryRequest struct {
	UserID      string `json:"user_id"`      // 用户ID
	ProfileName string `json:"profile_name"` // Profile 名称
	SessionID   string `json:"session_id"`   // 会话ID
}

// GetHistoryResponse 获取历史响应
type GetHistoryResponse struct {
	SessionID string    `json:"session_id"` // 会话ID
	Messages  []Message `json:"messages"`   // 消息列表
}
