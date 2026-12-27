package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"strings"
	"time"

	"github.com/golang-jwt/jwt/v5"
	"github.com/google/uuid"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

type AuthClaims struct {
	UserID    uint   `json:"uid"`
	Role      string `json:"role"`
	DeviceUID string `json:"duid,omitempty"`
	SessionID string `json:"sid,omitempty"`
	jwt.RegisteredClaims
}

type AuthService struct {
	db    *gorm.DB
	cfg   *config.Config
	state store.StateStore
}

func NewAuthService(db *gorm.DB, cfg *config.Config) *AuthService {
	return &AuthService{db: db, cfg: cfg}
}

func (s *AuthService) SetStateStore(st store.StateStore) {
	s.state = st
}

func (s *AuthService) IssueToken(user *model.User) (string, error) {
	return s.IssueDeviceToken(user, "", "")
}

func (s *AuthService) IssueDeviceToken(user *model.User, deviceUID, sessionID string) (string, error) {
	now := time.Now().UTC()
	claims := AuthClaims{
		UserID:    user.ID,
		Role:      user.Role,
		DeviceUID: deviceUID,
		SessionID: sessionID,
		RegisteredClaims: jwt.RegisteredClaims{
			Issuer:    "swiftbird-control-plane",
			Subject:   fmt.Sprintf("%d", user.ID),
			IssuedAt:  jwt.NewNumericDate(now),
			ExpiresAt: jwt.NewNumericDate(now.Add(7 * 24 * time.Hour)),
		},
	}
	tok := jwt.NewWithClaims(jwt.SigningMethodHS256, claims)
	return tok.SignedString([]byte(s.cfg.JWTSecret))
}

func (s *AuthService) ValidateSessionToken(userID uint, deviceUID, sessionID string) bool {
	if sessionID == "" || deviceUID == "" {
		return true
	}
	var dev model.UserDevice
	if err := s.db.Where("user_id = ? AND device_uid = ?", userID, deviceUID).First(&dev).Error; err != nil {
		return false
	}
	return !dev.Revoked && dev.AuthTokenID != "" && dev.AuthTokenID == sessionID
}

func (s *AuthService) RevokeAllUserSessions(ctx context.Context, userID uint) {
	_ = s.db.Model(&model.UserDevice{}).
		Where("user_id = ?", userID).
		Updates(map[string]any{"revoked": true, "auth_token_id": ""}).Error
	if s.state != nil {
		sessions, err := s.state.GetUserOnlineSessions(ctx, userID)
		if err == nil {
			for _, sess := range sessions {
				_, _ = s.state.RemoveOnlineSession(ctx, userID, sess.DeviceUID)
				_ = s.state.RevokeCredentialBySession(ctx, sess.NodeUID, sess.SessionID)
				_ = s.state.QueueNodeKick(ctx, sess.NodeUID, sess.SessionID)
			}
		}
	}
}

func (s *AuthService) ParseToken(tokenStr string) (*AuthClaims, error) {
	tok, err := jwt.ParseWithClaims(tokenStr, &AuthClaims{}, func(token *jwt.Token) (any, error) {
		if _, ok := token.Method.(*jwt.SigningMethodHMAC); !ok {
			return nil, errors.New("unexpected signing method")
		}
		return []byte(s.cfg.JWTSecret), nil
	})
	if err != nil {
		return nil, err
	}
	claims, ok := tok.Claims.(*AuthClaims)
	if !ok || !tok.Valid {
		return nil, errors.New("invalid token")
	}
	return claims, nil
}

func (s *AuthService) GuestAuth(deviceUID, platform, deviceName, appVersion, inviteCode, clientIP string) (*model.User, string, bool, error) {
	deviceUID = strings.TrimSpace(deviceUID)
	if len(deviceUID) < 6 {
		return nil, "", false, errors.New("设备标识无效")
	}

	var user model.User
	isNew := false
	err := s.db.Preload("Subscription").Where("guest_device_id = ?", deviceUID).First(&user).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		isNew = true
		var referrerID *uint
		if ref := s.findReferrerByCode(inviteCode); ref != nil {
			referrerID = &ref.ID
		}

		err = s.db.Transaction(func(tx *gorm.DB) error {
			devCopy := deviceUID
			user = model.User{
				GuestDeviceID: &devCopy,
				InviteCode:    generateInviteCode(),
				ReferrerID:    referrerID,
				Role:          "user",
				Status:        "active",
			}
			if err := tx.Create(&user).Error; err != nil {
				return err
			}

			if !s.deviceHasPriorRecord(tx, deviceUID) {
				now := time.Now().UTC()
				sub := model.Subscription{
					UserID:            user.ID,
					PlanName:          "新设备体验版",
					MaxDevices:        s.cfg.GuestTrialMaxDevices,
					TrafficQuotaBytes: int64(s.cfg.GuestTrialTrafficGB) * 1024 * 1024 * 1024,
					TrafficUsedBytes:  0,
					ExpireAt:          now.Add(time.Duration(s.cfg.GuestTrialHours) * time.Hour),
					TrafficResetAt:    now.Add(30 * 24 * time.Hour),
					Status:            "trial",
				}
				if err := tx.Create(&sub).Error; err != nil {
					return err
				}
				user.Subscription = &sub
			}
			return nil
		})
		if err != nil {
			return nil, "", false, err
		}
	} else if err != nil {
		return nil, "", false, err
	}

	if user.Status != "active" {
		return nil, "", false, errors.New("该账号已被停用")
	}

	sid := s.upsertDeviceWithLimit(&user, deviceUID, platform, deviceName, appVersion, clientIP)

	token, err := s.IssueDeviceToken(&user, deviceUID, sid)
	if err != nil {
		return nil, "", false, err
	}
	return &user, token, isNew, nil
}

