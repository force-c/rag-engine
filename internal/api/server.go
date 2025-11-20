// Package api 提供 HTTP API 服务
package api

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
	"strings"
	"sync"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/force-c/rag-engine/internal/config"
	"github.com/force-c/rag-engine/internal/container"
	"github.com/force-c/rag-engine/internal/llm"
	"github.com/force-c/rag-engine/internal/memory"
	"github.com/force-c/rag-engine/internal/profile"
	"github.com/force-c/rag-engine/internal/rag"
	"github.com/force-c/rag-engine/internal/retriever"
	"github.com/force-c/rag-engine/internal/types"

	"github.com/gin-gonic/gin"
	"go.uber.org/zap"
)

// Server HTTP 服务器
type Server struct {
	container container.Container
	engine    *gin.Engine

	// 多 Profile 支持
	ragServices       map[string]*rag.Service // profileName -> RAG Service
	profilesLock      sync.RWMutex            // 保护 ragServices 并发访问
	availableProfiles []string                // 所有可用的 profile 名称
	defaultProfile    string                  // 默认 profile（用于前端初始化）
}

// mergeRAGConfig 合并 RAG 配置（Profile 优先于全局配置）
// cfg: 全局配置
// prof: Profile 配置
// 返回: (enableRAG, enableMemory)
func mergeRAGConfig(cfg *config.Config, prof *profile.Profile) (bool, bool) {
	globalRAG := cfg.GetRAG()

	// EnableRAG: Profile 优先，未设置则使用全局配置
	enableRAG := globalRAG.EnableRAG
	if prof.Features.EnableRAG != nil {
		enableRAG = *prof.Features.EnableRAG
	}

	// EnableMemory: Profile 优先，未设置则使用全局配置
	enableMemory := globalRAG.EnableMemory
	if prof.Features.EnableMemory != nil {
		enableMemory = *prof.Features.EnableMemory
	}

	return enableRAG, enableMemory
}

// NewServer 创建 HTTP 服务器
// container: 依赖注入容器
// profileNames: 要加载的 profile 名称列表
// defaultProfile: 默认 profile（仅用于前端初始化显示）
func NewServer(container container.Container, profileNames []string, defaultProfile string) (*Server, error) {
	// 根据日志级别设置 Gin 模式
	cfg := container.GetConfig()
	logCfg := cfg.GetLog()
	if logCfg.Level == "debug" {
		gin.SetMode(gin.DebugMode)
	} else {
		gin.SetMode(gin.ReleaseMode)
	}

	logger := container.GetLogger()

	// 初始化所有 Profile 的 RAG 服务
	ragServices := make(map[string]*rag.Service)
	profileMgr := container.GetProfileManager()

	for _, profileName := range profileNames {
		// 加载 profile
		prof, err := profileMgr.GetProfile(profileName)
		if err != nil {
			logger.Error("加载 Profile 失败", zap.String("profile", profileName), zap.Error(err))
			continue
		}

		// 合并配置（Profile 优先于全局配置）
		enableRAG, enableMemory := mergeRAGConfig(cfg, prof)

		// 创建 LLM Client
		llmClient, err := llm.NewClient(cfg, prof)
		if err != nil {
			logger.Error("创建 LLM 客户端失败", zap.String("profile", profileName), zap.Error(err))
			continue
		}

		// 创建 Retriever
		ret := retriever.NewRetriever(&retriever.Config{
			EmbeddingClient: container.GetEmbeddingClient(),
			VectorStore:     container.GetVectorStore(),
			CollectionName:  prof.CollectionName,
			TopK:            prof.RAG.TopK,
		})

		// 条件创建 Memory Manager
		var memoryMgr *memory.Manager
		if enableMemory {
			sessionCfg := cfg.GetSession()

			// 从容器获取 Redis 客户端（复用，不重复创建）
			redisClient := container.GetRedisClient()

			// 创建 Memory Manager
			memoryMgr = memory.NewManager(&memory.Config{
				Client:     redisClient,
				TTL:        time.Duration(sessionCfg.TTL) * time.Second,
				MaxHistory: sessionCfg.MaxHistory,
			})
			logger.Info("Memory Manager 已启用",
				zap.String("profile", profileName),
				zap.Int("ttl", sessionCfg.TTL),
				zap.Int("max_history", sessionCfg.MaxHistory))
		}

		// 创建 RAG 服务
		ragService := rag.NewService(&rag.Config{
			Profile:       prof,
			LLMClient:     llmClient,
			Retriever:     ret,
			MemoryManager: memoryMgr,
			Logger:        logger,
			EnableRAG:     enableRAG,
			EnableMemory:  enableMemory,
		})

		ragServices[profileName] = ragService
		logger.Info("Profile 加载成功",
			zap.String("profile", prof.Name),
			zap.String("display_name", prof.DisplayName),
			zap.Bool("enable_rag", enableRAG),
			zap.Bool("enable_memory", enableMemory))
	}

	if len(ragServices) == 0 {
		return nil, fmt.Errorf("没有成功加载任何 Profile")
	}

	// 验证默认 profile 是否存在，不存在则使用第一个
	if _, ok := ragServices[defaultProfile]; !ok {
		defaultProfile = profileNames[0]
		logger.Warn("默认 Profile 不存在，使用第一个",
			zap.String("default", defaultProfile))
	}

	s := &Server{
		container:         container,
		ragServices:       ragServices,
		defaultProfile:    defaultProfile, // 仅用于前端初始化
		availableProfiles: profileNames,
		engine:            gin.New(),
	}

	// 注册中间件
	s.registerMiddleware()

	// 注册路由
	s.registerRoutes()

	logger.Info("Server 初始化完成",
		zap.Int("profiles_count", len(ragServices)),
		zap.String("default_profile", defaultProfile),
		zap.Strings("available_profiles", profileNames))

	return s, nil
}

