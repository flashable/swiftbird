package service

import (
	"bytes"
	"context"
	"crypto/rand"
	"crypto/sha256"
	"crypto/subtle"
	"crypto/tls"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"mime"
	"net"
	"net/http"
	"net/smtp"
	"strings"
	"time"

	"gorm.io/gorm"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
)

type MailSenderFunc func(ctx context.Context, cfg SMTPConfig, to, subject, htmlBody string) error

type MailService struct {
	db       *gorm.DB
	settings *SettingsService
	sender   MailSenderFunc
}

func NewMailService(db *gorm.DB, settings *SettingsService) *MailService {
	ms := &MailService{db: db, settings: settings}
	ms.sender = defaultSendMail
	return ms
}

// SetSender overrides the underlying mail transport (used in tests).
func (m *MailService) SetSender(fn MailSenderFunc) {
	if fn != nil {
		m.sender = fn
	}
}

func (m *MailService) SendTestEmail(ctx context.Context, toEmail string) error {
	toEmail = strings.TrimSpace(strings.ToLower(toEmail))
	if !isValidEmail(toEmail) {
		return errors.New("请输入有效的测试收件邮箱")
	}
	cfg := m.settings.GetSMTPConfig(true)
	if err := validateSMTPConfigForSend(cfg); err != nil {
		return err
	}
	subject := "【飞羽加速】SMTP 发信测试成功"
	body := fmt.Sprintf(`<div style="font-family:sans-serif;line-height:1.7;color:#1f2937">
<h3>飞羽加速发信测试</h3>
<p>这是一封来自管理后台的测试邮件。如果您收到此邮件，说明当前发信配置（<code>%s</code>）已连通。</p>
<p style="color:#6b7280;font-size:12px">发送时间 (UTC)：%s</p>
</div>`, cfg.Provider, time.Now().UTC().Format(time.RFC3339))

	if err := m.sender(ctx, cfg, toEmail, subject, body); err != nil {
		_ = m.settings.MarkSMTPVerified(false)
		return fmt.Errorf("发信失败：%w", err)
	}
	return m.settings.MarkSMTPVerified(true)
}

func (m *MailService) SendVerificationCode(ctx context.Context, email, clientIP string) (int, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if !isValidEmail(email) {
		return 0, errors.New("请输入有效的邮箱地址")
	}
	if !m.settings.IsEmailCodeEnabled() {
		return 0, errors.New("当前未开启邮箱验证码功能，请使用密码登录")
	}

	now := time.Now().UTC()

	// 1. Per-email 60s cooldown
	var latest model.EmailVerificationCode
	if err := m.db.Where("email = ?", email).Order("id desc").First(&latest).Error; err == nil {
		if elapsed := now.Sub(latest.CreatedAt); elapsed < 60*time.Second {
			wait := int((60*time.Second - elapsed).Seconds())
			if wait < 1 {
				wait = 1
			}
			return wait, fmt.Errorf("发送过于频繁，请 %d 秒后重试", wait)
		}
	}

	// 2. Per-IP hourly rate limit (max 20/hour)
	if clientIP != "" {
		var ipCount int64
		_ = m.db.Model(&model.EmailVerificationCode{}).
			Where("client_ip = ? AND created_at > ?", clientIP, now.Add(-1*time.Hour)).
			Count(&ipCount).Error
		if ipCount >= 20 {
			return 60, errors.New("当前网络请求验证码次数过多，请稍后再试")
		}
	}

	code, err := generateNumericCode(6)
	if err != nil {
		return 0, errors.New("生成验证码失败，请重试")
	}

	cfg := m.settings.GetSMTPConfig(true)
	if err := validateSMTPConfigForSend(cfg); err != nil {
		return 0, errors.New("邮件服务未就绪，请改用密码登录")
	}

	subject := fmt.Sprintf("【飞羽加速】验证码：%s", code)
	body := fmt.Sprintf(`<div style="font-family:sans-serif;line-height:1.8;color:#111827">
<p>您好，您的飞羽加速邮箱验证码为：</p>
<p style="font-size:28px;font-weight:700;letter-spacing:6px;color:#0284c7;margin:16px 0">%s</p>
<p>验证码 <strong>10 分钟</strong>内有效，请勿泄露给他人。如非本人操作请忽略本邮件。</p>
</div>`, code)

	if err := m.sender(ctx, cfg, email, subject, body); err != nil {
		return 0, errors.New("验证码发送失败，请稍后重试或改用密码登录")
	}

	// Invalidate older unused codes for this email
	_ = m.db.Model(&model.EmailVerificationCode{}).
		Where("email = ? AND used = ?", email, false).
		Update("used", true).Error

	rec := model.EmailVerificationCode{
		Email:     email,
		CodeHash:  hashOTP(email, code),
		ClientIP:  clientIP,
		Attempts:  0,
		Used:      false,
		ExpiresAt: now.Add(10 * time.Minute),
		CreatedAt: now,
	}
	if err := m.db.Create(&rec).Error; err != nil {
		return 0, err
	}
	return 60, nil
}