func (s *AuthService) RegisterEmail(email, password, inviteCode, deviceUID, platform, deviceName, clientIP string) (*model.User, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	deviceUID = strings.TrimSpace(deviceUID)
	if !isValidEmail(email) || len(password) < 6 {
		return nil, "", errors.New("请输入有效邮箱且密码至少 6 位")
	}
	var existing model.User
	if err := s.db.Where("email = ?", email).First(&existing).Error; err == nil {
		return nil, "", errors.New("该邮箱已注册，请直接登录")
	}

	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, "", err
	}
	var referrerID *uint
	if ref := s.findReferrerByCode(inviteCode); ref != nil {
		referrerID = &ref.ID
	}

	var user model.User
	err = s.db.Transaction(func(tx *gorm.DB) error {
		emailCopy := email
		user = model.User{
			Email:        &emailCopy,
			PasswordHash: string(hash),
			InviteCode:   generateInviteCode(),
			ReferrerID:   referrerID,
			Role:         "user",
			Status:       "active",
		}
		if err := tx.Create(&user).Error; err != nil {
			return err
		}
		if !s.deviceHasPriorRecord(tx, deviceUID) {
			now := time.Now().UTC()
			sub := model.Subscription{
				UserID:            user.ID,
				PlanName:          "新用户体验版",
				MaxDevices:        s.cfg.GuestTrialMaxDevices,
				TrafficQuotaBytes: int64(s.cfg.GuestTrialTrafficGB) * 1024 * 1024 * 1024,
				ExpireAt:          now.Add(time.Duration(s.cfg.GuestTrialHours) * time.Hour),
				TrafficResetAt:    now.Add(30 * 24 * time.Hour),
				Status:            "trial",
			}
			if err := tx.Create(&sub).Error; err != nil {
				return err
			}
			user.Subscription = &sub
		}
		return nil
	})
	if err != nil {
		return nil, "", err
	}

	var sid string
	if deviceUID != "" {
		sid = s.upsertDeviceWithLimit(&user, deviceUID, platform, deviceName, "", clientIP)
	}
	token, err := s.IssueDeviceToken(&user, deviceUID, sid)
	return &user, token, err
}

func (s *AuthService) BindEmail(userID uint, email, password, inviteCode string) (*model.User, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	if !isValidEmail(email) || len(password) < 6 {
		return nil, errors.New("请输入有效邮箱且密码至少 6 位")
	}
	var conflict model.User
	if err := s.db.Where("email = ? AND id <> ?", email, userID).First(&conflict).Error; err == nil {
		return nil, errors.New("该邮箱已被其他账号使用")
	}
	var user model.User
	if err := s.db.Preload("Subscription").First(&user, userID).Error; err != nil {
		return nil, err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(password), bcrypt.DefaultCost)
	if err != nil {
		return nil, err
	}
	emailCopy := email
	user.Email = &emailCopy
	user.GuestDeviceID = nil
	user.PasswordHash = string(hash)
	if user.ReferrerID == nil && inviteCode != "" {
		if ref := s.findReferrerByCode(inviteCode); ref != nil && ref.ID != user.ID {
			user.ReferrerID = &ref.ID
		}
	}
	if err := s.db.Save(&user).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *AuthService) LoginEmail(email, password, deviceUID, platform, deviceName, clientIP string) (*model.User, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	var user model.User
	if err := s.db.Preload("Subscription").Where("email = ?", email).First(&user).Error; err != nil {
		return nil, "", errors.New("邮箱或密码错误")
	}
	if user.Status != "active" {
		return nil, "", errors.New("该账号已被停用")
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(password)); err != nil {
		return nil, "", errors.New("邮箱或密码错误")
	}
	var sid string
	if deviceUID != "" {
		sid = s.upsertDeviceWithLimit(&user, deviceUID, platform, deviceName, "", clientIP)
	}
	token, err := s.IssueDeviceToken(&user, deviceUID, sid)
	return &user, token, err
}

