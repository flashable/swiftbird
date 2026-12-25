package store

import (
	"context"
	"encoding/json"
	"fmt"
	"sync"
	"time"

	"github.com/redis/go-redis/v9"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
)

type OnlineSession struct {
	SessionID  string    `json:"session_id"`
	UserID     uint      `json:"user_id"`
	DeviceUID  string    `json:"device_uid"`
	DeviceName string    `json:"device_name"`
	Platform   string    `json:"platform"`
	NodeUID    string    `json:"node_uid"`
	ClientIP   string    `json:"client_ip"`
	ConnectedAt time.Time `json:"connected_at"`
	ExpiresAt  time.Time `json:"expires_at"`
}

type EphemeralCredential struct {
	SessionID string    `json:"session_id"`
	UserID    uint      `json:"user_id"`
	DeviceUID string    `json:"device_uid"`
	NodeUID   string    `json:"node_uid"`
	UUID      string    `json:"uuid"`
	Password  string    `json:"password"`
	ExpiresAt time.Time `json:"expires_at"`
}

type StateStore interface {
	BackendName() string
	SetOnlineSession(ctx context.Context, sess OnlineSession, ttl time.Duration) error
	GetUserOnlineSessions(ctx context.Context, userID uint) ([]OnlineSession, error)
	RemoveOnlineSession(ctx context.Context, userID uint, deviceUID string) (*OnlineSession, error)
	ListAllOnlineSessions(ctx context.Context) ([]OnlineSession, error)

	StoreEphemeralCredential(ctx context.Context, cred EphemeralCredential, ttl time.Duration) error
	ListNodeActiveCredentials(ctx context.Context, nodeUID string) ([]EphemeralCredential, error)
	RevokeCredentialBySession(ctx context.Context, nodeUID, sessionID string) error

	QueueNodeKick(ctx context.Context, nodeUID, sessionID string) error
	PopNodeKicks(ctx context.Context, nodeUID string) ([]string, error)
}

func NewStateStore(cfg *config.Config) (StateStore, error) {
	if cfg.RedisAddr == "" {
		return NewMemoryStateStore(), nil
	}
	rdb := redis.NewClient(&redis.Options{
		Addr:     cfg.RedisAddr,
		Password: cfg.RedisPassword,
		DB:       cfg.RedisDB,
	})
	ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
	defer cancel()
	if err := rdb.Ping(ctx).Err(); err != nil {
		if cfg.AppEnv == "production" {
			return nil, fmt.Errorf("connect redis %s: %w", cfg.RedisAddr, err)
		}
		// Fallback to in-memory store in non-production when Redis isn't running locally
		return NewMemoryStateStore(), nil
	}
	return &RedisStateStore{rdb: rdb}, nil
}

// ==========================================
// RedisStateStore (Production)
// ==========================================

type RedisStateStore struct {
	rdb *redis.Client
}

func (r *RedisStateStore) BackendName() string { return "redis" }

func (r *RedisStateStore) userSessionsKey(userID uint) string {
	return fmt.Sprintf("sb:online:user:%d", userID)
}

func (r *RedisStateStore) nodeCredsKey(nodeUID string) string {
	return fmt.Sprintf("sb:creds:node:%s", nodeUID)
}

func (r *RedisStateStore) nodeKicksKey(nodeUID string) string {
	return fmt.Sprintf("sb:kicks:node:%s", nodeUID)
}

func (r *RedisStateStore) SetOnlineSession(ctx context.Context, sess OnlineSession, ttl time.Duration) error {
	now := time.Now().UTC()
	if sess.ConnectedAt.IsZero() {
		sess.ConnectedAt = now
	}
	sess.ExpiresAt = now.Add(ttl)
	b, err := json.Marshal(sess)
	if err != nil {
		return err
	}
	pipe := r.rdb.Pipeline()
	pipe.HSet(ctx, r.userSessionsKey(sess.UserID), sess.DeviceUID, b)
	pipe.Expire(ctx, r.userSessionsKey(sess.UserID), ttl+5*time.Minute)
	pipe.SAdd(ctx, "sb:online:users", sess.UserID)
	_, err = pipe.Exec(ctx)
	return err
}