// registerMiddleware 注册中间件
func (s *Server) registerMiddleware() {
	// 自定义日志中间件（使用 zap）
	s.engine.Use(s.zapLogger())

	// 恢复中间件
	s.engine.Use(gin.Recovery())

	// CORS 中间件
	s.engine.Use(s.corsMiddleware())
}

// zapLogger Zap 日志中间件
func (s *Server) zapLogger() gin.HandlerFunc {
	logger := s.container.GetLogger()

	return func(c *gin.Context) {
		start := time.Now()
		path := c.Request.URL.Path
		query := c.Request.URL.RawQuery

		c.Next()

		latency := time.Since(start)
		status := c.Writer.Status()

		logger.Info("HTTP请求",
			zap.String("method", c.Request.Method),
			zap.String("path", path),
			zap.String("query", query),
			zap.Int("status", status),
			zap.Duration("latency", latency),
			zap.String("ip", c.ClientIP()),
		)
	}
}

// corsMiddleware CORS 中间件
func (s *Server) corsMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		c.Writer.Header().Set("Access-Control-Allow-Origin", "*")
		c.Writer.Header().Set("Access-Control-Allow-Credentials", "true")
		c.Writer.Header().Set("Access-Control-Allow-Headers", "Content-Type, Content-Length, Accept-Encoding, X-CSRF-Token, Authorization, accept, origin, Cache-Control, X-Requested-With")
		c.Writer.Header().Set("Access-Control-Allow-Methods", "POST, OPTIONS, GET, PUT, DELETE")

		if c.Request.Method == "OPTIONS" {
			c.AbortWithStatus(204)
			return
		}

		c.Next()
	}
}

// registerRoutes 注册路由
func (s *Server) registerRoutes() {
	// API 路由组（必须在静态文件之前注册）
	api := s.engine.Group("/api")
	{
		api.GET("/config", s.handleConfig)             // 获取配置（可选 profile 参数）
		api.POST("/chat", s.handleChat)                // 聊天接口（必须包含 profile_name 和 user_id）
		api.GET("/profiles", s.handleListProfiles)     // 列出所有 profiles

		// 会话管理接口
		api.POST("/auth", s.handleUserAuth)            // 用户认证
		api.GET("/sessions", s.handleListSessions)     // 列出用户会话
		api.POST("/session/new", s.handleNewSession)   // 创建新会话
		api.DELETE("/session/clear", s.handleClearSession) // 清空会话历史
		api.DELETE("/session", s.handleDeleteSession)  // 删除会话
		api.GET("/chat/history", s.handleGetHistory)   // 获取会话历史
	}

	s.engine.Static("/static", "./static")

	s.engine.GET("/", func(c *gin.Context) {
		c.File("./static/index.html")
	})

	s.engine.NoRoute(func(c *gin.Context) {
		if strings.HasPrefix(c.Request.URL.Path, "/api/") {
			c.JSON(http.StatusNotFound, gin.H{"error": "not found"})
			return
		}
		c.File("./static/index.html")
	})
}

