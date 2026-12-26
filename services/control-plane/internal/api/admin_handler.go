package api

import (
	"encoding/json"
	"net/http"
	"net/mail"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"golang.org/x/crypto/bcrypt"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
)

func (s *Server) handleAdminDashboard(c *gin.Context) {
	var (
		totalUsers         int64
		activeSubs         int64
		paidSubs           int64
		trialSubs          int64
		onlineNodes        int64
		totalNodes         int64
		paidOrderCount     int64
		totalRevenueCent   int64
		pendingTickets     int64
		pendingWithdrawals int64
	)
	now := time.Now().UTC()
	s.db.Model(&model.User{}).Where("role <> ?", "admin").Count(&totalUsers)
	s.db.Model(&model.Subscription{}).Where("status IN ? AND expire_at > ?", []string{"active", "trial"}, now).Count(&activeSubs)
	s.db.Model(&model.Subscription{}).Where("status = ? AND expire_at > ?", "active", now).Count(&paidSubs)
	s.db.Model(&model.Subscription{}).Where("status = ? AND expire_at > ?", "trial", now).Count(&trialSubs)
	s.db.Model(&model.Node{}).Count(&totalNodes)
	s.db.Model(&model.Node{}).Where("status = ?", "online").Count(&onlineNodes)
	s.db.Model(&model.Order{}).Where("status = ?", "provisioned").Count(&paidOrderCount)
	s.db.Model(&model.Order{}).Where("status = ?", "provisioned").Select("COALESCE(SUM(amount_cents), 0)").Scan(&totalRevenueCent)
	s.db.Model(&model.Ticket{}).Where("status = ?", "open").Count(&pendingTickets)
	s.db.Model(&model.WithdrawalRequest{}).Where("status = ?", "pending").Count(&pendingWithdrawals)

	usingDefaultPassword := false
	var me model.User
	if err := s.db.First(&me, currentUID(c)).Error; err == nil && me.PasswordHash != "" {
		usingDefaultPassword = bcrypt.CompareHashAndPassword([]byte(me.PasswordHash), []byte(s.cfg.SeedAdminPassword)) == nil
	}

	onlineSessions, _ := s.state.ListAllOnlineSessions(c.Request.Context())

	var allNodes []model.Node
	s.db.Find(&allNodes)
	var monthlyNodeCostCents int64
	nodesNearCap := 0
	expiringNodes7d := 0
	soon := now.Add(7 * 24 * time.Hour)
	providerCounts := make(map[string]int)
	for _, n := range allNodes {
		monthlyNodeCostCents += n.MonthlyCostCents
		prov := n.Provider
		if prov == "" {
			prov = "Unknown"
		}
		providerCounts[prov]++
		if n.MonthlyTrafficCapBytes > 0 {
			pct := int(n.MonthlyTrafficUsedBytes * 100 / n.MonthlyTrafficCapBytes)
			if pct >= 80 {
				nodesNearCap++
			}
		}
		if n.ExpireAt != nil && n.ExpireAt.Before(soon) {
			expiringNodes7d++
		}
	}

	c.JSON(http.StatusOK, gin.H{
		"total_users":             totalUsers,
		"active_subscriptions":    activeSubs,
		"paid_subscriptions":      paidSubs,
		"trial_subscriptions":     trialSubs,
		"online_devices":          len(onlineSessions),
		"online_nodes":            onlineNodes,
		"total_nodes":             totalNodes,
		"paid_orders":             paidOrderCount,
		"total_revenue_cents":     totalRevenueCent,
		"monthly_node_cost_cents": monthlyNodeCostCents,
		"nodes_near_cap":          nodesNearCap,
		"expiring_nodes_7d":       expiringNodes7d,
		"pending_tickets":         pendingTickets,
		"pending_withdrawals":     pendingWithdrawals,
		"using_default_password":  usingDefaultPassword,
		"providers_distribution":  providerCounts,
		"state_backend":           s.state.BackendName(),
		"db_driver":               s.cfg.DBDriver,
	})
}

