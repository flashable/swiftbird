package api

import (
	"encoding/json"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
)

// ==========================================
// Signed Failover Manifest & Prometheus Metrics
// ==========================================

func (s *Server) handleFailoverManifest(c *gin.Context) {
	now := time.Now().UTC()
	scheme := "http"
	if c.Request.TLS != nil || c.GetHeader("X-Forwarded-Proto") == "https" {
		scheme = "https"
	}
	host := c.Request.Host
	if host == "" {
		host = "43.131.56.208:8088"
	}
	endpoints := []string{scheme + "://" + host}
	if s.cfg.AppEnv == "production" && !strings.Contains(host, "43.131.56.208") && !strings.Contains(host, "127.0.0.1") {
		endpoints = append(endpoints, "http://43.131.56.208:8088")
	}
	payloadObj := map[string]any{
		"version":    1,
		"issued_at":  now.Unix(),
		"expires_at": now.Add(24 * time.Hour).Unix(),
		"endpoints":  endpoints,
	}
	raw, _ := json.Marshal(payloadObj)
	sig := s.signer.SignBytes(raw)
	c.JSON(http.StatusOK, gin.H{
		"manifest":        payloadObj,
		"manifest_raw":    string(raw),
		"signature":       sig,
		"signing_pub_key": s.signer.PublicKeyBase64(),
	})
}

func (s *Server) handleMetrics(c *gin.Context) {
	var users, activeSubs, onlineNodes, orders int64
	now := time.Now().UTC()
	s.db.Model(&model.User{}).Where("role <> ?", "admin").Count(&users)
	s.db.Model(&model.Subscription{}).Where("status IN ? AND expire_at > ?", []string{"active", "trial"}, now).Count(&activeSubs)
	s.db.Model(&model.Node{}).Where("status = ?", "online").Count(&onlineNodes)
	s.db.Model(&model.Order{}).Where("status = ?", "provisioned").Count(&orders)
	sessions, _ := s.state.ListAllOnlineSessions(c.Request.Context())

	body := fmt.Sprintf(
		"# HELP swiftbird_users_total Total registered and guest users\n"+
			"# TYPE swiftbird_users_total gauge\n"+
			"swiftbird_users_total %d\n"+
			"# HELP swiftbird_active_subscriptions Active or trial subscriptions\n"+
			"# TYPE swiftbird_active_subscriptions gauge\n"+
			"swiftbird_active_subscriptions %d\n"+
			"# HELP swiftbird_online_devices Currently active VPN device sessions\n"+
			"# TYPE swiftbird_online_devices gauge\n"+
			"swiftbird_online_devices %d\n"+
			"# HELP swiftbird_online_nodes Online sing-box edge nodes\n"+
			"# TYPE swiftbird_online_nodes gauge\n"+
			"swiftbird_online_nodes %d\n"+
			"# HELP swiftbird_provisioned_orders_total Total provisioned commercial orders\n"+
			"# TYPE swiftbird_provisioned_orders_total counter\n"+
			"swiftbird_provisioned_orders_total %d\n",
		users, activeSubs, len(sessions), onlineNodes, orders,
	)
	c.Data(http.StatusOK, "text/plain; version=0.0.4; charset=utf-8", []byte(body))
}

// ==========================================
// Payment Webhooks & Coupons
// ==========================================

func (s *Server) handlePaymentWebhook(c *gin.Context) {
	channel := c.Param("channel")
	body, err := io.ReadAll(io.LimitReader(c.Request.Body, 1<<20))
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "read body failed"})
		return
	}
	headers := make(map[string]string, len(c.Request.Header))
	for k, v := range c.Request.Header {
		if len(v) > 0 {
			headers[strings.ToLower(k)] = v[0]
		}
	}
	_, _, err = s.billing.ProcessWebhook(channel, headers, body)
	provider, hasProvider := s.billing.GetProvider(channel)
	if err != nil {
		if hasProvider {
			code, ct, respBody := provider.WebhookFailureResponse(err)
			c.Data(code, ct, respBody)
			return
		}
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if hasProvider {
		code, ct, respBody := provider.WebhookSuccessResponse()
		c.Data(code, ct, respBody)
		return
	}
	c.JSON(http.StatusOK, gin.H{"ok": true})
}

