// Package rag 提供 RAG (Retrieval-Augmented Generation) 核心服务
package rag

import (
	"context"
	"fmt"
	"io"

	"github.com/cloudwego/eino/schema"
	"github.com/force-c/rag-engine/internal/formatter"
	"github.com/force-c/rag-engine/internal/llm"
	"github.com/force-c/rag-engine/internal/logger"
	"github.com/force-c/rag-engine/internal/memory"
	"github.com/force-c/rag-engine/internal/profile"
	"github.com/force-c/rag-engine/internal/prompt"
	"github.com/force-c/rag-engine/internal/retriever"
	"go.uber.org/zap"
)

// Service RAG 服务
type Service struct {
	profile       *profile.Profile
	llmClient     llm.Client
	retriever     *retriever.Retriever
	promptManager *prompt.Manager
	memoryManager *memory.Manager
	docFormatter  *formatter.DocumentFormatter
	logger        logger.Logger
	enableRAG     bool // 是否启用 RAG（检索增强）
	enableMemory  bool // 是否启用会话记忆
}

// Config RAG 服务配置
type Config struct {
	Profile       *profile.Profile
	LLMClient     llm.Client
	Retriever     *retriever.Retriever
	MemoryManager *memory.Manager
	Logger        logger.Logger
	EnableRAG     bool // 是否启用 RAG
	EnableMemory  bool // 是否启用会话记忆
}

// NewService 创建 RAG 服务
func NewService(cfg *Config) *Service {
	return &Service{
		profile:       cfg.Profile,
		llmClient:     cfg.LLMClient,
		retriever:     cfg.Retriever,
		promptManager: prompt.NewManager(cfg.Profile),
		memoryManager: cfg.MemoryManager,
		docFormatter:  formatter.NewFormatter(formatter.FormatNumbered),
		logger:        cfg.Logger,
		enableRAG:     cfg.EnableRAG,
		enableMemory:  cfg.EnableMemory,
	}
}

// Query 执行查询（非流式）
// ctx: 上下文
// userID: 用户 ID
// profileName: Profile 名称
// question: 用户问题
// sessionID: 会话 ID（可选，用于多轮对话）
func (s *Service) Query(ctx context.Context, userID, profileName, question, sessionID string) (string, error) {
	s.logger.Info("执行 RAG 查询",
		zap.String("user_id", userID),
		zap.String("profile", profileName),
		zap.String("question", question),
		zap.String("session_id", sessionID),
		zap.Bool("enable_rag", s.enableRAG),
		zap.Bool("enable_memory", s.enableMemory))

	// 1. 获取历史消息（如果启用记忆）
	var history []*schema.Message
	if s.enableMemory && sessionID != "" && userID != "" {
		var err error
		history, err = s.memoryManager.GetHistoryWithUser(ctx, userID, profileName, sessionID)
		if err != nil {
			s.logger.Warn("获取会话历史失败", zap.Error(err))
			// 不中断流程，继续执行
		}
		s.logger.Info("获取会话历史", zap.Int("history_count", len(history)))
	}

	// 2. 构建消息列表
	var messages []*schema.Message
	var err error

	if s.enableRAG {
		// RAG 模式：检索文档 + 构建 RAG 提示词
		messages, err = s.buildRAGMessages(ctx, question, history)
	} else {
		// 直接对话模式
		messages, err = s.buildDirectMessages(ctx, question, history)
	}

	if err != nil {
		return "", fmt.Errorf("构建消息失败: %w", err)
	}

	s.logger.Info("消息构建完成", zap.Int("message_count", len(messages)))

	// 3. 调用 LLM 生成回答
	response, err := s.llmClient.Generate(ctx, messages)
	if err != nil {
		return "", fmt.Errorf("LLM 生成失败: %w", err)
	}

	// 4. 保存对话历史（如果启用记忆）
	if s.enableMemory && sessionID != "" && userID != "" {
		userMsg := schema.UserMessage(question)
		assistantMsg := schema.AssistantMessage(response, nil)

		if err := s.memoryManager.AddMessagesWithUser(ctx, userID, profileName, sessionID, userMsg, assistantMsg); err != nil {
			s.logger.Warn("保存会话历史失败", zap.Error(err))
			// 不影响返回结果
		}
	}

	return response, nil
}

// QueryStream 执行流式查询
// ctx: 上下文
// userID: 用户 ID
// profileName: Profile 名称
// question: 用户问题
// sessionID: 会话 ID（可选）
// writer: 输出流
func (s *Service) QueryStream(ctx context.Context, userID, profileName, question, sessionID string, writer io.Writer) error {
	s.logger.Info("执行流式 RAG 查询",
		zap.String("user_id", userID),
		zap.String("profile", profileName),
		zap.String("question", question),
		zap.String("session_id", sessionID))

	// 1. 获取历史消息
	var history []*schema.Message
	if s.enableMemory && sessionID != "" && userID != "" {
		var err error
		history, err = s.memoryManager.GetHistoryWithUser(ctx, userID, profileName, sessionID)
		if err != nil {
			s.logger.Warn("获取会话历史失败", zap.Error(err))
		}
	}

	// 2. 构建消息列表
	var messages []*schema.Message
	var err error

	if s.enableRAG {
		messages, err = s.buildRAGMessages(ctx, question, history)
	} else {
		messages, err = s.buildDirectMessages(ctx, question, history)
	}

	if err != nil {
		return fmt.Errorf("构建消息失败: %w", err)
	}

	// 3. 流式生成
	if err := s.llmClient.GenerateStream(ctx, messages, writer); err != nil {
		return fmt.Errorf("LLM 流式生成失败: %w", err)
	}

	return nil
}

// buildRAGMessages 构建 RAG 场景的消息（包含检索文档）
func (s *Service) buildRAGMessages(ctx context.Context, question string, history []*schema.Message) ([]*schema.Message, error) {
	// 1. 检索相关文档
	docs, err := s.retriever.Retrieve(ctx, question)
	if err != nil {
		return nil, fmt.Errorf("文档检索失败: %w", err)
	}

	s.logger.Info("文档检索完成", zap.Int("doc_count", len(docs)))

	// 2. 格式化文档
	contextText := s.docFormatter.Format(docs)

	// 3. 使用 Input Manager 构建消息
	messages, err := s.promptManager.BuildRAGMessages(ctx, contextText, question, history...)
	if err != nil {
		return nil, err
	}

	return messages, nil
}

// buildDirectMessages 构建直接对话消息（无 RAG）
func (s *Service) buildDirectMessages(ctx context.Context, question string, history []*schema.Message) ([]*schema.Message, error) {
	messages, err := s.promptManager.BuildDirectMessages(ctx, question, history...)
	if err != nil {
		return nil, err
	}

	return messages, nil
}