func (s *AuthService) ResetPasswordByEmail(ctx context.Context, email, code, newPassword string, mailSvc *MailService) error {
	email = strings.ToLower(strings.TrimSpace(email))
	if !isValidEmail(email) {
		return errors.New("请输入有效的邮箱地址")
	}
	if len(newPassword) < 6 {
		return errors.New("新密码长度至少为 6 位")
	}
	if mailSvc == nil || !mailSvc.IsPasswordResetEnabled() {
		return errors.New("邮件服务尚未验证就绪，请联系客服重置密码")
	}
	var user model.User
	if err := s.db.Where("email = ?", email).First(&user).Error; err != nil {
		return errors.New("该邮箱尚未注册")
	}
	if user.Status != "active" {
		return errors.New("该账号已被停用")
	}
	if err := mailSvc.VerifyPasswordResetCode(email, code); err != nil {
		return err
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(newPassword), bcrypt.DefaultCost)
	if err != nil {
		return err
	}
	if err := s.db.Model(&user).Update("password_hash", string(hash)).Error; err != nil {
		return err
	}
	s.RevokeAllUserSessions(ctx, user.ID)
	return nil
}

func (s *AuthService) deviceHasPriorRecord(tx *gorm.DB, deviceUID string) bool {
	if deviceUID == "" {
		return false
	}
	var count int64
	_ = tx.Model(&model.UserDevice{}).Where("device_uid = ?", deviceUID).Count(&count).Error
	return count > 0
}

func isValidEmail(email string) bool {
	if email == "" || strings.ContainsAny(email, " \t\r\n") {
		return false
	}
	at := strings.IndexByte(email, '@')
	if at <= 0 || at != strings.LastIndexByte(email, '@') || at == len(email)-1 {
		return false
	}
	domain := email[at+1:]
	dot := strings.IndexByte(domain, '.')
	return dot > 0 && dot < len(domain)-1
}

func (s *AuthService) GetUserWithSubscription(userID uint) (*model.User, error) {
	var user model.User
	if err := s.db.Preload("Subscription").First(&user, userID).Error; err != nil {
		return nil, err
	}
	return &user, nil
}

func (s *AuthService) upsertDeviceWithLimit(user *model.User, deviceUID, platform, deviceName, appVersion, ip string) string {
	if deviceUID == "" || user == nil {
		return ""
	}
	if platform == "" {
		platform = "windows"
	}
	if deviceName == "" {
		deviceName = strings.ToUpper(platform) + "-Device"
	}
	now := time.Now().UTC()
	tokenID := uuid.NewString()
	var dev model.UserDevice
	err := s.db.Where("device_uid = ?", deviceUID).First(&dev).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		_ = s.db.Create(&model.UserDevice{
			UserID:       user.ID,
			DeviceUID:    deviceUID,
			Platform:     platform,
			DeviceName:   deviceName,
			AppVersion:   appVersion,
			LastIP:       ip,
			LastActiveAt: now,
			LoginAt:      now,
			AuthTokenID:  tokenID,
			Revoked:      false,
		}).Error
	} else {
		dev.UserID = user.ID
		dev.Platform = platform
		dev.DeviceName = deviceName
		if appVersion != "" {
			dev.AppVersion = appVersion
		}
		dev.LastIP = ip
		dev.LastActiveAt = now
		dev.LoginAt = now
		dev.AuthTokenID = tokenID
		dev.Revoked = false
		_ = s.db.Save(&dev).Error
	}

	// Dedup superseded records for the same physical device (e.g. macOS/Windows reinstall creating a new device_uid).
	// Login itself no longer evicts other devices; concurrent device caps are enforced when connecting VPN tunnels.
	if user.Role == "user" && deviceName != "" {
		var sameMachine []model.UserDevice
		q := s.db.Where("user_id = ? AND device_uid <> ? AND platform = ? AND device_name = ? AND revoked = ?",
			user.ID, deviceUID, platform, deviceName, false)
		// For mobile platforms, identical model names can belong to different devices; also require matching last IP.
		if platform != "macos" && platform != "windows" {
			if ip == "" {
				q = q.Where("1 = 0")
			} else {
				q = q.Where("last_ip = ?", ip)
			}
		}
		_ = q.Find(&sameMachine).Error
		if len(sameMachine) > 0 {
			ctx := context.Background()
			for _, dup := range sameMachine {
				_ = s.db.Model(&model.UserDevice{}).Where("id = ?", dup.ID).
					Updates(map[string]any{"revoked": true, "auth_token_id": ""}).Error
				if s.state != nil {
					if removed, err := s.state.RemoveOnlineSession(ctx, user.ID, dup.DeviceUID); err == nil && removed != nil {
						_ = s.state.RevokeCredentialBySession(ctx, removed.NodeUID, removed.SessionID)
						_ = s.state.QueueNodeKick(ctx, removed.NodeUID, removed.SessionID)
					}
				}
			}
		}
	}

	return tokenID
}