func (s *Server) handleValidateCoupon(c *gin.Context) {
	var req struct {
		Code   string `json:"code" binding:"required"`
		PlanID uint   `json:"plan_id" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var plan model.Plan
	if err := s.db.First(&plan, req.PlanID).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "plan not found"})
		return
	}
	if raw := c.GetHeader("Authorization"); strings.HasPrefix(raw, "Bearer ") {
		if claims, err := s.auth.ParseToken(strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))); err == nil {
			if err := s.billing.CheckCouponReferrerConflict(claims.UserID, req.Code); err != nil {
				c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
				return
			}
		}
	}
	coupon, discount, err := s.billing.ValidateCoupon(req.Code, plan.PriceCents)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{
		"coupon":         coupon,
		"original_cents": plan.PriceCents,
		"discount_cents": discount,
		"final_cents":    plan.PriceCents - discount,
	})
}

// ==========================================
// Public Announcements & App Releases
// ==========================================

func (s *Server) handleListPublicAnnouncements(c *gin.Context) {
	var anns []model.Announcement
	_ = s.db.Where("enabled = ?", true).Order("id desc").Limit(10).Find(&anns).Error
	c.JSON(http.StatusOK, gin.H{"announcements": anns})
}

func normalizeReleaseArch(raw string) string {
	switch strings.ToLower(strings.TrimSpace(raw)) {
	case "arm64", "aarch64", "apple", "apple-silicon", "m1", "m2", "m3", "m4":
		return "arm64"
	case "x64", "x86_64", "amd64", "intel":
		return "x64"
	case "universal":
		return "universal"
	default:
		return strings.ToLower(strings.TrimSpace(raw))
	}
}

func releaseArchCandidates(norm string) []string {
	switch norm {
	case "arm64":
		return []string{"arm64", "aarch64", "apple"}
	case "x64":
		return []string{"x64", "x86_64", "amd64", "intel"}
	case "universal":
		return []string{"universal"}
	default:
		if norm == "" {
			return nil
		}
		return []string{norm}
	}
}

// unpublishSiblingReleases keeps only one live release per platform, except macOS
// which keeps one live release per CPU architecture (arm64 and x64) simultaneously.
func (s *Server) unpublishSiblingReleases(rel model.AppRelease) {
	if !rel.Published {
		return
	}
	if rel.Platform == "macos" {
		norm := normalizeReleaseArch(rel.Arch)
		if norm == "arm64" || norm == "x64" {
			cands := releaseArchCandidates(norm)
			_ = s.db.Model(&model.AppRelease{}).
				Where("platform = ? AND id <> ? AND published = ? AND (LOWER(arch) IN ? OR LOWER(arch) = 'universal')", rel.Platform, rel.ID, true, cands).
				Update("published", false).Error
			return
		}
	}
	_ = s.db.Model(&model.AppRelease{}).
		Where("platform = ? AND id <> ? AND published = ?", rel.Platform, rel.ID, true).
		Update("published", false).Error
}

func (s *Server) handleLatestRelease(c *gin.Context) {
	c.Header("Cache-Control", "no-store")
	platform := strings.ToLower(strings.TrimSpace(c.Query("platform")))
	arch := normalizeReleaseArch(c.Query("arch"))
	if platform == "" {
		// Return latest published release for each of the 5 platforms (canonical arm64 preferred on macOS).
		platforms := []string{"windows", "macos", "android", "ios", "harmony"}
		out := make([]model.AppRelease, 0, len(platforms))
		for _, p := range platforms {
			var rel model.AppRelease
			q := s.db.Where("platform = ? AND published = ?", p, true)
			if p == "macos" {
				q = q.Order("version_code desc, CASE WHEN LOWER(arch) IN ('arm64','aarch64','apple') THEN 0 WHEN LOWER(arch) = 'universal' THEN 1 ELSE 2 END, id desc")
			} else {
				q = q.Order("version_code desc, id desc")
			}
			if err := q.First(&rel).Error; err == nil {
				out = append(out, rel)
			}
		}
		c.JSON(http.StatusOK, gin.H{"releases": out})
		return
	}

	var rel model.AppRelease
	found := false
	if arch != "" {
		if cands := releaseArchCandidates(arch); len(cands) > 0 {
			if err := s.db.Where("platform = ? AND published = ? AND LOWER(arch) IN ?", platform, true, cands).
				Order("version_code desc, id desc").First(&rel).Error; err == nil {
				found = true
			}
		}
		if !found {
			if err := s.db.Where("platform = ? AND published = ? AND LOWER(arch) = ?", platform, true, "universal").
				Order("version_code desc, id desc").First(&rel).Error; err == nil {
				found = true
			}
		}
		// Never silently serve the wrong macOS CPU binary (e.g. arm64 DMG to an Intel Mac).
		if !found && platform == "macos" && (arch == "arm64" || arch == "x64") {
			c.JSON(http.StatusNotFound, gin.H{"error": "no published macos release for arch: " + arch})
			return
		}
	}
	if !found {
		q := s.db.Where("platform = ? AND published = ?", platform, true)
		if platform == "macos" {
			q = q.Order("version_code desc, CASE WHEN LOWER(arch) IN ('arm64','aarch64','apple') THEN 0 WHEN LOWER(arch) = 'universal' THEN 1 ELSE 2 END, id desc")
		} else {
			q = q.Order("version_code desc, id desc")
		}
		if err := q.First(&rel).Error; err != nil {
			c.JSON(http.StatusNotFound, gin.H{"error": "no published release for platform"})
			return
		}
	}
	curCode, _ := strconv.Atoi(c.Query("current_code"))
	c.JSON(http.StatusOK, gin.H{
		"release":    rel,
		"has_update": curCode > 0 && rel.VersionCode > curCode,
	})
}

// ==========================================
// Client Tickets
// ==========================================

func (s *Server) handleCreateTicket(c *gin.Context) {
	var req struct {
		Subject  string `json:"subject" binding:"required"`
		Category string `json:"category"`
		Message  string `json:"message" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Category == "" {
		req.Category = "connection"
	}
	uid := currentUID(c)
	ticket := model.Ticket{
		UserID:   uid,
		Subject:  req.Subject,
		Category: req.Category,
		Status:   "open",
	}
	if err := s.db.Create(&ticket).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	reply := model.TicketReply{
		TicketID: ticket.ID,
		SenderID: uid,
		IsAdmin:  false,
		Message:  req.Message,
	}
	_ = s.db.Create(&reply).Error
	ticket.Replies = []model.TicketReply{reply}
	c.JSON(http.StatusCreated, gin.H{"ticket": ticket})
}

func (s *Server) handleListMyTickets(c *gin.Context) {
	var tickets []model.Ticket
	_ = s.db.Preload("Replies").Where("user_id = ?", currentUID(c)).Order("id desc").Limit(30).Find(&tickets).Error
	c.JSON(http.StatusOK, gin.H{"tickets": tickets})
}

func (s *Server) handleReplyMyTicket(c *gin.Context) {
	tid, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid ticket id"})
		return
	}
	var ticket model.Ticket
	if err := s.db.Where("id = ? AND user_id = ?", uint(tid), currentUID(c)).First(&ticket).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "ticket not found"})
		return
	}
	var req struct {
		Message string `json:"message" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	reply := model.TicketReply{
		TicketID: ticket.ID,
		SenderID: currentUID(c),
		IsAdmin:  false,
		Message:  req.Message,
	}
	_ = s.db.Create(&reply).Error
	ticket.Status = "open"
	_ = s.db.Save(&ticket).Error
	c.JSON(http.StatusCreated, gin.H{"reply": reply})
}

// ==========================================
// Channel Agent Portal API (/api/v1/agent-portal/*)
// ==========================================

func (s *Server) handleAgentPortalOverview(c *gin.Context) {
	ov, err := s.affiliate.GetAgentOverview(currentUID(c))
	if err != nil {
		c.JSON(http.StatusForbidden, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, ov)
}

func (s *Server) handleAgentPortalCommissions(c *gin.Context) {
	var ledgers []model.CommissionLedger
	_ = s.db.Where("beneficiary_id = ?", currentUID(c)).Order("id desc").Limit(100).Find(&ledgers).Error
	c.JSON(http.StatusOK, gin.H{"commissions": ledgers})
}

func (s *Server) handleAgentPortalReferrals(c *gin.Context) {
	var refs []model.User
	_ = s.db.Preload("Subscription").Where("referrer_id = ?", currentUID(c)).Order("id desc").Limit(100).Find(&refs).Error
	c.JSON(http.StatusOK, gin.H{"referrals": refs})
}

func (s *Server) handleAgentPortalListWithdrawals(c *gin.Context) {
	var list []model.WithdrawalRequest
	_ = s.db.Where("agent_user_id = ?", currentUID(c)).Order("id desc").Limit(50).Find(&list).Error
	c.JSON(http.StatusOK, gin.H{"withdrawals": list})
}

func (s *Server) handleAgentPortalRequestWithdrawal(c *gin.Context) {
	var req struct {
		AmountCents   int64  `json:"amount_cents" binding:"required"`
		PayoutMethod  string `json:"payout_method" binding:"required"`
		PayoutAccount string `json:"payout_account" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	wr, err := s.affiliate.RequestWithdrawal(currentUID(c), req.AmountCents, req.PayoutMethod, req.PayoutAccount)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"withdrawal": wr})
}