// getRAGService 获取指定 Profile 的 RAG 服务（线程安全）
func (s *Server) getRAGService(profileName string) *rag.Service {
	s.profilesLock.RLock()
	defer s.profilesLock.RUnlock()
	return s.ragServices[profileName]
}

// getProfileInfo 获取指定 Profile 信息（线程安全）
func (s *Server) getProfileInfo(profileName string) *profile.Profile {
	profileMgr := s.container.GetProfileManager()
	prof, _ := profileMgr.GetProfile(profileName)
	return prof
}

// Start 启动服务器
func (s *Server) Start() error {
	cfg := s.container.GetConfig()
	serverCfg := cfg.GetServer()

	logger := s.container.GetLogger()
	addr := ":" + serverCfg.Port
	logger.Info("HTTP 服务启动",
		zap.String("addr", addr))

	// 使用 Gin 的 Run 方法启动服务器
	// 这会自动处理 ReadTimeout 和 WriteTimeout
	server := &http.Server{
		Addr:         addr,
		Handler:      s.engine,
		ReadTimeout:  time.Duration(serverCfg.ReadTimeout) * time.Second,
		WriteTimeout: time.Duration(serverCfg.WriteTimeout) * time.Second,
	}

	return server.ListenAndServe()
}

// Stop 停止服务器
func (s *Server) Stop() error {
	cfg := s.container.GetConfig()
	serverCfg := cfg.GetServer()

	ctx, cancel := context.WithTimeout(
		context.Background(),
		time.Duration(serverCfg.ShutdownTimeout)*time.Second,
	)
	defer cancel()

	logger := s.container.GetLogger()
	logger.Info("正在关闭 HTTP 服务...")

	// 创建临时服务器用于优雅关闭
	server := &http.Server{
		Addr:    ":" + serverCfg.Port,
		Handler: s.engine,
	}

	return server.Shutdown(ctx)
}

// handleConfig 处理配置获取请求
// 支持可选的 profile 查询参数，如: /api/config?profile=museum
// 如果不提供，返回默认 profile 配置
func (s *Server) handleConfig(c *gin.Context) {
	// 获取查询参数中的 profile，如果没有则使用默认值
	profileName := c.Query("profile")
	if profileName == "" {
		profileName = s.defaultProfile
	}

	profile := s.getProfileInfo(profileName)
	if profile == nil {
		c.JSON(http.StatusNotFound, gin.H{"error": fmt.Sprintf("Profile '%s' not found", profileName)})
		return
	}

	c.JSON(http.StatusOK, gin.H{
		"title":           profile.UI.Title,
		"welcome_message": profile.UI.WelcomeMessage,
		"placeholder":     profile.UI.Placeholder,
		"profile_name":    profile.Name,
		"display_name":    profile.DisplayName,
	})
}

