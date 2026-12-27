package store

import (
	"context"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

type runtimeOnlineSessionRow struct {
	UserID      uint      `gorm:"primaryKey"`
	DeviceUID   string    `gorm:"primaryKey;size:128"`
	SessionID   string    `gorm:"size:128;index"`
	DeviceName  string    `gorm:"size:128"`
	Platform    string    `gorm:"size:32"`
	NodeUID     string    `gorm:"size:128;index"`
	ClientIP    string    `gorm:"size:64"`
	ConnectedAt time.Time `gorm:"not null"`
	ExpiresAt   time.Time `gorm:"not null;index"`
}

func (runtimeOnlineSessionRow) TableName() string { return "runtime_online_sessions" }

type runtimeEphemeralCredRow struct {
	NodeUID   string    `gorm:"primaryKey;size:128"`
	SessionID string    `gorm:"primaryKey;size:128"`
	UserID    uint      `gorm:"not null;index"`
	DeviceUID string    `gorm:"size:128"`
	UUID      string    `gorm:"size:128"`
	Password  string    `gorm:"size:128"`
	ExpiresAt time.Time `gorm:"not null;index"`
}

func (runtimeEphemeralCredRow) TableName() string { return "runtime_ephemeral_credentials" }

type runtimeNodeKickRow struct {
	NodeUID   string    `gorm:"primaryKey;size:128"`
	SessionID string    `gorm:"primaryKey;size:128"`
	CreatedAt time.Time `gorm:"not null"`
}

func (runtimeNodeKickRow) TableName() string { return "runtime_node_kicks" }

// SQLiteStateStore persists active VPN sessions and ephemeral node credentials in the existing SQL DB
// so control-plane restarts never wipe live users or force node-agents to reload empty configs.
type SQLiteStateStore struct {
	db *gorm.DB
}

func NewSQLiteStateStore(db *gorm.DB) (*SQLiteStateStore, error) {
	if err := db.AutoMigrate(&runtimeOnlineSessionRow{}, &runtimeEphemeralCredRow{}, &runtimeNodeKickRow{}); err != nil {
		return nil, err
	}
	return &SQLiteStateStore{db: db}, nil
}

func (s *SQLiteStateStore) BackendName() string { return "sqlite" }

func (s *SQLiteStateStore) SetOnlineSession(_ context.Context, sess OnlineSession, ttl time.Duration) error {
	now := time.Now().UTC()
	if sess.ConnectedAt.IsZero() {
		sess.ConnectedAt = now
	}
	row := runtimeOnlineSessionRow{
		UserID:      sess.UserID,
		DeviceUID:   sess.DeviceUID,
		SessionID:   sess.SessionID,
		DeviceName:  sess.DeviceName,
		Platform:    sess.Platform,
		NodeUID:     sess.NodeUID,
		ClientIP:    sess.ClientIP,
		ConnectedAt: sess.ConnectedAt,
		ExpiresAt:   now.Add(ttl),
	}
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "user_id"}, {Name: "device_uid"}},
		UpdateAll: true,
	}).Create(&row).Error
}

func (s *SQLiteStateStore) GetUserOnlineSessions(_ context.Context, userID uint) ([]OnlineSession, error) {
	now := time.Now().UTC()
	_ = s.db.Where("user_id = ? AND expires_at <= ?", userID, now).Delete(&runtimeOnlineSessionRow{}).Error
	var rows []runtimeOnlineSessionRow
	if err := s.db.Where("user_id = ? AND expires_at > ?", userID, now).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]OnlineSession, 0, len(rows))
	for _, r := range rows {
		out = append(out, OnlineSession{
			SessionID:   r.SessionID,
			UserID:      r.UserID,
			DeviceUID:   r.DeviceUID,
			DeviceName:  r.DeviceName,
			Platform:    r.Platform,
			NodeUID:     r.NodeUID,
			ClientIP:    r.ClientIP,
			ConnectedAt: r.ConnectedAt,
			ExpiresAt:   r.ExpiresAt,
		})
	}
	return out, nil
}