// ==========================================
// Admin Commercial Operations (Agents, Withdrawals, Coupons, Announcements, Tickets, Releases)
// ==========================================

func (s *Server) handleAdminListAgents(c *gin.Context) {
	var profiles []model.AgentProfile
	_ = s.db.Order("id desc").Find(&profiles).Error
	c.JSON(http.StatusOK, gin.H{"agents": profiles})
}

func (s *Server) handleAdminUpsertAgent(c *gin.Context) {
	var req struct {
		UserID            uint   `json:"user_id" binding:"required"`
		ChannelCode       string `json:"channel_code"`
		CommissionRateBps int    `json:"commission_rate_bps"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ap, err := s.affiliate.EnsureAgentProfile(req.UserID, req.ChannelCode, req.CommissionRateBps)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"agent": ap})
}

func (s *Server) handleAdminSettleCommissions(c *gin.Context) {
	var req struct {
		ForceAll bool `json:"force_all"`
	}
	_ = c.ShouldBindJSON(&req)
	count, err := s.affiliate.SettleMatureCommissions(req.ForceAll)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"settled_count": count})
}

func (s *Server) handleAdminListWithdrawals(c *gin.Context) {
	var list []model.WithdrawalRequest
	_ = s.db.Order("id desc").Limit(100).Find(&list).Error
	c.JSON(http.StatusOK, gin.H{"withdrawals": list})
}

func (s *Server) handleAdminReviewWithdrawal(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid id"})
		return
	}
	var req struct {
		Decision string `json:"decision" binding:"required"`
		Note     string `json:"note"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	wr, err := s.affiliate.ReviewWithdrawal(uint(id), req.Decision, req.Note)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"withdrawal": wr})
}