func (s *Server) handleAdminListUsers(c *gin.Context) {
	var users []model.User
	tx := s.db.Preload("Subscription")
	if st := strings.TrimSpace(c.Query("status")); st != "" && st != "all" {
		tx = tx.Where("status = ?", st)
	}
	if q := strings.TrimSpace(c.Query("q")); q != "" {
		like := "%" + q + "%"
		tx = tx.Where("email LIKE ? OR guest_device_id LIKE ? OR invite_code LIKE ?", like, like, like)
	}
	if err := tx.Order("id desc").Limit(500).Find(&users).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"users": users})
}

func (s *Server) handleAdminChangePassword(c *gin.Context) {
	var req struct {
		CurrentPassword string `json:"current_password" binding:"required"`
		NewPassword     string `json:"new_password" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写当前密码与新密码"})
		return
	}
	if len(strings.TrimSpace(req.NewPassword)) < 8 {
		c.JSON(http.StatusBadRequest, gin.H{"error": "新密码长度不能少于 8 位"})
		return
	}
	var user model.User
	if err := s.db.First(&user, currentUID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "管理员账号不存在"})
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前密码不正确"})
		return
	}
	hashed, err := bcrypt.GenerateFromPassword([]byte(req.NewPassword), bcrypt.DefaultCost)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": "密码加密失败"})
		return
	}
	if err := s.db.Model(&user).Update("password_hash", string(hashed)).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": true})
}

func (s *Server) handleAdminChangeEmail(c *gin.Context) {
	var req struct {
		CurrentPassword string `json:"current_password" binding:"required"`
		NewEmail        string `json:"new_email" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请填写当前密码与新邮箱地址"})
		return
	}
	newEmail := strings.ToLower(strings.TrimSpace(req.NewEmail))
	addr, err := mail.ParseAddress(newEmail)
	if err != nil || strings.ToLower(addr.Address) != newEmail || !strings.Contains(newEmail, "@") || strings.Contains(newEmail, " ") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入有效的邮箱地址"})
		return
	}
	parts := strings.Split(newEmail, "@")
	if len(parts) != 2 || parts[0] == "" || !strings.Contains(parts[1], ".") {
		c.JSON(http.StatusBadRequest, gin.H{"error": "请输入有效的邮箱地址"})
		return
	}

	var user model.User
	if err := s.db.First(&user, currentUID(c)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "管理员账号不存在"})
		return
	}
	if err := bcrypt.CompareHashAndPassword([]byte(user.PasswordHash), []byte(req.CurrentPassword)); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "当前密码不正确"})
		return
	}
	if user.Email != nil && strings.EqualFold(*user.Email, newEmail) {
		c.JSON(http.StatusOK, gin.H{"updated": true, "email": newEmail})
		return
	}

	var exists int64
	s.db.Model(&model.User{}).Where("id <> ? AND LOWER(email) = ?", user.ID, newEmail).Count(&exists)
	if exists > 0 {
		c.JSON(http.StatusConflict, gin.H{"error": "该邮箱已被其他账号使用"})
		return
	}
	if err := s.db.Model(&user).Update("email", newEmail).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": true, "email": newEmail})
}