func (s *AuthService) findReferrerByCode(code string) *model.User {
	code = strings.TrimSpace(code)
	if code == "" {
		return nil
	}
	var user model.User
	if err := s.db.Where("invite_code = ?", code).First(&user).Error; err == nil {
		return &user
	}
	var agent model.AgentProfile
	if err := s.db.Where("channel_code = ?", code).First(&agent).Error; err == nil {
		if err := s.db.First(&user, agent.UserID).Error; err == nil {
			return &user
		}
	}
	return nil
}

func generateInviteCode() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return "SB" + strings.ToUpper(hex.EncodeToString(b))
}

func generateRandomPassword() string {
	b := make([]byte, 18)
	_, _ = rand.Read(b)
	return hex.EncodeToString(b)
}

// UnifiedEmailAuth merges bind-email, login, and register into a single entry point:
//   - Existing email -> login (verifies password or email OTP).
//   - New email + current guest user -> bind & upgrade current guest (preserves subscription).
//   - New email + anonymous/non-guest -> register new email user.
//
// Returns (user, token, action ["login"|"bound"|"registered"], error).
func (s *AuthService) UnifiedEmailAuth(
	currentUserID uint,
	email, mode, password, code, inviteCode, deviceUID, platform, deviceName, clientIP string,
	mailSvc *MailService,
) (*model.User, string, string, error) {
	email = strings.ToLower(strings.TrimSpace(email))
	mode = strings.ToLower(strings.TrimSpace(mode))
	if mode == "" {
		mode = "password"
	}
	if mode != "password" && mode != "code" {
		return nil, "", "", errors.New("不支持的验证方式")
	}
	if !isValidEmail(email) {
		return nil, "", "", errors.New("请输入有效的邮箱地址")
	}

	if mode == "code" {
		if mailSvc == nil || !mailSvc.settings.IsEmailCodeEnabled() {
			return nil, "", "", errors.New("当前未开启邮箱验证码功能，请使用密码登录")
		}
		if err := mailSvc.VerifyCode(email, code); err != nil {
			return nil, "", "", err
		}
		if strings.TrimSpace(password) == "" {
			password = generateRandomPassword()
		}
	} else {
		if len(password) < 6 {
			return nil, "", "", errors.New("请输入有效邮箱且密码至少 6 位")
		}
	}

	var existing model.User
	err := s.db.Preload("Subscription").Where("email = ?", email).First(&existing).Error
	if err == nil {
		if existing.Status != "active" {
			return nil, "", "", errors.New("该账号已被停用")
		}
		if mode == "password" {
			if err := bcrypt.CompareHashAndPassword([]byte(existing.PasswordHash), []byte(password)); err != nil {
				return nil, "", "", errors.New("邮箱或密码错误")
			}
		}
		var sid string
		if deviceUID != "" {
			sid = s.upsertDeviceWithLimit(&existing, deviceUID, platform, deviceName, "", clientIP)
		}
		tok, err := s.IssueDeviceToken(&existing, deviceUID, sid)
		return &existing, tok, "login", err
	}
	if !errors.Is(err, gorm.ErrRecordNotFound) {
		return nil, "", "", err
	}

	// Email does not exist yet: upgrade current guest if caller holds a guest session
	if currentUserID > 0 {
		var cur model.User
		if err := s.db.First(&cur, currentUserID).Error; err == nil && (cur.Email == nil || *cur.Email == "") {
			bound, err := s.BindEmail(cur.ID, email, password, inviteCode)
			if err != nil {
				return nil, "", "", err
			}
			var sid string
			if deviceUID != "" {
				sid = s.upsertDeviceWithLimit(bound, deviceUID, platform, deviceName, "", clientIP)
			}
			tok, err := s.IssueDeviceToken(bound, deviceUID, sid)
			return bound, tok, "bound", err
		}
	}

	// Otherwise create a fresh account (device trial deduplication still applies inside RegisterEmail)
	regUser, tok, err := s.RegisterEmail(email, password, inviteCode, deviceUID, platform, deviceName, clientIP)
	if err != nil {
		return nil, "", "", err
	}
	return regUser, tok, "registered", nil
}
