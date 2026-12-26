package api

import (
	"errors"
	"net/http"
	"strings"

	"github.com/gin-gonic/gin"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/service"
)

func (s *Server) handleBootstrap(c *gin.Context) {
	var anns []model.Announcement
	_ = s.db.Where("enabled = ?", true).Order("id desc").Limit(5).Find(&anns).Error
	scheme := "http"
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	host := c.Request.Host
	if host == "" {
		host = "127.0.0.1:8088"
	}
	c.JSON(http.StatusOK, gin.H{
		"brand":                  "SwiftBird",
		"brand_cn":               "飞羽加速",
		"config_signing_pub_key": s.connect.SigningPublicKeyBase64(),
		"api_endpoints":          []string{scheme + "://" + host},
		"announcements":          anns,
		"email_code_enabled":     s.settings.IsEmailCodeEnabled(),
		"password_reset_enabled": s.mail.IsPasswordResetEnabled(),
		"payment_channels":       s.billing.PaymentChannels(),
		"payment_methods":        s.billing.PublicPaymentMethods(),
	})
}

func (s *Server) handleGuestAuth(c *gin.Context) {
	var req struct {
		DeviceUID  string `json:"device_uid" binding:"required"`
		Platform   string `json:"platform"`
		DeviceName string `json:"device_name"`
		AppVersion string `json:"app_version"`
		InviteCode string `json:"invite_code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	user, token, isNew, err := s.auth.GuestAuth(req.DeviceUID, req.Platform, req.DeviceName, req.AppVersion, req.InviteCode, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"token":  token,
		"is_new": isNew,
		"user":   user,
	})
}

func (s *Server) handleRegisterEmail(c *gin.Context) {
	var req struct {
		Email      string `json:"email" binding:"required"`
		Password   string `json:"password" binding:"required"`
		InviteCode string `json:"invite_code"`
		DeviceUID  string `json:"device_uid"`
		Platform   string `json:"platform"`
		DeviceName string `json:"device_name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	user, token, err := s.auth.RegisterEmail(req.Email, req.Password, req.InviteCode, req.DeviceUID, req.Platform, req.DeviceName, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"token": token,
		"user":  user,
	})
}

func (s *Server) handleLoginEmail(c *gin.Context) {
	var req struct {
		Email      string `json:"email" binding:"required"`
		Password   string `json:"password" binding:"required"`
		DeviceUID  string `json:"device_uid"`
		Platform   string `json:"platform"`
		DeviceName string `json:"device_name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	user, token, err := s.auth.LoginEmail(req.Email, req.Password, req.DeviceUID, req.Platform, req.DeviceName, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusUnauthorized, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"token": token,
		"user":  user,
	})
}

func (s *Server) handleBindEmail(c *gin.Context) {
	var req struct {
		Email      string `json:"email" binding:"required"`
		Password   string `json:"password" binding:"required"`
		InviteCode string `json:"invite_code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	user, err := s.auth.BindEmail(currentUID(c), req.Email, req.Password, req.InviteCode)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"user": user})
}

func (s *Server) handleGetMe(c *gin.Context) {
	uid := currentUID(c)
	user, err := s.auth.GetUserWithSubscription(uid)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "user not found"})
		return
	}
	online, _ := s.state.GetUserOnlineSessions(c.Request.Context(), uid)
	c.JSON(http.StatusOK, gin.H{
		"user":               user,
		"has_billing_portal": user.StripeCustomerID != "",
		"online_sessions":    online,
	})
}

func (s *Server) handleCreateBillingPortal(c *gin.Context) {
	var req struct {
		ReturnURL string `json:"return_url"`
	}
	_ = c.ShouldBindJSON(&req)
	retURL := strings.TrimSpace(req.ReturnURL)
	if retURL != "" && !s.isAllowedReturnURL(retURL) {
		retURL = ""
	}
	if retURL == "" {
		origin := strings.TrimRight(strings.TrimSpace(c.GetHeader("Origin")), "/")
		if origin != "" && (originAllowed(origin, s.cfg.CORSAllowOrigins) || s.cfg.AppEnv != "production") {
			retURL = origin + "/account"
		} else if payURL := strings.TrimRight(strings.TrimSpace(s.settings.GetPaymentConfig(false).PublicBaseURL), "/"); payURL != "" {
			retURL = payURL + "/account"
		} else {
			retURL = "https://swiftbird.app/account"
		}
	}
	portalURL, err := s.billing.CreateBillingPortalSession(currentUID(c), retURL)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"url": portalURL})
}

func (s *Server) isAllowedReturnURL(raw string) bool {
	u := strings.TrimSpace(raw)
	if !strings.HasPrefix(u, "https://") && !strings.HasPrefix(u, "http://") {
		return false
	}
	for _, pat := range s.cfg.CORSAllowOrigins {
		p := strings.TrimRight(strings.TrimSpace(pat), "/")
		if p == "*" {
			return true
		}
		if p != "" && (u == p || strings.HasPrefix(u, p+"/")) {
			return true
		}
		if strings.HasPrefix(p, "https://*.") && strings.HasPrefix(u, "https://") {
			suffix := strings.TrimPrefix(p, "https://*")
			hostPart := strings.SplitN(strings.TrimPrefix(u, "https://"), "/", 2)[0]
			if strings.HasSuffix(hostPart, suffix) && len(hostPart) > len(suffix) {
				return true
			}
		}
	}
	return s.cfg.AppEnv != "production" && (strings.HasPrefix(u, "http://127.0.0.1") || strings.HasPrefix(u, "http://localhost"))
}