func (s *Server) handleAdminUpdateSubscription(c *gin.Context) {
	uid, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}
	var req struct {
		AddDays           int    `json:"add_days"`
		MaxDevices        int    `json:"max_devices"`
		TrafficQuotaGB    int64  `json:"traffic_quota_gb"`
		ResetUsedTraffic  bool   `json:"reset_used_traffic"`
		Status            string `json:"status"`
		PlanName          string `json:"plan_name"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var sub model.Subscription
	if err := s.db.Where("user_id = ?", uint(uid)).First(&sub).Error; err != nil {
		sub = model.Subscription{
			UserID:   uint(uid),
			PlanName: "管理员授权套餐",
			ExpireAt: time.Now().UTC(),
			Status:   "active",
		}
		_ = s.db.Create(&sub).Error
	}
	if req.AddDays != 0 {
		base := time.Now().UTC()
		if sub.ExpireAt.After(base) {
			base = sub.ExpireAt
		}
		sub.ExpireAt = base.Add(time.Duration(req.AddDays) * 24 * time.Hour)
	}
	if req.MaxDevices > 0 {
		sub.MaxDevices = req.MaxDevices
	}
	if req.TrafficQuotaGB > 0 {
		sub.TrafficQuotaBytes = req.TrafficQuotaGB * 1024 * 1024 * 1024
	}
	if req.ResetUsedTraffic {
		sub.TrafficUsedBytes = 0
	}
	if req.Status != "" {
		sub.Status = req.Status
	}
	if req.PlanName != "" {
		sub.PlanName = req.PlanName
	}
	if err := s.db.Save(&sub).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"subscription": sub})
}

func (s *Server) handleAdminListNodeGroups(c *gin.Context) {
	var groups []model.NodeGroup
	_ = s.db.Order("sort_order asc").Find(&groups).Error
	c.JSON(http.StatusOK, gin.H{"groups": groups})
}

func (s *Server) handleAdminListNodes(c *gin.Context) {
	var nodes []model.Node
	_ = s.db.Order("id asc").Find(&nodes).Error
	c.JSON(http.StatusOK, gin.H{"nodes": nodes})
}

func (s *Server) handleAdminCreateNode(c *gin.Context) {
	var req struct {
		NodeUID                string  `json:"node_uid" binding:"required"`
		GroupID                uint    `json:"group_id" binding:"required"`
		Name                   string  `json:"name" binding:"required"`
		CountryCode            string  `json:"country_code" binding:"required"`
		Region                 string  `json:"region"`
		Provider               string  `json:"provider"`
		MonthlyCostCents       int64   `json:"monthly_cost_cents"`
		MonthlyTrafficCapBytes int64   `json:"monthly_traffic_cap_bytes"`
		AutoThrottlePct        int     `json:"auto_throttle_pct"`
		MaxUserBandwidthMbps   int     `json:"max_user_bandwidth_mbps"`
		RouteType              string  `json:"route_type"`
		UDPFullCone            bool    `json:"udp_full_cone"`
		SceneTags              string  `json:"scene_tags"`
		Host                   string  `json:"host" binding:"required"`
		ProbePort              int     `json:"probe_port"`
		EndpointsJSON          string  `json:"endpoints_json" binding:"required"`
		TrafficMultiplier      float64 `json:"traffic_multiplier"`
		Status                 string  `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if !json.Valid([]byte(req.EndpointsJSON)) {
		c.JSON(http.StatusBadRequest, gin.H{"error": "endpoints_json must be valid JSON"})
		return
	}
	if req.ProbePort <= 0 {
		req.ProbePort = 443
	}
	if req.TrafficMultiplier <= 0 {
		req.TrafficMultiplier = 1.0
	}
	if req.Status == "" {
		req.Status = "online"
	}
	if req.AutoThrottlePct <= 0 {
		req.AutoThrottlePct = 92
	}
	if req.MaxUserBandwidthMbps <= 0 {
		req.MaxUserBandwidthMbps = 100
	}
	if req.RouteType == "" {
		req.RouteType = "standard"
	}
	node := model.Node{
		NodeUID:                req.NodeUID,
		GroupID:                req.GroupID,
		Name:                   req.Name,
		CountryCode:            req.CountryCode,
		Region:                 req.Region,
		Provider:               req.Provider,
		MonthlyCostCents:       req.MonthlyCostCents,
		MonthlyTrafficCapBytes: req.MonthlyTrafficCapBytes,
		AutoThrottlePct:        req.AutoThrottlePct,
		MaxUserBandwidthMbps:   req.MaxUserBandwidthMbps,
		RouteType:              req.RouteType,
		UDPFullCone:            req.UDPFullCone,
		SceneTags:              req.SceneTags,
		Host:                   req.Host,
		ProbePort:              req.ProbePort,
		EndpointsJSON:          req.EndpointsJSON,
		TrafficMultiplier:      req.TrafficMultiplier,
		HealthScore:            95,
		Status:                 req.Status,
	}
	if err := s.db.Create(&node).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"node": node})
}