func (s *Server) handleAdminListCoupons(c *gin.Context) {
	var list []model.Coupon
	_ = s.db.Order("id desc").Find(&list).Error
	c.JSON(http.StatusOK, gin.H{"coupons": list})
}

func (s *Server) handleAdminCreateCoupon(c *gin.Context) {
	var req struct {
		Code          string `json:"code" binding:"required"`
		Name          string `json:"name" binding:"required"`
		DiscountType  string `json:"discount_type" binding:"required"`
		DiscountValue int64  `json:"discount_value" binding:"required"`
		MinOrderCents int64  `json:"min_order_cents"`
		MaxUses       int    `json:"max_uses"`
		BoundAgentID  *uint  `json:"bound_agent_id"`
		ValidDays     int    `json:"valid_days"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.MaxUses <= 0 {
		req.MaxUses = 1000
	}
	if req.ValidDays <= 0 {
		req.ValidDays = 90
	}
	if req.BoundAgentID != nil && *req.BoundAgentID > 0 {
		var ap model.AgentProfile
		if err := s.db.Where("user_id = ? AND status = ?", *req.BoundAgentID, "active").First(&ap).Error; err != nil {
			c.JSON(http.StatusBadRequest, gin.H{"error": "bound_agent_id does not match an active agent"})
			return
		}
	}
	exp := time.Now().UTC().Add(time.Duration(req.ValidDays) * 24 * time.Hour)
	coupon := model.Coupon{
		Code:          strings.ToUpper(strings.TrimSpace(req.Code)),
		Name:          req.Name,
		DiscountType:  req.DiscountType,
		DiscountValue: req.DiscountValue,
		MinOrderCents: req.MinOrderCents,
		MaxUses:       req.MaxUses,
		BoundAgentID:  req.BoundAgentID,
		ExpireAt:      &exp,
		Enabled:       true,
	}
	if err := s.db.Create(&coupon).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"coupon": coupon})
}

func (s *Server) handleAdminToggleCoupon(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid coupon id"})
		return
	}
	var req struct {
		Enabled bool `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	var coupon model.Coupon
	if err := s.db.First(&coupon, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "coupon not found"})
		return
	}
	coupon.Enabled = req.Enabled
	_ = s.db.Save(&coupon).Error
	c.JSON(http.StatusOK, gin.H{"coupon": coupon})
}