// handleChat 处理聊天请求
func (s *Server) handleChat(c *gin.Context) {
	logger := s.container.GetLogger()

	// 解析请求
	var req types.ChatRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Error("解析请求失败", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	// 验证 user_id 参数
	if req.UserID == "" {
		logger.Error("UserID 参数缺失")
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id is required"})
		return
	}

	// 验证 profile_name 参数
	if req.ProfileName == "" {
		logger.Error("ProfileName 参数缺失")
		c.JSON(http.StatusBadRequest, gin.H{"error": "profile_name is required"})
		return
	}

	logger.Info("收到聊天请求",
		zap.String("user_id", req.UserID),
		zap.String("session_id", req.SessionID),
		zap.String("profile", req.ProfileName),
		zap.String("question", req.Question))

	// 设置 SSE 响应头
	c.Writer.Header().Set("Content-Type", "text/event-stream")
	c.Writer.Header().Set("Cache-Control", "no-cache")
	c.Writer.Header().Set("Connection", "keep-alive")

	// 获取 Flusher
	flusher, ok := c.Writer.(http.Flusher)
	if !ok {
		logger.Error("不支持流式响应")
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Streaming unsupported"})
		return
	}

	// 创建 SSE 写入器，同时收集回答内容
	collectorWriter := &responseCollector{
		sseWriter: &sseWriter{
			writer:  c.Writer,
			flusher: flusher,
		},
	}

	// 根据 profile_name 获取对应的 RAG 服务
	ragService := s.getRAGService(req.ProfileName)
	if ragService == nil {
		logger.Error("RAG 服务未找到", zap.String("profile", req.ProfileName))
		fmt.Fprintf(c.Writer, "data: {\"error\": \"Profile '%s' not found\"}\n\n", req.ProfileName)
		flusher.Flush()
		return
	}

	// 执行 RAG 查询（流式）
	ctx, cancel := context.WithTimeout(c.Request.Context(), 60*time.Second)
	defer cancel()

	if err := ragService.QueryStream(ctx, req.UserID, req.ProfileName, req.Question, req.SessionID, collectorWriter); err != nil {
		logger.Error("RAG 查询失败", zap.Error(err))
		fmt.Fprintf(c.Writer, "data: {\"error\": \"查询失败\"}\n\n")
		flusher.Flush()
		return
	}

	// 发送结束标记
	fmt.Fprintf(c.Writer, "data: [DONE]\n\n")
	flusher.Flush()

	// 保存完整回答到会话历史（如果启用了 memory）
	if req.SessionID != "" && collectorWriter.fullResponse != "" {
		// 获取 memory manager（从容器或通过 RAG 服务）
		if memoryMgr := s.getMemoryManager(req.ProfileName); memoryMgr != nil {
			userMsg := &schema.Message{Role: schema.User, Content: req.Question}
			assistantMsg := &schema.Message{Role: schema.Assistant, Content: collectorWriter.fullResponse}

			if err := memoryMgr.AddMessagesWithUser(ctx, req.UserID, req.ProfileName, req.SessionID, userMsg, assistantMsg); err != nil {
				logger.Warn("保存会话历史失败", zap.Error(err))
			} else {
				logger.Info("会话历史已保存",
					zap.String("user_id", req.UserID),
					zap.String("profile", req.ProfileName),
					zap.String("session_id", req.SessionID))
			}
		}
	}

	logger.Info("聊天请求处理完成",
		zap.String("user_id", req.UserID),
		zap.String("session_id", req.SessionID),
		zap.String("profile", req.ProfileName))
}

// handleListProfiles 列出所有可用的 Profile
func (s *Server) handleListProfiles(c *gin.Context) {
	s.profilesLock.RLock()
	profiles := make([]gin.H, 0, len(s.availableProfiles))

	profileMgr := s.container.GetProfileManager()
	for _, profileName := range s.availableProfiles {
		prof, err := profileMgr.GetProfile(profileName)
		if err != nil {
			continue
		}
		profiles = append(profiles, gin.H{
			"name":         prof.Name,
			"display_name": prof.DisplayName,
			"description":  prof.UI.Title,
		})
	}
	s.profilesLock.RUnlock()

	c.JSON(http.StatusOK, gin.H{
		"profiles":        profiles,
		"default_profile": s.defaultProfile, // 告诉前端默认使用哪个
	})
}

// sseWriter SSE 写入器
type sseWriter struct {
	writer  http.ResponseWriter
	flusher http.Flusher
}

// Write 实现 io.Writer 接口
func (w *sseWriter) Write(p []byte) (n int, err error) {
	// 将内容包装为 SSE 格式
	content := strings.ReplaceAll(string(p), "\n", " ")
	data := map[string]string{"content": content}
	jsonData, _ := json.Marshal(data)

	fmt.Fprintf(w.writer, "data: %s\n\n", jsonData)
	w.flusher.Flush()

	return len(p), nil
}

// responseCollector 响应收集器（同时写入 SSE 并收集完整响应）
type responseCollector struct {
	sseWriter    *sseWriter
	fullResponse string
}

// Write 实现 io.Writer 接口
func (rc *responseCollector) Write(p []byte) (n int, err error) {
	// 收集完整响应
	rc.fullResponse += string(p)
	// 写入 SSE
	return rc.sseWriter.Write(p)
}

// getMemoryManager 获取指定 Profile 的 Memory Manager
func (s *Server) getMemoryManager(profileName string) *memory.Manager {
    // 直接使用容器中的 Redis 创建 Memory Manager（不依赖 RAG 服务存在与否）
    cfg := s.container.GetConfig()
    sessionCfg := cfg.GetSession()
    redisClient := s.container.GetRedisClient()

    if redisClient == nil {
        return nil
    }

    return memory.NewManager(&memory.Config{
        Client:     redisClient,
        TTL:        time.Duration(sessionCfg.TTL) * time.Second,
        MaxHistory: sessionCfg.MaxHistory,
    })
}

// ========== 会话管理处理函数 ==========

// handleUserAuth 处理用户认证请求
func (s *Server) handleUserAuth(c *gin.Context) {
	logger := s.container.GetLogger()

	var req types.UserAuthRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Error("解析认证请求失败", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	// 简单验证：只要 user_id 不为空即可（生产环境应该验证数据库）
	if req.UserID == "" {
		c.JSON(http.StatusBadRequest, types.UserAuthResponse{
			Success: false,
			Message: "用户ID不能为空",
		})
		return
	}

	logger.Info("用户认证成功", zap.String("user_id", req.UserID))

	c.JSON(http.StatusOK, types.UserAuthResponse{
		Success: true,
		Message: "认证成功",
		UserID:  req.UserID,
	})
}

// handleListSessions 列出用户会话
func (s *Server) handleListSessions(c *gin.Context) {
	logger := s.container.GetLogger()

	userID := c.Query("user_id")
	profileName := c.Query("profile_name")

	if userID == "" || profileName == "" {
		logger.Error("参数缺失", zap.String("user_id", userID), zap.String("profile_name", profileName))
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id and profile_name are required"})
		return
	}

	memoryMgr := s.getMemoryManager(profileName)
	if memoryMgr == nil {
		c.JSON(http.StatusOK, gin.H{"sessions": []types.SessionListItem{}})
		return
	}

	ctx := context.Background()
	sessions, err := memoryMgr.ListUserSessions(ctx, userID, profileName)
	if err != nil {
		logger.Error("列出会话失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list sessions"})
		return
	}

	// 转换为前端格式
	items := make([]types.SessionListItem, len(sessions))
	for i, session := range sessions {
		items[i] = types.SessionListItem{
			SessionID:    session.SessionID,
			ProfileName:  session.ProfileName,
			MessageCount: session.MessageCount,
			LastActive:   session.LastActive.Format("2006-01-02 15:04:05"),
		}
	}

	c.JSON(http.StatusOK, gin.H{"sessions": items})
}

// handleNewSession 创建新会话
func (s *Server) handleNewSession(c *gin.Context) {
	logger := s.container.GetLogger()

	var req types.NewSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Error("解析请求失败", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	if req.UserID == "" || req.ProfileName == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id and profile_name are required"})
		return
	}

    // 生成新的 session ID（防止用户ID过短导致越界）
    userPrefix := req.UserID
    if len(userPrefix) > 8 {
        userPrefix = userPrefix[:8]
    }
    sessionID := fmt.Sprintf("session_%d_%s", time.Now().UnixNano(), userPrefix)

    logger.Info("创建新会话",
        zap.String("user_id", req.UserID),
        zap.String("profile", req.ProfileName),
        zap.String("session_id", sessionID))

    memoryMgr := s.getMemoryManager(req.ProfileName)
    if memoryMgr != nil {
        ctx := context.Background()
        _ = memoryMgr.RegisterSession(ctx, req.UserID, req.ProfileName, sessionID)
    }

    c.JSON(http.StatusOK, types.NewSessionResponse{
        SessionID: sessionID,
    })
}

// handleClearSession 清空会话历史
func (s *Server) handleClearSession(c *gin.Context) {
	logger := s.container.GetLogger()

	var req types.ClearSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Error("解析请求失败", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	if req.UserID == "" || req.ProfileName == "" || req.SessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id, profile_name and session_id are required"})
		return
	}

	memoryMgr := s.getMemoryManager(req.ProfileName)
	if memoryMgr == nil {
		c.JSON(http.StatusOK, gin.H{"success": true})
		return
	}

	ctx := context.Background()
	if err := memoryMgr.ClearHistoryWithUser(ctx, req.UserID, req.ProfileName, req.SessionID); err != nil {
		logger.Error("清空会话历史失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to clear session"})
		return
	}

	logger.Info("会话历史已清空",
		zap.String("user_id", req.UserID),
		zap.String("profile", req.ProfileName),
		zap.String("session_id", req.SessionID))

	c.JSON(http.StatusOK, gin.H{"success": true})
}