func (s *Server) handleAdminUpdateNode(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid node id"})
		return
	}
	var node model.Node
	if err := s.db.First(&node, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "node not found"})
		return
	}
	var req struct {
		GroupID                *uint    `json:"group_id"`
		Name                   *string  `json:"name"`
		CountryCode            *string  `json:"country_code"`
		Region                 *string  `json:"region"`
		Host                   *string  `json:"host"`
		Provider               *string  `json:"provider"`
		MonthlyCostCents       *int64   `json:"monthly_cost_cents"`
		MonthlyTrafficCapBytes *int64   `json:"monthly_traffic_cap_bytes"`
		AutoThrottlePct        *int     `json:"auto_throttle_pct"`
		MaxUserBandwidthMbps   *int     `json:"max_user_bandwidth_mbps"`
		RouteType              *string  `json:"route_type"`
		UDPFullCone            *bool    `json:"udp_full_cone"`
		ResetMonthlyTraffic    *bool    `json:"reset_monthly_traffic"`
		ExpireDays             *int     `json:"expire_days"`
		ProbePort              *int     `json:"probe_port"`
		SceneTags              *string  `json:"scene_tags"`
		EndpointsJSON          *string  `json:"endpoints_json"`
		TrafficMultiplier      *float64 `json:"traffic_multiplier"`
		HealthScore            *int     `json:"health_score"`
		Status                 *string  `json:"status"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.GroupID != nil && *req.GroupID > 0 {
		node.GroupID = *req.GroupID
	}
	if req.Name != nil && strings.TrimSpace(*req.Name) != "" {
		node.Name = strings.TrimSpace(*req.Name)
	}
	if req.CountryCode != nil && strings.TrimSpace(*req.CountryCode) != "" {
		node.CountryCode = strings.ToUpper(strings.TrimSpace(*req.CountryCode))
	}
	if req.Region != nil {
		node.Region = strings.TrimSpace(*req.Region)
	}
	if req.Host != nil {
		node.Host = *req.Host
	}
	if req.Provider != nil {
		node.Provider = *req.Provider
	}
	if req.MonthlyCostCents != nil {
		node.MonthlyCostCents = *req.MonthlyCostCents
	}
	if req.MonthlyTrafficCapBytes != nil {
		node.MonthlyTrafficCapBytes = *req.MonthlyTrafficCapBytes
	}
	if req.AutoThrottlePct != nil {
		node.AutoThrottlePct = *req.AutoThrottlePct
	}
	if req.MaxUserBandwidthMbps != nil {
		node.MaxUserBandwidthMbps = *req.MaxUserBandwidthMbps
	}
	if req.RouteType != nil && *req.RouteType != "" {
		node.RouteType = *req.RouteType
	}
	if req.UDPFullCone != nil {
		node.UDPFullCone = *req.UDPFullCone
	}
	if req.ResetMonthlyTraffic != nil && *req.ResetMonthlyTraffic {
		node.MonthlyTrafficUsedBytes = 0
	}
	if req.ExpireDays != nil {
		if *req.ExpireDays <= 0 {
			node.ExpireAt = nil
		} else {
			t := time.Now().UTC().Add(time.Duration(*req.ExpireDays) * 24 * time.Hour)
			node.ExpireAt = &t
		}
	}
	if req.ProbePort != nil {
		node.ProbePort = *req.ProbePort
	}
	if req.SceneTags != nil {
		node.SceneTags = *req.SceneTags
	}
	if req.EndpointsJSON != nil {
		if !json.Valid([]byte(*req.EndpointsJSON)) {
			c.JSON(http.StatusBadRequest, gin.H{"error": "endpoints_json must be valid JSON"})
			return
		}
		node.EndpointsJSON = *req.EndpointsJSON
	}
	if req.TrafficMultiplier != nil {
		node.TrafficMultiplier = *req.TrafficMultiplier
	}
	if req.HealthScore != nil {
		node.HealthScore = *req.HealthScore
	}
	if req.Status != nil {
		node.Status = *req.Status
	}
	if err := s.db.Save(&node).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"node": node})
}

func (s *Server) handleAdminListPlans(c *gin.Context) {
	var plans []model.Plan
	_ = s.db.Order("sort_order asc, id asc").Find(&plans).Error
	c.JSON(http.StatusOK, gin.H{"plans": plans})
}

func (s *Server) handleAdminCreatePlan(c *gin.Context) {
	var plan model.Plan
	if err := c.ShouldBindJSON(&plan); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	plan.ID = 0
	if err := s.db.Create(&plan).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"plan": plan})
}

func (s *Server) handleAdminUpdatePlan(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid plan id"})
		return
	}
	var plan model.Plan
	if err := s.db.First(&plan, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
		return
	}
	var req struct {
		Name                *string `json:"name"`
		Description         *string `json:"description"`
		DurationDays        *int    `json:"duration_days"`
		MaxDevices          *int    `json:"max_devices"`
		MonthlyTrafficBytes *int64  `json:"monthly_traffic_bytes"`
		PriceCents          *int64  `json:"price_cents"`
		Enabled             *bool   `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Name != nil {
		plan.Name = *req.Name
	}
	if req.Description != nil {
		plan.Description = *req.Description
	}
	if req.DurationDays != nil {
		plan.DurationDays = *req.DurationDays
	}
	if req.MaxDevices != nil {
		plan.MaxDevices = *req.MaxDevices
	}
	if req.MonthlyTrafficBytes != nil {
		plan.MonthlyTrafficBytes = *req.MonthlyTrafficBytes
	}
	if req.PriceCents != nil {
		plan.PriceCents = *req.PriceCents
	}
	if req.Enabled != nil {
		plan.Enabled = *req.Enabled
	}
	if err := s.db.Save(&plan).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"plan": plan})
}