func (r *RedisStateStore) GetUserOnlineSessions(ctx context.Context, userID uint) ([]OnlineSession, error) {
	raw, err := r.rdb.HGetAll(ctx, r.userSessionsKey(userID)).Result()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := make([]OnlineSession, 0, len(raw))
	var expired []string
	for devUID, v := range raw {
		var s OnlineSession
		if err := json.Unmarshal([]byte(v), &s); err != nil {
			expired = append(expired, devUID)
			continue
		}
		if now.After(s.ExpiresAt) {
			expired = append(expired, devUID)
			continue
		}
		out = append(out, s)
	}
	if len(expired) > 0 {
		_ = r.rdb.HDel(ctx, r.userSessionsKey(userID), expired...).Err()
	}
	return out, nil
}

func (r *RedisStateStore) RemoveOnlineSession(ctx context.Context, userID uint, deviceUID string) (*OnlineSession, error) {
	key := r.userSessionsKey(userID)
	val, err := r.rdb.HGet(ctx, key, deviceUID).Result()
	if err == redis.Nil {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	var s OnlineSession
	_ = json.Unmarshal([]byte(val), &s)
	if err := r.rdb.HDel(ctx, key, deviceUID).Err(); err != nil {
		return nil, err
	}
	return &s, nil
}

func (r *RedisStateStore) ListAllOnlineSessions(ctx context.Context) ([]OnlineSession, error) {
	uids, err := r.rdb.SMembers(ctx, "sb:online:users").Result()
	if err != nil {
		return nil, err
	}
	out := make([]OnlineSession, 0)
	for _, rawUID := range uids {
		var uid uint
		if _, err := fmt.Sscanf(rawUID, "%d", &uid); err != nil {
			continue
		}
		list, err := r.GetUserOnlineSessions(ctx, uid)
		if err != nil {
			continue
		}
		if len(list) == 0 {
			_ = r.rdb.SRem(ctx, "sb:online:users", rawUID).Err()
			continue
		}
		out = append(out, list...)
	}
	return out, nil
}

func (r *RedisStateStore) StoreEphemeralCredential(ctx context.Context, cred EphemeralCredential, ttl time.Duration) error {
	cred.ExpiresAt = time.Now().UTC().Add(ttl)
	b, err := json.Marshal(cred)
	if err != nil {
		return err
	}
	pipe := r.rdb.Pipeline()
	pipe.HSet(ctx, r.nodeCredsKey(cred.NodeUID), cred.SessionID, b)
	pipe.Expire(ctx, r.nodeCredsKey(cred.NodeUID), ttl+10*time.Minute)
	_, err = pipe.Exec(ctx)
	return err
}

func (r *RedisStateStore) ListNodeActiveCredentials(ctx context.Context, nodeUID string) ([]EphemeralCredential, error) {
	raw, err := r.rdb.HGetAll(ctx, r.nodeCredsKey(nodeUID)).Result()
	if err != nil {
		return nil, err
	}
	now := time.Now().UTC()
	out := make([]EphemeralCredential, 0, len(raw))
	var expired []string
	for sid, v := range raw {
		var c EphemeralCredential
		if err := json.Unmarshal([]byte(v), &c); err != nil || now.After(c.ExpiresAt) {
			expired = append(expired, sid)
			continue
		}
		out = append(out, c)
	}
	if len(expired) > 0 {
		_ = r.rdb.HDel(ctx, r.nodeCredsKey(nodeUID), expired...).Err()
	}
	return out, nil
}

func (r *RedisStateStore) RevokeCredentialBySession(ctx context.Context, nodeUID, sessionID string) error {
	return r.rdb.HDel(ctx, r.nodeCredsKey(nodeUID), sessionID).Err()
}

func (r *RedisStateStore) QueueNodeKick(ctx context.Context, nodeUID, sessionID string) error {
	return r.rdb.SAdd(ctx, r.nodeKicksKey(nodeUID), sessionID).Err()
}

func (r *RedisStateStore) PopNodeKicks(ctx context.Context, nodeUID string) ([]string, error) {
	key := r.nodeKicksKey(nodeUID)
	kicks, err := r.rdb.SMembers(ctx, key).Result()
	if err != nil {
		return nil, err
	}
	if len(kicks) > 0 {
		_ = r.rdb.Del(ctx, key).Err()
	}
	return kicks, nil
}

// ==========================================
// MemoryStateStore (Zero-Docker Local Dev)
// ==========================================

type MemoryStateStore struct {
	mu       sync.RWMutex
	sessions map[uint]map[string]OnlineSession
	creds    map[string]map[string]EphemeralCredential
	kicks    map[string]map[string]struct{}
}

func NewMemoryStateStore() *MemoryStateStore {
	return &MemoryStateStore{
		sessions: make(map[uint]map[string]OnlineSession),
		creds:    make(map[string]map[string]EphemeralCredential),
		kicks:    make(map[string]map[string]struct{}),
	}
}

func (m *MemoryStateStore) BackendName() string { return "memory" }

func (m *MemoryStateStore) SetOnlineSession(_ context.Context, sess OnlineSession, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	if sess.ConnectedAt.IsZero() {
		sess.ConnectedAt = now
	}
	sess.ExpiresAt = now.Add(ttl)
	if m.sessions[sess.UserID] == nil {
		m.sessions[sess.UserID] = make(map[string]OnlineSession)
	}
	m.sessions[sess.UserID][sess.DeviceUID] = sess
	return nil
}

func (m *MemoryStateStore) GetUserOnlineSessions(_ context.Context, userID uint) ([]OnlineSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	devMap := m.sessions[userID]
	out := make([]OnlineSession, 0, len(devMap))
	for devUID, s := range devMap {
		if now.After(s.ExpiresAt) {
			delete(devMap, devUID)
			continue
		}
		out = append(out, s)
	}
	return out, nil
}

func (m *MemoryStateStore) RemoveOnlineSession(_ context.Context, userID uint, deviceUID string) (*OnlineSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	devMap := m.sessions[userID]
	if devMap == nil {
		return nil, nil
	}
	sess, ok := devMap[deviceUID]
	if !ok {
		return nil, nil
	}
	delete(devMap, deviceUID)
	return &sess, nil
}

func (m *MemoryStateStore) ListAllOnlineSessions(_ context.Context) ([]OnlineSession, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	out := make([]OnlineSession, 0)
	for uid, devMap := range m.sessions {
		for devUID, s := range devMap {
			if now.After(s.ExpiresAt) {
				delete(devMap, devUID)
				continue
			}
			out = append(out, s)
		}
		if len(devMap) == 0 {
			delete(m.sessions, uid)
		}
	}
	return out, nil
}

func (m *MemoryStateStore) StoreEphemeralCredential(_ context.Context, cred EphemeralCredential, ttl time.Duration) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	cred.ExpiresAt = time.Now().UTC().Add(ttl)
	if m.creds[cred.NodeUID] == nil {
		m.creds[cred.NodeUID] = make(map[string]EphemeralCredential)
	}
	m.creds[cred.NodeUID][cred.SessionID] = cred
	return nil
}