func (m *MailService) VerifyCode(email, code string) error {
	email = strings.TrimSpace(strings.ToLower(email))
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return errors.New("请输入 6 位数字验证码")
	}
	var rec model.EmailVerificationCode
	if err := m.db.Where("email = ? AND used = ?", email, false).Order("id desc").First(&rec).Error; err != nil {
		return errors.New("验证码无效或已失效，请重新获取")
	}
	if time.Now().UTC().After(rec.ExpiresAt) {
		_ = m.db.Model(&rec).Update("used", true).Error
		return errors.New("验证码已过期，请重新获取")
	}
	expected := hashOTP(email, code)
	if subtle.ConstantTimeCompare([]byte(expected), []byte(rec.CodeHash)) != 1 {
		rec.Attempts++
		if rec.Attempts >= 5 {
			rec.Used = true
		}
		_ = m.db.Save(&rec).Error
		if rec.Used {
			return errors.New("验证码错误次数过多，请重新获取")
		}
		return errors.New("验证码不正确")
	}
	rec.Used = true
	return m.db.Save(&rec).Error
}

func (m *MailService) IsPasswordResetEnabled() bool {
	return m.settings.GetSMTPConfig(true).Verified
}

func (m *MailService) SendPasswordResetCode(ctx context.Context, email, clientIP string) (int, error) {
	email = strings.TrimSpace(strings.ToLower(email))
	if !isValidEmail(email) {
		return 0, errors.New("请输入有效的邮箱地址")
	}
	if !m.IsPasswordResetEnabled() {
		return 0, errors.New("邮件服务尚未验证就绪，请联系客服重置密码")
	}

	var user model.User
	if err := m.db.Where("email = ?", email).First(&user).Error; err != nil {
		return 0, errors.New("该邮箱尚未注册")
	}
	if user.Status != "active" {
		return 0, errors.New("该账号已被停用")
	}

	now := time.Now().UTC()
	var latest model.EmailVerificationCode
	if err := m.db.Where("email = ?", email).Order("id desc").First(&latest).Error; err == nil {
		if elapsed := now.Sub(latest.CreatedAt); elapsed < 60*time.Second {
			wait := int((60*time.Second - elapsed).Seconds())
			if wait < 1 {
				wait = 1
			}
			return wait, fmt.Errorf("发送过于频繁，请 %d 秒后重试", wait)
		}
	}

	if clientIP != "" {
		var ipCount int64
		_ = m.db.Model(&model.EmailVerificationCode{}).
			Where("client_ip = ? AND created_at > ?", clientIP, now.Add(-1*time.Hour)).
			Count(&ipCount).Error
		if ipCount >= 20 {
			return 60, errors.New("当前网络请求验证码次数过多，请稍后再试")
		}
	}

	code, err := generateNumericCode(6)
	if err != nil {
		return 0, errors.New("生成验证码失败，请重试")
	}

	cfg := m.settings.GetSMTPConfig(true)
	if err := validateSMTPConfigForSend(cfg); err != nil {
		return 0, errors.New("邮件服务未就绪，请稍后再试")
	}

	subject := fmt.Sprintf("【飞羽加速】找回密码验证码：%s", code)
	body := fmt.Sprintf(`<div style="font-family:sans-serif;line-height:1.8;color:#111827">
<p>您好，您正在申请重置飞羽加速账号密码，验证码为：</p>
<p style="font-size:28px;font-weight:700;letter-spacing:6px;color:#0284c7;margin:16px 0">%s</p>
<p>验证码 <strong>10 分钟</strong>内有效，请勿泄露给他人。如非本人操作请忽略本邮件。</p>
</div>`, code)

	if err := m.sender(ctx, cfg, email, subject, body); err != nil {
		return 0, errors.New("验证码发送失败，请稍后重试")
	}

	_ = m.db.Model(&model.EmailVerificationCode{}).
		Where("email = ? AND used = ?", email, false).
		Update("used", true).Error

	rec := model.EmailVerificationCode{
		Email:     email,
		CodeHash:  hashOTP("reset:"+email, code),
		ClientIP:  clientIP,
		Attempts:  0,
		Used:      false,
		ExpiresAt: now.Add(10 * time.Minute),
		CreatedAt: now,
	}
	if err := m.db.Create(&rec).Error; err != nil {
		return 0, err
	}
	return 60, nil
}