func (s *Server) handleAdminListRedemptionCodes(c *gin.Context) {
	var codes []model.RedemptionCode
	_ = s.db.Order("id desc").Limit(200).Find(&codes).Error
	c.JSON(http.StatusOK, gin.H{"codes": codes})
}

func (s *Server) handleAdminGenerateRedemptionBatch(c *gin.Context) {
	var req struct {
		PlanID    uint `json:"plan_id" binding:"required"`
		Count     int  `json:"count" binding:"required"`
		ValidDays int  `json:"valid_days"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	batchNo, codes, err := s.billing.GenerateRedemptionBatch(req.PlanID, req.Count, req.ValidDays)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{
		"batch_no": batchNo,
		"codes":    codes,
	})
}

func (s *Server) handleAdminListOrders(c *gin.Context) {
	var orders []model.Order
	_ = s.db.Order("id desc").Limit(100).Find(&orders).Error
	c.JSON(http.StatusOK, gin.H{"orders": orders})
}

func (s *Server) handleAdminRefundOrder(c *gin.Context) {
	orderNo := c.Param("order_no")
	var req struct {
		Reason string `json:"reason"`
	}
	_ = c.ShouldBindJSON(&req)
	if err := s.billing.RefundOrder(orderNo, req.Reason); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"refunded": true, "order_no": orderNo})
}

func (s *Server) handleAdminListOnlineSessions(c *gin.Context) {
	sessions, err := s.state.ListAllOnlineSessions(c.Request.Context())
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"online_sessions": sessions})
}

func (s *Server) handleAdminKickOnlineSession(c *gin.Context) {
	var req struct {
		UserID    uint   `json:"user_id" binding:"required"`
		DeviceUID string `json:"device_uid" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if err := s.connect.DisconnectDevice(c.Request.Context(), req.UserID, req.DeviceUID); err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"kicked": true})
}

func (s *Server) handleAdminListAuditRules(c *gin.Context) {
	var rules []model.AuditRule
	_ = s.db.Order("id asc").Find(&rules).Error
	c.JSON(http.StatusOK, gin.H{"rules": rules})
}

func (s *Server) handleAdminCreateAuditRule(c *gin.Context) {
	var req struct {
		Name        string `json:"name" binding:"required"`
		PatternType string `json:"pattern_type" binding:"required"` // protocol | port | domain_suffix | ip_cidr
		Pattern     string `json:"pattern" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	rule := model.AuditRule{
		Name:        req.Name,
		PatternType: req.PatternType,
		Pattern:     req.Pattern,
		Action:      "reject",
		Enabled:     true,
	}
	if err := s.db.Create(&rule).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"rule": rule})
}

func (s *Server) handleAdminDeleteAuditRule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid rule id"})
		return
	}
	_ = s.db.Delete(&model.AuditRule{}, uint(id)).Error
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (s *Server) handleAdminToggleAuditRule(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid rule id"})
		return
	}
	var rule model.AuditRule
	if err := s.db.First(&rule, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "audit rule not found"})
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	rule.Enabled = req.Enabled
	_ = s.db.Save(&rule).Error
	c.JSON(http.StatusOK, gin.H{"rule": rule})
}