func (m *MemoryStateStore) ListNodeActiveCredentials(_ context.Context, nodeUID string) ([]EphemeralCredential, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	now := time.Now().UTC()
	cmap := m.creds[nodeUID]
	out := make([]EphemeralCredential, 0, len(cmap))
	for sid, c := range cmap {
		if now.After(c.ExpiresAt) {
			delete(cmap, sid)
			continue
		}
		out = append(out, c)
	}
	return out, nil
}

func (m *MemoryStateStore) RevokeCredentialBySession(_ context.Context, nodeUID, sessionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if cmap := m.creds[nodeUID]; cmap != nil {
		delete(cmap, sessionID)
	}
	return nil
}

func (m *MemoryStateStore) QueueNodeKick(_ context.Context, nodeUID, sessionID string) error {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.kicks[nodeUID] == nil {
		m.kicks[nodeUID] = make(map[string]struct{})
	}
	m.kicks[nodeUID][sessionID] = struct{}{}
	return nil
}

func (m *MemoryStateStore) PopNodeKicks(_ context.Context, nodeUID string) ([]string, error) {
	m.mu.Lock()
	defer m.mu.Unlock()
	kmap := m.kicks[nodeUID]
	if len(kmap) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(kmap))
	for sid := range kmap {
		out = append(out, sid)
	}
	delete(m.kicks, nodeUID)
	return out, nil
}
