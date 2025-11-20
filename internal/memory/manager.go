// Package memory 提供会话记忆管理功能
package memory

import (
	"context"
	"encoding/json"
	"fmt"
	"time"

	"github.com/cloudwego/eino/schema"
	"github.com/redis/go-redis/v9"
)

// Manager 记忆管理器（基于 Redis）
type Manager struct {
    client     *redis.Client
    ttl        time.Duration
    maxHistory int
}

// Config 记忆管理器配置
type Config struct {
	Client     *redis.Client
	TTL        time.Duration // 会话过期时间
	MaxHistory int           // 最大历史消息数
}

// NewManager 创建记忆管理器
func NewManager(cfg *Config) *Manager {
	return &Manager{
		client:     cfg.Client,
		ttl:        cfg.TTL,
		maxHistory: cfg.MaxHistory,
	}
}

// GetHistory 获取会话历史
// sessionID: 会话 ID
// returns: 历史消息列表（Eino 标准格式）
func (m *Manager) GetHistory(ctx context.Context, sessionID string) ([]*schema.Message, error) {
	key := m.sessionKey(sessionID)

	// 从 Redis 获取历史消息
	data, err := m.client.Get(ctx, key).Result()
	if err == redis.Nil {
		// 会话不存在，返回空历史
		return []*schema.Message{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("获取会话历史失败: %w", err)
	}

	// 反序列化
	var messages []*schema.Message
	if err := json.Unmarshal([]byte(data), &messages); err != nil {
		return nil, fmt.Errorf("反序列化会话历史失败: %w", err)
	}

	return messages, nil
}

// AddMessage 添加消息到会话历史
// sessionID: 会话 ID
// message: 要添加的消息
func (m *Manager) AddMessage(ctx context.Context, sessionID string, message *schema.Message) error {
	// 获取当前历史
	history, err := m.GetHistory(ctx, sessionID)
	if err != nil {
		return err
	}

	// 添加新消息
	history = append(history, message)

	// 限制历史长度
	if len(history) > m.maxHistory {
		history = history[len(history)-m.maxHistory:]
	}

	// 保存回 Redis
	return m.saveHistory(ctx, sessionID, history)
}

// AddMessages 批量添加消息（用于添加 Q&A 对）
func (m *Manager) AddMessages(ctx context.Context, sessionID string, messages ...*schema.Message) error {
	// 获取当前历史
	history, err := m.GetHistory(ctx, sessionID)
	if err != nil {
		return err
	}

	// 添加新消息
	history = append(history, messages...)

	// 限制历史长度
	if len(history) > m.maxHistory {
		history = history[len(history)-m.maxHistory:]
	}

	// 保存回 Redis
	return m.saveHistory(ctx, sessionID, history)
}

// ClearHistory 清空会话历史
func (m *Manager) ClearHistory(ctx context.Context, sessionID string) error {
	key := m.sessionKey(sessionID)
	return m.client.Del(ctx, key).Err()
}

// saveHistory 保存历史消息到 Redis
func (m *Manager) saveHistory(ctx context.Context, sessionID string, messages []*schema.Message) error {
	key := m.sessionKey(sessionID)

	// 序列化
	data, err := json.Marshal(messages)
	if err != nil {
		return fmt.Errorf("序列化会话历史失败: %w", err)
	}

	// 保存到 Redis（带过期时间）
	if err := m.client.Set(ctx, key, data, m.ttl).Err(); err != nil {
		return fmt.Errorf("保存会话历史失败: %w", err)
	}

	return nil
}

// sessionKey 生成 Redis key（包含用户和场景信息）
// 格式: chat:history:{user_id}:{profile_name}:{session_id}
func (m *Manager) sessionKey(sessionID string) string {
	return fmt.Sprintf("session:%s:history", sessionID)
}

// sessionKeyWithUser 生成包含用户和场景的 Redis key
func (m *Manager) sessionKeyWithUser(userID, profileName, sessionID string) string {
    return fmt.Sprintf("chat:history:%s:%s:%s", userID, profileName, sessionID)
}

func (m *Manager) sessionsKey(userID, profileName string) string {
    return fmt.Sprintf("chat:sessions:%s:%s", userID, profileName)
}

// GetRecentHistory 获取最近 N 条消息
func (m *Manager) GetRecentHistory(ctx context.Context, sessionID string, count int) ([]*schema.Message, error) {
	history, err := m.GetHistory(ctx, sessionID)
	if err != nil {
		return nil, err
	}

	if len(history) <= count {
		return history, nil
	}

	return history[len(history)-count:], nil
}

// ========== 用户会话管理方法 ==========

// GetHistoryWithUser 获取指定用户和场景的会话历史
func (m *Manager) GetHistoryWithUser(ctx context.Context, userID, profileName, sessionID string) ([]*schema.Message, error) {
	key := m.sessionKeyWithUser(userID, profileName, sessionID)

	data, err := m.client.Get(ctx, key).Result()
	if err == redis.Nil {
		return []*schema.Message{}, nil
	}
	if err != nil {
		return nil, fmt.Errorf("获取会话历史失败: %w", err)
	}

	var messages []*schema.Message
	if err := json.Unmarshal([]byte(data), &messages); err != nil {
		return nil, fmt.Errorf("反序列化会话历史失败: %w", err)
	}

	return messages, nil
}

// AddMessageWithUser 添加消息到指定用户和场景的会话
func (m *Manager) AddMessageWithUser(ctx context.Context, userID, profileName, sessionID string, message *schema.Message) error {
	history, err := m.GetHistoryWithUser(ctx, userID, profileName, sessionID)
	if err != nil {
		return err
	}

	history = append(history, message)

	if len(history) > m.maxHistory {
		history = history[len(history)-m.maxHistory:]
	}

	return m.saveHistoryWithUser(ctx, userID, profileName, sessionID, history)
}

// AddMessagesWithUser 批量添加消息到指定用户和场景的会话
func (m *Manager) AddMessagesWithUser(ctx context.Context, userID, profileName, sessionID string, messages ...*schema.Message) error {
    history, err := m.GetHistoryWithUser(ctx, userID, profileName, sessionID)
    if err != nil {
        return err
    }

	history = append(history, messages...)

	if len(history) > m.maxHistory {
		history = history[len(history)-m.maxHistory:]
	}

    if err := m.saveHistoryWithUser(ctx, userID, profileName, sessionID, history); err != nil {
        return err
    }
    return m.touchSession(ctx, userID, profileName, sessionID)
}

// ClearHistoryWithUser 清空指定用户和场景的会话历史
func (m *Manager) ClearHistoryWithUser(ctx context.Context, userID, profileName, sessionID string) error {
    key := m.sessionKeyWithUser(userID, profileName, sessionID)
    if err := m.client.Del(ctx, key).Err(); err != nil {
        return err
    }
    return m.touchSession(ctx, userID, profileName, sessionID)
}

// saveHistoryWithUser 保存指定用户和场景的会话历史
func (m *Manager) saveHistoryWithUser(ctx context.Context, userID, profileName, sessionID string, messages []*schema.Message) error {
    key := m.sessionKeyWithUser(userID, profileName, sessionID)

	data, err := json.Marshal(messages)
	if err != nil {
		return fmt.Errorf("序列化会话历史失败: %w", err)
	}

    if err := m.client.Set(ctx, key, data, m.ttl).Err(); err != nil {
        return fmt.Errorf("保存会话历史失败: %w", err)
    }

    return nil
}

// SessionInfo 会话信息
type SessionInfo struct {
	SessionID   string    `json:"session_id"`
	ProfileName string    `json:"profile_name"`
	MessageCount int      `json:"message_count"`
	LastActive  time.Time `json:"last_active"`
}

// ListUserSessions 列出用户在指定场景下的所有会话
func (m *Manager) ListUserSessions(ctx context.Context, userID, profileName string) ([]SessionInfo, error) {
    key := m.sessionsKey(userID, profileName)

    zs, err := m.client.ZRevRangeWithScores(ctx, key, 0, -1).Result()
    if err != nil && err != redis.Nil {
        return nil, fmt.Errorf("获取会话列表失败: %w", err)
    }

    var sessions []SessionInfo

    if len(zs) == 0 {
        // 兼容旧数据：回退到扫描历史键
        pattern := fmt.Sprintf("chat:history:%s:%s:*", userID, profileName)
        iter := m.client.Scan(ctx, 0, pattern, 0).Iterator()
        for iter.Next(ctx) {
            keyH := iter.Val()
            parts := []byte(keyH)
            lastColon := -1
            for i := len(parts) - 1; i >= 0; i-- {
                if parts[i] == ':' {
                    lastColon = i
                    break
                }
            }
            if lastColon == -1 {
                continue
            }
            sessionID := string(parts[lastColon+1:])
            data, err := m.client.Get(ctx, keyH).Result()
            if err != nil {
                continue
            }
            var messages []*schema.Message
            if err := json.Unmarshal([]byte(data), &messages); err != nil {
                continue
            }
            ttl, err := m.client.TTL(ctx, keyH).Result()
            lastActive := time.Now()
            if err == nil && ttl > 0 {
                lastActive = time.Now().Add(-m.ttl).Add(ttl)
            }
            sessions = append(sessions, SessionInfo{
                SessionID:    sessionID,
                ProfileName:  profileName,
                MessageCount: len(messages),
                LastActive:   lastActive,
            })
        }
        if err := iter.Err(); err != nil {
            return nil, fmt.Errorf("扫描会话列表失败: %w", err)
        }
        return sessions, nil
    }

    for _, z := range zs {
        sid, _ := z.Member.(string)
        hKey := m.sessionKeyWithUser(userID, profileName, sid)
        var count int
        if data, err := m.client.Get(ctx, hKey).Result(); err == nil {
            var messages []*schema.Message
            if json.Unmarshal([]byte(data), &messages) == nil {
                count = len(messages)
            }
        }
        sessions = append(sessions, SessionInfo{
            SessionID:    sid,
            ProfileName:  profileName,
            MessageCount: count,
            LastActive:   time.Unix(int64(z.Score), 0),
        })
    }

    return sessions, nil
}

// DeleteSession 删除指定会话
func (m *Manager) DeleteSession(ctx context.Context, userID, profileName, sessionID string) error {
    key := m.sessionKeyWithUser(userID, profileName, sessionID)
    if err := m.client.Del(ctx, key).Err(); err != nil {
        return err
    }
    sKey := m.sessionsKey(userID, profileName)
    return m.client.ZRem(ctx, sKey, sessionID).Err()
}

func (m *Manager) RegisterSession(ctx context.Context, userID, profileName, sessionID string) error {
    sKey := m.sessionsKey(userID, profileName)
    now := time.Now().Unix()
    return m.client.ZAdd(ctx, sKey, redis.Z{Score: float64(now), Member: sessionID}).Err()
}

func (m *Manager) touchSession(ctx context.Context, userID, profileName, sessionID string) error {
    sKey := m.sessionsKey(userID, profileName)
    now := time.Now().Unix()
    return m.client.ZAdd(ctx, sKey, redis.Z{Score: float64(now), Member: sessionID}).Err()
}