func (m *MailService) VerifyPasswordResetCode(email, code string) error {
	email = strings.TrimSpace(strings.ToLower(email))
	code = strings.TrimSpace(code)
	if len(code) != 6 {
		return errors.New("请输入 6 位数字验证码")
	}
	var rec model.EmailVerificationCode
	if err := m.db.Where("email = ? AND used = ?", email, false).Order("id desc").First(&rec).Error; err != nil {
		return errors.New("验证码无效或已失效，请重新获取")
	}
	if time.Now().UTC().After(rec.ExpiresAt) {
		_ = m.db.Model(&rec).Update("used", true).Error
		return errors.New("验证码已过期，请重新获取")
	}
	expected := hashOTP("reset:"+email, code)
	if subtle.ConstantTimeCompare([]byte(expected), []byte(rec.CodeHash)) != 1 {
		rec.Attempts++
		if rec.Attempts >= 5 {
			rec.Used = true
		}
		_ = m.db.Save(&rec).Error
		if rec.Used {
			return errors.New("验证码错误次数过多，请重新获取")
		}
		return errors.New("验证码不正确")
	}
	rec.Used = true
	return m.db.Save(&rec).Error
}

func (m *MailService) SendRenewalReminderEmail(ctx context.Context, toEmail, planName string, expireAt time.Time, manageURL string, cancelAtPeriodEnd bool) error {
	toEmail = strings.TrimSpace(strings.ToLower(toEmail))
	if !isValidEmail(toEmail) {
		return errors.New("invalid recipient email")
	}
	cfg := m.settings.GetSMTPConfig(true)
	if !cfg.Verified {
		return errors.New("smtp not verified")
	}
	if err := validateSMTPConfigForSend(cfg); err != nil {
		return err
	}
	if strings.TrimSpace(planName) == "" {
		planName = "SwiftBird Subscription"
	}
	if strings.TrimSpace(manageURL) == "" {
		manageURL = "https://swiftbird.app/account"
	}
	dateStr := expireAt.UTC().Format("January 2, 2006")
	heading := "Upcoming Renewal Notice"
	subject := fmt.Sprintf("SwiftBird: Your %s period ends on %s", planName, dateStr)
	detail := "If you enabled auto-renewal via Stripe, your subscription will renew automatically with no interruption. To review your billing details, download receipts, or cancel auto-renewal before the renewal date, visit your account page:"
	cta := "Manage Subscription"
	if cancelAtPeriodEnd {
		heading = "Subscription Ending Soon"
		subject = fmt.Sprintf("SwiftBird: Your %s access ends on %s", planName, dateStr)
		detail = "Auto-renewal is turned off, so you will not be charged again. To keep uninterrupted access after this date, you can reactivate or renew anytime from your account page:"
		cta = "View Account"
	}
	body := fmt.Sprintf(`<div style="font-family:-apple-system,BlinkMacSystemFont,'Segoe UI',Roboto,sans-serif;line-height:1.7;color:#111827;max-width:560px">
<h2 style="margin:0 0 12px;font-size:20px">%s</h2>
<p>Hi there,</p>
<p>Your <strong>%s</strong> billing period is scheduled to end on <strong>%s (UTC)</strong>.</p>
<p>%s</p>
<p style="margin:20px 0"><a href="%s" style="display:inline-block;padding:10px 18px;border-radius:8px;background:#0284c7;color:#ffffff;text-decoration:none;font-weight:600">%s</a></p>
<p style="color:#6b7280;font-size:13px">Questions or refund requests? Reply to support@swiftbird.app with your account email.</p>
</div>`, heading, planName, dateStr, detail, manageURL, cta)
	return m.sender(ctx, cfg, toEmail, subject, body)
}