// handleDeleteSession 删除会话
func (s *Server) handleDeleteSession(c *gin.Context) {
	logger := s.container.GetLogger()

	var req types.DeleteSessionRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		logger.Error("解析请求失败", zap.Error(err))
		c.JSON(http.StatusBadRequest, gin.H{"error": "Invalid request"})
		return
	}

	if req.UserID == "" || req.ProfileName == "" || req.SessionID == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "user_id, profile_name and session_id are required"})
		return
	}

	memoryMgr := s.getMemoryManager(req.ProfileName)
	if memoryMgr == nil {
		c.JSON(http.StatusOK, gin.H{"success": true})
		return
	}

	ctx := context.Background()
	if err := memoryMgr.DeleteSession(ctx, req.UserID, req.ProfileName, req.SessionID); err != nil {
		logger.Error("删除会话失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to delete session"})
		return
	}

	logger.Info("会话已删除",
		zap.String("user_id", req.UserID),
		zap.String("profile", req.ProfileName),
		zap.String("session_id", req.SessionID))

	c.JSON(http.StatusOK, gin.H{"success": true})
}

// handleGetHistory 获取会话历史
func (s *Server) handleGetHistory(c *gin.Context) {
    logger := s.container.GetLogger()

    userID := c.Query("user_id")
    profileName := c.Query("profile_name")
    sessionID := c.Query("session_id")

    if userID == "" || profileName == "" {
        c.JSON(http.StatusBadRequest, gin.H{"error": "user_id and profile_name are required"})
        return
    }

	memoryMgr := s.getMemoryManager(profileName)
	if memoryMgr == nil {
		c.JSON(http.StatusOK, types.GetHistoryResponse{
			SessionID: sessionID,
			Messages:  []types.Message{},
		})
		return
	}

    ctx := context.Background()

    // 当未提供 session_id 时，按用户+场景恢复最近一次会话
    if sessionID == "" {
        sessions, err := memoryMgr.ListUserSessions(ctx, userID, profileName)
        if err != nil {
            logger.Error("列出会话失败", zap.Error(err))
            c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to list sessions"})
            return
        }

        var latestID string
        var latestTime time.Time
        for _, sInfo := range sessions {
            if latestID == "" || sInfo.LastActive.After(latestTime) {
                latestID = sInfo.SessionID
                latestTime = sInfo.LastActive
            }
        }

        if latestID == "" {
            c.JSON(http.StatusOK, types.GetHistoryResponse{
                SessionID: "",
                Messages:  []types.Message{},
            })
            return
        }
        sessionID = latestID
    }

    history, err := memoryMgr.GetHistoryWithUser(ctx, userID, profileName, sessionID)
	if err != nil {
		logger.Error("获取会话历史失败", zap.Error(err))
		c.JSON(http.StatusInternalServerError, gin.H{"error": "Failed to get history"})
		return
	}

	// 转换为前端格式
	messages := make([]types.Message, len(history))
	for i, msg := range history {
		messages[i] = types.Message{
			Role:    string(msg.Role),
			Content: msg.Content,
		}
	}

	c.JSON(http.StatusOK, types.GetHistoryResponse{
		SessionID: sessionID,
		Messages:  messages,
	})
}
