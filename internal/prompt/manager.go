// Package prompt 提供基于 Eino 的提示词管理功能
package prompt

import (
	"context"
	"fmt"

	"github.com/cloudwego/eino/components/prompt"
	"github.com/cloudwego/eino/schema"
	"github.com/force-c/rag-engine/internal/profile"
)

// Manager 提示词管理器
type Manager struct {
	profile *profile.Profile
}

// NewManager 创建提示词管理器
func NewManager(prof *profile.Profile) *Manager {
	return &Manager{profile: prof}
}

// BuildRAGMessages 构建 RAG 场景的消息列表
// ctx: 上下文
// context: 参考资料（从向量库检索的文档）
// question: 用户问题
// history: 对话历史（可选）
func (m *Manager) BuildRAGMessages(ctx context.Context, contextDocs, question string, history ...*schema.Message) ([]*schema.Message, error) {
	messages := make([]*schema.Message, 0)

	// 1. 构建系统消息
	if m.profile.LLM.PromptTemplate.SystemTemplate != "" {
		systemMsg, err := m.buildSystemMessage(ctx)
		if err != nil {
			return nil, fmt.Errorf("构建系统消息失败: %w", err)
		}
		messages = append(messages, systemMsg)
	}

	// 2. 添加历史消息
	messages = append(messages, history...)

	// 3. 构建 RAG 用户消息（包含参考资料和问题）
	ragMsg, err := m.buildRAGUserMessage(ctx, contextDocs, question)
	if err != nil {
		return nil, fmt.Errorf("构建 RAG 用户消息失败: %w", err)
	}
	messages = append(messages, ragMsg)

	return messages, nil
}

// BuildDirectMessages 构建直接对话的消息列表（无 RAG）
// ctx: 上下文
// question: 用户问题
// history: 对话历史（可选）
func (m *Manager) BuildDirectMessages(ctx context.Context, question string, history ...*schema.Message) ([]*schema.Message, error) {
	messages := make([]*schema.Message, 0)

	// 1. 构建系统消息
	if m.profile.LLM.PromptTemplate.SystemTemplate != "" {
		systemMsg, err := m.buildSystemMessage(ctx)
		if err != nil {
			return nil, fmt.Errorf("构建系统消息失败: %w", err)
		}
		messages = append(messages, systemMsg)
	}

	// 2. 添加历史消息
	messages = append(messages, history...)

	// 3. 添加用户问题
	messages = append(messages, schema.UserMessage(question))

	return messages, nil
}

// buildSystemMessage 构建系统消息
func (m *Manager) buildSystemMessage(ctx context.Context) (*schema.Message, error) {
	template := prompt.FromMessages(
		schema.FString,
		schema.SystemMessage(m.profile.LLM.PromptTemplate.SystemTemplate),
	)

	// 准备变量
	variables := m.prepareVariables()

	msgs, err := template.Format(ctx, variables)
	if err != nil {
		return nil, err
	}

	if len(msgs) == 0 {
		return nil, fmt.Errorf("系统消息模板格式化后为空")
	}

	return msgs[0], nil
}

// buildRAGUserMessage 构建 RAG 场景的用户消息
func (m *Manager) buildRAGUserMessage(ctx context.Context, contextDocs, question string) (*schema.Message, error) {
	// 如果没有配置 RAG 模板，使用默认格式
	ragTemplate := m.profile.LLM.PromptTemplate.RAGTemplate
	if ragTemplate == "" {
		ragTemplate = "参考资料：\n{context}\n\n用户问题：{question}"
	}

	template := prompt.FromMessages(
		schema.FString,
		schema.UserMessage(ragTemplate),
	)

	variables := map[string]interface{}{
		"context":  contextDocs,
		"question": question,
	}

	msgs, err := template.Format(ctx, variables)
	if err != nil {
		return nil, err
	}

	if len(msgs) == 0 {
		return nil, fmt.Errorf("RAG 用户消息模板格式化后为空")
	}

	return msgs[0], nil
}

// prepareVariables 准备模板变量
func (m *Manager) prepareVariables() map[string]interface{} {
	variables := make(map[string]interface{})

	// 添加预定义变量
	if m.profile.LLM.PromptTemplate.Role != "" {
		variables["role"] = m.profile.LLM.PromptTemplate.Role
	}
	if m.profile.LLM.PromptTemplate.Domain != "" {
		variables["domain"] = m.profile.LLM.PromptTemplate.Domain
	}

	// 合并用户自定义变量
	for key, value := range m.profile.LLM.PromptTemplate.Variables {
		variables[key] = value
	}

	return variables
}