func (s *SQLiteStateStore) RemoveOnlineSession(_ context.Context, userID uint, deviceUID string) (*OnlineSession, error) {
	var row runtimeOnlineSessionRow
	err := s.db.Where("user_id = ? AND device_uid = ?", userID, deviceUID).First(&row).Error
	if err == gorm.ErrRecordNotFound {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	if err := s.db.Delete(&row).Error; err != nil {
		return nil, err
	}
	return &OnlineSession{
		SessionID:   row.SessionID,
		UserID:      row.UserID,
		DeviceUID:   row.DeviceUID,
		DeviceName:  row.DeviceName,
		Platform:    row.Platform,
		NodeUID:     row.NodeUID,
		ClientIP:    row.ClientIP,
		ConnectedAt: row.ConnectedAt,
		ExpiresAt:   row.ExpiresAt,
	}, nil
}

func (s *SQLiteStateStore) ListAllOnlineSessions(_ context.Context) ([]OnlineSession, error) {
	now := time.Now().UTC()
	_ = s.db.Where("expires_at <= ?", now).Delete(&runtimeOnlineSessionRow{}).Error
	var rows []runtimeOnlineSessionRow
	if err := s.db.Where("expires_at > ?", now).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]OnlineSession, 0, len(rows))
	for _, r := range rows {
		out = append(out, OnlineSession{
			SessionID:   r.SessionID,
			UserID:      r.UserID,
			DeviceUID:   r.DeviceUID,
			DeviceName:  r.DeviceName,
			Platform:    r.Platform,
			NodeUID:     r.NodeUID,
			ClientIP:    r.ClientIP,
			ConnectedAt: r.ConnectedAt,
			ExpiresAt:   r.ExpiresAt,
		})
	}
	return out, nil
}

func (s *SQLiteStateStore) StoreEphemeralCredential(_ context.Context, cred EphemeralCredential, ttl time.Duration) error {
	row := runtimeEphemeralCredRow{
		NodeUID:   cred.NodeUID,
		SessionID: cred.SessionID,
		UserID:    cred.UserID,
		DeviceUID: cred.DeviceUID,
		UUID:      cred.UUID,
		Password:  cred.Password,
		ExpiresAt: time.Now().UTC().Add(ttl),
	}
	return s.db.Clauses(clause.OnConflict{
		Columns:   []clause.Column{{Name: "node_uid"}, {Name: "session_id"}},
		UpdateAll: true,
	}).Create(&row).Error
}

func (s *SQLiteStateStore) ListNodeActiveCredentials(_ context.Context, nodeUID string) ([]EphemeralCredential, error) {
	now := time.Now().UTC()
	_ = s.db.Where("node_uid = ? AND expires_at <= ?", nodeUID, now).Delete(&runtimeEphemeralCredRow{}).Error
	var rows []runtimeEphemeralCredRow
	if err := s.db.Where("node_uid = ? AND expires_at > ?", nodeUID, now).Find(&rows).Error; err != nil {
		return nil, err
	}
	out := make([]EphemeralCredential, 0, len(rows))
	for _, r := range rows {
		out = append(out, EphemeralCredential{
			SessionID: r.SessionID,
			UserID:    r.UserID,
			DeviceUID: r.DeviceUID,
			NodeUID:   r.NodeUID,
			UUID:      r.UUID,
			Password:  r.Password,
			ExpiresAt: r.ExpiresAt,
		})
	}
	return out, nil
}

func (s *SQLiteStateStore) RevokeCredentialBySession(_ context.Context, nodeUID, sessionID string) error {
	return s.db.Where("node_uid = ? AND session_id = ?", nodeUID, sessionID).Delete(&runtimeEphemeralCredRow{}).Error
}

func (s *SQLiteStateStore) QueueNodeKick(_ context.Context, nodeUID, sessionID string) error {
	row := runtimeNodeKickRow{
		NodeUID:   nodeUID,
		SessionID: sessionID,
		CreatedAt: time.Now().UTC(),
	}
	return s.db.Clauses(clause.OnConflict{DoNothing: true}).Create(&row).Error
}

func (s *SQLiteStateStore) PopNodeKicks(_ context.Context, nodeUID string) ([]string, error) {
	var rows []runtimeNodeKickRow
	if err := s.db.Where("node_uid = ?", nodeUID).Find(&rows).Error; err != nil {
		return nil, err
	}
	if len(rows) == 0 {
		return nil, nil
	}
	out := make([]string, 0, len(rows))
	for _, r := range rows {
		out = append(out, r.SessionID)
	}
	_ = s.db.Where("node_uid = ? AND session_id IN ?", nodeUID, out).Delete(&runtimeNodeKickRow{}).Error
	return out, nil
}