func validateSMTPConfigForSend(cfg SMTPConfig) error {
	if cfg.FromEmail == "" || !isValidEmail(cfg.FromEmail) {
		return errors.New("请先填写有效的发件人邮箱")
	}
	if cfg.Password == "" {
		return errors.New("请先填写 SMTP 密码 / 授权码或 API Key")
	}
	if cfg.Encryption == "api" || (cfg.Provider == "resend" && cfg.Host == "") {
		return nil
	}
	if cfg.Host == "" {
		return errors.New("请先填写 SMTP 服务器地址")
	}
	if cfg.Username == "" {
		return errors.New("请先填写 SMTP 用户名")
	}
	return nil
}

func defaultSendMail(ctx context.Context, cfg SMTPConfig, to, subject, htmlBody string) error {
	// Resend HTTP API mode
	if cfg.Encryption == "api" || (cfg.Provider == "resend" && cfg.Host == "") {
		return sendViaResendAPI(ctx, cfg, to, subject, htmlBody)
	}

	addr := net.JoinHostPort(cfg.Host, fmt.Sprintf("%d", cfg.Port))
	fromHeader := cfg.FromEmail
	if cfg.FromName != "" {
		fromHeader = fmt.Sprintf("%s <%s>", mime.QEncoding.Encode("UTF-8", cfg.FromName), cfg.FromEmail)
	}
	encodedSubject := mime.QEncoding.Encode("UTF-8", subject)
	msg := strings.Join([]string{
		"From: " + fromHeader,
		"To: " + to,
		"Subject: " + encodedSubject,
		"MIME-Version: 1.0",
		"Content-Type: text/html; charset=UTF-8",
		"Content-Transfer-Encoding: base64",
		"",
		base64.StdEncoding.EncodeToString([]byte(htmlBody)),
	}, "\r\n")

	dialer := &net.Dialer{Timeout: 10 * time.Second}
	tlsCfg := &tls.Config{ServerName: cfg.Host, MinVersion: tls.VersionTLS12}

	var conn net.Conn
	var err error
	if cfg.Encryption == "ssl" {
		conn, err = tls.DialWithDialer(dialer, "tcp", addr, tlsCfg)
	} else {
		conn, err = dialer.DialContext(ctx, "tcp", addr)
	}
	if err != nil {
		return err
	}
	defer conn.Close()
	_ = conn.SetDeadline(time.Now().Add(15 * time.Second))

	client, err := smtp.NewClient(conn, cfg.Host)
	if err != nil {
		return err
	}
	defer func() { _ = client.Quit() }()

	if cfg.Encryption == "starttls" {
		if ok, _ := client.Extension("STARTTLS"); ok {
			if err := client.StartTLS(tlsCfg); err != nil {
				return err
			}
		}
	}

	auth := smtp.PlainAuth("", cfg.Username, cfg.Password, cfg.Host)
	if err := client.Auth(auth); err != nil {
		return err
	}
	if err := client.Mail(cfg.FromEmail); err != nil {
		return err
	}
	if err := client.Rcpt(to); err != nil {
		return err
	}
	w, err := client.Data()
	if err != nil {
		return err
	}
	if _, err := w.Write([]byte(msg)); err != nil {
		_ = w.Close()
		return err
	}
	return w.Close()
}

func sendViaResendAPI(ctx context.Context, cfg SMTPConfig, to, subject, htmlBody string) error {
	from := cfg.FromEmail
	if cfg.FromName != "" {
		from = fmt.Sprintf("%s <%s>", cfg.FromName, cfg.FromEmail)
	}
	payload, _ := json.Marshal(map[string]any{
		"from":    from,
		"to":      []string{to},
		"subject": subject,
		"html":    htmlBody,
	})
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, "https://api.resend.com/emails", bytes.NewReader(payload))
	if err != nil {
		return err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.Password)
	req.Header.Set("Content-Type", "application/json")
	client := &http.Client{Timeout: 12 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		body, _ := io.ReadAll(io.LimitReader(resp.Body, 512))
		return fmt.Errorf("Resend HTTP %d: %s", resp.StatusCode, strings.TrimSpace(string(body)))
	}
	return nil
}

func generateNumericCode(digits int) (string, error) {
	var b strings.Builder
	max := big.NewInt(10)
	for i := 0; i < digits; i++ {
		n, err := rand.Int(rand.Reader, max)
		if err != nil {
			return "", err
		}
		b.WriteByte(byte('0' + n.Int64()))
	}
	return b.String(), nil
}

func hashOTP(email, code string) string {
	sum := sha256.Sum256([]byte("sb-otp:" + email + ":" + code))
	return hex.EncodeToString(sum[:])
}