func (s *Server) handleAdminListAnnouncements(c *gin.Context) {
	var list []model.Announcement
	_ = s.db.Order("id desc").Find(&list).Error
	c.JSON(http.StatusOK, gin.H{"announcements": list})
}

func (s *Server) handleAdminCreateAnnouncement(c *gin.Context) {
	var req struct {
		Title   string `json:"title" binding:"required"`
		Content string `json:"content" binding:"required"`
		Popup   bool   `json:"popup"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	ann := model.Announcement{
		Title:   req.Title,
		Content: req.Content,
		Popup:   req.Popup,
		Enabled: true,
	}
	if err := s.db.Create(&ann).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"announcement": ann})
}

func (s *Server) handleAdminDeleteAnnouncement(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid announcement id"})
		return
	}
	_ = s.db.Delete(&model.Announcement{}, uint(id)).Error
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (s *Server) handleAdminListTickets(c *gin.Context) {
	var list []model.Ticket
	_ = s.db.Preload("Replies").Order("id desc").Limit(100).Find(&list).Error
	c.JSON(http.StatusOK, gin.H{"tickets": list})
}

func (s *Server) handleAdminReplyTicket(c *gin.Context) {
	tid, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid ticket id"})
		return
	}
	var ticket model.Ticket
	if err := s.db.First(&ticket, uint(tid)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "ticket not found"})
		return
	}
	var req struct {
		Message string `json:"message" binding:"required"`
		Status  string `json:"status"` // answered | closed
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	reply := model.TicketReply{
		TicketID: ticket.ID,
		SenderID: currentUID(c),
		IsAdmin:  true,
		Message:  req.Message,
	}
	_ = s.db.Create(&reply).Error
	if req.Status == "closed" {
		ticket.Status = "closed"
	} else {
		ticket.Status = "answered"
	}
	_ = s.db.Save(&ticket).Error
	c.JSON(http.StatusCreated, gin.H{"reply": reply, "ticket": ticket})
}

func (s *Server) handleAdminListReleases(c *gin.Context) {
	var list []model.AppRelease
	_ = s.db.Order("platform asc, version_code desc").Find(&list).Error
	c.JSON(http.StatusOK, gin.H{"releases": list})
}

func (s *Server) handleAdminCreateRelease(c *gin.Context) {
	var req model.AppRelease
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.ID = 0
	req.Platform = strings.ToLower(strings.TrimSpace(req.Platform))
	if req.Platform == "" || req.Version == "" || req.DownloadURL == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "platform, version, and download_url are required"})
		return
	}
	if err := s.db.Create(&req).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	// Guarantee only ONE live release per platform (or per CPU arch on macOS).
	s.unpublishSiblingReleases(req)
	c.JSON(http.StatusCreated, gin.H{"release": req})
}