func (s *Server) handleListMyDevices(c *gin.Context) {
	uid := currentUID(c)
	var devices []model.UserDevice
	_ = s.db.Where("user_id = ?", uid).Order("last_active_at desc").Find(&devices).Error
	online, _ := s.state.GetUserOnlineSessions(c.Request.Context(), uid)
	c.JSON(http.StatusOK, gin.H{
		"devices":         devices,
		"online_sessions": online,
	})
}

func (s *Server) handleKickMyDevice(c *gin.Context) {
	uid := currentUID(c)
	deviceUID := c.Param("device_uid")
	if err := s.connect.DisconnectDevice(c.Request.Context(), uid, deviceUID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"kicked": true, "device_uid": deviceUID})
}

func (s *Server) handleListPlans(c *gin.Context) {
	plans, err := s.billing.ListEnabledPlans()
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"plans": plans})
}

func (s *Server) handleRedeemCode(c *gin.Context) {
	var req struct {
		Code string `json:"code" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	sub, plan, err := s.billing.RedeemCode(currentUID(c), req.Code)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"subscription": sub,
		"plan":         plan,
	})
}

func (s *Server) handleCreateOrder(c *gin.Context) {
	var req struct {
		PlanID     uint   `json:"plan_id" binding:"required"`
		Channel    string `json:"channel"`
		PayMode    string `json:"pay_mode"` // qr | app | h5 | web | auto
		CouponCode string `json:"coupon_code"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	order, checkout, err := s.billing.CreateOrderWithOptions(currentUID(c), req.PlanID, req.Channel, req.PayMode, req.CouponCode, c.ClientIP())
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"order": order, "checkout": checkout})
}

func (s *Server) handleGetMyOrder(c *gin.Context) {
	orderNo := c.Param("order_no")
	order, err := s.billing.GetUserOrder(currentUID(c), orderNo)
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"order": order,
		"paid":  order.Status == "provisioned" || order.Status == "paid",
	})
}

func (s *Server) handleListMyOrders(c *gin.Context) {
	var orders []model.Order
	_ = s.db.Where("user_id = ?", currentUID(c)).Order("id desc").Limit(50).Find(&orders).Error
	c.JSON(http.StatusOK, gin.H{"orders": orders})
}

func (s *Server) handleSandboxPayOrder(c *gin.Context) {
	if s.cfg.AppEnv == "production" {
		c.JSON(http.StatusForbidden, gin.H{"error": "sandbox checkout disabled in production"})
		return
	}
	orderNo := c.Param("order_no")
	// Verify ownership
	var existing model.Order
	if err := s.db.Where("order_no = ? AND user_id = ?", orderNo, currentUID(c)).First(&existing).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "order not found"})
		return
	}
	order, sub, err := s.billing.CompleteOrder(orderNo, "sandbox", "SBX-"+orderNo, `{"mode":"sandbox"}`)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"order":        order,
		"subscription": sub,
	})
}

func (s *Server) handleListNodes(c *gin.Context) {
	sceneTag := c.Query("scene")
	nodes, err := s.connect.ListPublicNodes(sceneTag)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"nodes": nodes})
}

func (s *Server) handleAcquireConnection(c *gin.Context) {
	var req service.AcquireRequest
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	res, err := s.connect.AcquireConnection(c.Request.Context(), currentUID(c), req, c.ClientIP())
	if err != nil {
		var devErr *service.DeviceLimitError
		if errors.As(err, &devErr) {
			c.JSON(http.StatusConflict, gin.H{
				"code":            "DEVICE_LIMIT_EXCEEDED",
				"error":           devErr.Error(),
				"max_devices":     devErr.MaxDevices,
				"online_sessions": devErr.OnlineSessions,
			})
			return
		}
		if errors.Is(err, service.ErrSubscriptionInactive) || errors.Is(err, service.ErrTrafficExhausted) {
			c.JSON(http.StatusPaymentRequired, gin.H{"error": err.Error()})
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, res)
}

func (s *Server) handleConnectionHeartbeat(c *gin.Context) {
	var req struct {
		DeviceUID string `json:"device_uid" binding:"required"`
		SessionID string `json:"session_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	alive, err := s.connect.Heartbeat(c.Request.Context(), currentUID(c), req.DeviceUID, req.SessionID)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	if !alive {
		c.JSON(http.StatusGone, gin.H{"alive": false, "error": "session revoked or expired"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"alive": true})
}

func (s *Server) handleDisconnect(c *gin.Context) {
	var req struct {
		DeviceUID string `json:"device_uid" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := s.connect.DisconnectDevice(c.Request.Context(), currentUID(c), req.DeviceUID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"disconnected": true})
}
