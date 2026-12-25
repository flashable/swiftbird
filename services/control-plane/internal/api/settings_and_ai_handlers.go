package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/service"
)

// ==========================================
// Unified Email Auth & OTP (Client)
// ==========================================

func (s *Server) handleSendEmailCode(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入有效的邮箱地址"})
		return
	}
	cooldown, err := s.mail.SendVerificationCode(c.Request.Context(), req.Email, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "cooldown_seconds": cooldown})
		return
	}
	c.JSON(http.StatusOK, gin.H{"sent": true, "cooldown_seconds": cooldown})
}

func (s *Server) handleSendPasswordResetCode(c *gin.Context) {
	var req struct {
		Email string `json:"email" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入有效的邮箱地址"})
		return
	}
	cooldown, err := s.mail.SendPasswordResetCode(c.Request.Context(), req.Email, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "cooldown_seconds": cooldown})
		return
	}
	c.JSON(http.StatusOK, gin.H{"sent": true, "cooldown_seconds": cooldown})
}

func (s *Server) handleResetPassword(c *gin.Context) {
	var req struct {
		Email       string `json:"email" binding:"required"`
		Code        string `json:"code" binding:"required"`
		NewPassword string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写邮箱、验证码和新密码"})
		return
	}
	if err := s.auth.ResetPasswordByEmail(c.Request.Context(), req.Email, req.Code, req.NewPassword, s.mail); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"reset": true})
}

func (s *Server) handleUnifiedEmailAuth(c *gin.Context) {
	var req struct {
		Email      string `json:"email" binding:"required"`
		Mode       string `json:"mode"` // password | code
		Password   string `json:"password"`
		Code       string `json:"code"`
		InviteCode string `json:"invite_code"`
		DeviceUID  string `json:"device_uid"`
		Platform   string `json:"platform"`
		DeviceName string `json:"device_name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请求参数无效"})
		return
	}

	// Optional bearer token: if caller is a guest, upgrade/bind that guest account
	var curUID uint
	raw := c.GetHeader("Authorization")
	if strings.HasPrefix(raw, "Bearer ") {
		if claims, err := s.auth.ParseToken(strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))); err == nil {
			curUID = claims.UserID
		}
	}

	user, token, action, err := s.auth.UnifiedEmailAuth(
		curUID,
		req.Email,
		req.Mode,
		req.Password,
		req.Code,
		req.InviteCode,
		req.DeviceUID,
		req.Platform,
		req.DeviceName,
		c.ClientIP(),
		s.mail,
	)
	if err != nil {
		status := http.StatusBadRequest
		if strings.Contains(err.Error(), "邮箱或密码错误") || strings.Contains(err.Error(), "停用") {
			status = http.StatusUnauthorized
		}
		c.JSON(status, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"token":  token,
		"user":   user,
		"action": action, // login | bound | registered
	})
}

// ==========================================
// Admin System Settings (SMTP & AI Engine)
// ==========================================

func (s *Server) handleAdminGetSettings(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"smtp":    s.settings.GetSMTPConfig(false),
		"ai":      s.settings.GetAIConfig(false),
		"payment": s.settings.GetPaymentConfig(false),
	})
}

func (s *Server) handleAdminSavePayment(c *gin.Context) {
	var req service.PaymentConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "支付配置参数格式无效"})
		return
	}
	saved, err := s.settings.SavePaymentConfig(req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if s.billing != nil {
		s.billing.ApplyPaymentConfig(s.settings.GetPaymentConfig(true))
	}
	c.JSON(http.StatusOK, gin.H{
		"payment":          saved,
		"payment_channels": s.billing.PaymentChannels(),
		"payment_methods":  s.billing.PublicPaymentMethods(),
	})
}

func (s *Server) handleAdminSaveSMTP(c *gin.Context) {
	var req service.SMTPConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "SMTP 参数格式无效"})
		return
	}
	saved, err := s.settings.SaveSMTPConfig(req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"smtp": saved})
}

func (s *Server) handleAdminTestSMTP(c *gin.Context) {
	var req struct {
		ToEmail string `json:"to_email" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入测试收件邮箱"})
		return
	}
	if err := s.mail.SendTestEmail(c.Request.Context(), req.ToEmail); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "smtp": s.settings.GetSMTPConfig(false)})
		return
	}
	c.JSON(http.StatusOK, gin.H{"sent": true, "smtp": s.settings.GetSMTPConfig(false)})
}

func (s *Server) handleAdminSaveAI(c *gin.Context) {
	var req service.AIConfig
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "AI 参数格式无效"})
		return
	}
	saved, err := s.settings.SaveAIConfig(req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ai": saved})
}

func (s *Server) handleAdminTestAI(c *gin.Context) {
	reply, err := s.aiOps.TestLLM(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true, "reply": reply})
}

// ==========================================
// Admin AI Ops Center
// ==========================================

func (s *Server) handleAdminAIOpsOverview(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{
		"config":      s.settings.GetAIConfig(false),
		"last_patrol": s.aiOps.LastPatrol(),
		"actions":     s.aiOps.ListActions(c.Query("status"), 100),
		"deploy_jobs": s.aiOps.ListDeployJobs(20),
		"audit_logs":  s.aiOps.ListAuditLogs(60),
	})
}

func (s *Server) handleAdminAIOpsPatrol(c *gin.Context) {
	summary := s.aiOps.RunPatrol(c.Request.Context(), "admin")
	c.JSON(http.StatusOK, gin.H{
		"summary": summary,
		"actions": s.aiOps.ListActions("all", 100),
	})
}

func (s *Server) handleAdminAIOpsExecute(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的操作 ID"})
		return
	}
	var req struct {
		Message string `json:"message"`
	}
	_ = c.ShouldBindJSON(&req)
	act, err := s.aiOps.ExecuteAction(c.Request.Context(), uint(id), "admin", req.Message)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error(), "action": act})
		return
	}
	c.JSON(http.StatusOK, gin.H{"action": act})
}

func (s *Server) handleAdminAIOpsDismiss(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的操作 ID"})
		return
	}
	act, err := s.aiOps.DismissAction(uint(id), "admin")
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"action": act})
}

func (s *Server) handleAdminAIOpsChat(c *gin.Context) {
	var req struct {
		History []service.AIChatMessage `json:"history"`
		Message string                  `json:"message" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入对话内容"})
		return
	}
	reply, usedLLM, err := s.aiOps.Chat(c.Request.Context(), req.History, req.Message)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"reply": reply, "used_llm": usedLLM})
}

func (s *Server) handleAdminAIOpsSSHDeploy(c *gin.Context) {
	var req service.SSHDeployRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写服务器主机地址"})
		return
	}
	job, err := s.aiOps.StartSSHDeploy(req)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusAccepted, gin.H{"job": job})
}

func (s *Server) handleAdminAIOpsListDeployJobs(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"jobs": s.aiOps.ListDeployJobs(30)})
}

func (s *Server) handleAdminAIOpsGetDeployJob(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "无效的任务 ID"})
		return
	}
	job, err := s.aiOps.GetDeployJob(uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"job": job})
}
