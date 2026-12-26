package api

import (
	"crypto/subtle"
	"net"
	"net/http"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/crypto"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/service"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

type Server struct {
	cfg       *config.Config
	db        *gorm.DB
	state     store.StateStore
	signer    *crypto.Signer
	auth      *service.AuthService
	billing   *service.BillingService
	affiliate *service.AffiliateService
	connect   *service.ConnectService
	poller    *service.PoolPoller
	settings  *service.SettingsService
	mail      *service.MailService
	aiOps     *service.AIOpsService
	analytics *service.AnalyticsService
}

func NewServer(
	cfg *config.Config,
	db *gorm.DB,
	state store.StateStore,
	signer *crypto.Signer,
	auth *service.AuthService,
	billing *service.BillingService,
	affiliate *service.AffiliateService,
	connect *service.ConnectService,
	poller *service.PoolPoller,
) *Server {
	settingsSvc := service.NewSettingsService(db, cfg)
	if auth != nil && state != nil {
		auth.SetStateStore(state)
	}
	if billing != nil {
		if payCfg := settingsSvc.GetPaymentConfig(true); payCfg.HasSaved {
			billing.ApplyPaymentConfig(payCfg)
		}
	}
	mailSvc := service.NewMailService(db, settingsSvc)
	aiOpsSvc := service.NewAIOpsService(db, cfg, settingsSvc, poller)
	analyticsSvc := service.NewAnalyticsService(db, state)
	return &Server{
		cfg:       cfg,
		db:        db,
		state:     state,
		signer:    signer,
		auth:      auth,
		billing:   billing,
		affiliate: affiliate,
		connect:   connect,
		poller:    poller,
		settings:  settingsSvc,
		mail:      mailSvc,
		aiOps:     aiOpsSvc,
		analytics: analyticsSvc,
	}
}

func (s *Server) Settings() *service.SettingsService { return s.settings }
func (s *Server) Mail() *service.MailService         { return s.mail }
func (s *Server) AIOps() *service.AIOpsService       { return s.aiOps }

func (s *Server) Router() *gin.Engine {
	if s.cfg.AppEnv == "production" {
		gin.SetMode(gin.ReleaseMode)
	}
	r := gin.New()
	r.Use(gin.Recovery())
	r.Use(s.corsMiddleware())

	r.GET("/healthz", func(c *gin.Context) {
		c.JSON(http.StatusOK, gin.H{
			"status":           "ok",
			"service":          "swiftbird-control-plane",
			"db_driver":        s.cfg.DBDriver,
			"state_backend":    s.state.BackendName(),
			"payment_channels": s.billing.PaymentChannels(),
			"timestamp":        time.Now().UTC().Unix(),
		})
	})
	r.GET("/metrics", s.handleMetrics)
	r.GET("/downloads/:filename", s.handlePublicDownloadRelease)
	r.HEAD("/downloads/:filename", s.handlePublicDownloadRelease)
	rulesHandler := func(c *gin.Context) {
		name := filepath.Base(c.Param("filename"))
		if !strings.HasSuffix(name, ".srs") {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		target := filepath.Join("data", "rules", name)
		if _, err := os.Stat(target); err != nil {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		c.Header("Cache-Control", "public, max-age=86400")
		c.File(target)
	}
	r.GET("/rules/:filename", rulesHandler)
	r.HEAD("/rules/:filename", rulesHandler)

	v1 := r.Group("/api/v1")
	{
		// Public bootstrap, catalog, failover manifest, webhooks & auth
		v1.GET("/bootstrap", s.handleBootstrap)
		v1.GET("/failover-manifest", s.handleFailoverManifest)
		v1.GET("/plans", s.handleListPlans)
		v1.GET("/announcements", s.handleListPublicAnnouncements)
		v1.GET("/releases/latest", s.handleLatestRelease)
		v1.POST("/coupons/validate", s.handleValidateCoupon)
		v1.POST("/webhooks/:channel", s.handlePaymentWebhook)

		v1.POST("/auth/guest", s.handleGuestAuth)
		v1.POST("/auth/email", s.handleUnifiedEmailAuth)
		v1.POST("/auth/email/send-code", s.handleSendEmailCode)
		v1.POST("/auth/password/send-code", s.handleSendPasswordResetCode)
		v1.POST("/auth/password/reset", s.handleResetPassword)
		v1.POST("/auth/register", s.handleRegisterEmail)
		v1.POST("/auth/login", s.handleLoginEmail)

		// Authenticated client routes
		authed := v1.Group("")
		authed.Use(s.authMiddleware())
		{
			authed.GET("/me", s.handleGetMe)
			authed.POST("/auth/bind-email", s.handleBindEmail)
			authed.GET("/devices", s.handleListMyDevices)
			authed.DELETE("/devices/:device_uid", s.handleKickMyDevice)

			authed.POST("/redeem", s.handleRedeemCode)
			authed.POST("/orders", s.handleCreateOrder)
			authed.GET("/orders", s.handleListMyOrders)
			authed.GET("/orders/:order_no", s.handleGetMyOrder)
			authed.POST("/orders/:order_no/sandbox-pay", s.handleSandboxPayOrder)
			authed.POST("/billing/portal", s.handleCreateBillingPortal)

			authed.GET("/tickets", s.handleListMyTickets)
			authed.POST("/tickets", s.handleCreateTicket)
			authed.POST("/tickets/:id/replies", s.handleReplyMyTicket)

			authed.GET("/nodes", s.handleListNodes)
			authed.POST("/connect/acquire", s.handleAcquireConnection)
			authed.POST("/connect/heartbeat", s.handleConnectionHeartbeat)
			authed.POST("/connect/disconnect", s.handleDisconnect)
		}

		// Channel Agent Portal API
		agentPortal := v1.Group("/agent-portal")
		agentPortal.Use(s.authMiddleware(), s.requireAnyRole("agent", "admin"))
		{
			agentPortal.GET("/overview", s.handleAgentPortalOverview)
			agentPortal.GET("/commissions", s.handleAgentPortalCommissions)
			agentPortal.GET("/referrals", s.handleAgentPortalReferrals)
			agentPortal.GET("/withdrawals", s.handleAgentPortalListWithdrawals)
			agentPortal.POST("/withdrawals", s.handleAgentPortalRequestWithdrawal)
		}

		// Node Agent internal API
		agent := v1.Group("/agent")
		agent.Use(s.nodeAgentAuthMiddleware())
		{
			agent.POST("/heartbeat", s.handleAgentHeartbeat)
			agent.POST("/traffic", s.handleAgentTrafficReport)
		}

		// Admin Management API
		admin := v1.Group("/admin")
		if s.cfg.AdminLoopbackOnly {
			admin.Use(loopbackOnlyMiddleware())
		}
		admin.Use(s.authMiddleware(), s.requireAnyRole("admin"))
		{
			admin.GET("/dashboard", s.handleAdminDashboard)
			admin.GET("/analytics", s.handleAdminAnalytics)
			admin.POST("/change-password", s.handleAdminChangePassword)
			admin.POST("/change-email", s.handleAdminChangeEmail)
			admin.GET("/users", s.handleAdminListUsers)
			admin.PATCH("/users/:id/subscription", s.handleAdminUpdateSubscription)
			admin.PATCH("/users/:id/status", s.handleAdminUpdateUserStatus)

			admin.GET("/node-groups", s.handleAdminListNodeGroups)
			admin.GET("/nodes", s.handleAdminListNodes)
			admin.POST("/nodes", s.handleAdminCreateNode)
			admin.PATCH("/nodes/:id", s.handleAdminUpdateNode)
			admin.DELETE("/nodes/:id", s.handleAdminDeleteNode)
			admin.GET("/nodes/:id/install-command", s.handleAdminGetNodeInstallCommand)

			admin.GET("/vps-offers", s.handleAdminListVpsOffers)
			admin.POST("/vps-offers", s.handleAdminCreateVpsOffer)
			admin.PATCH("/vps-offers/:id", s.handleAdminUpdateVpsOffer)
			admin.DELETE("/vps-offers/:id", s.handleAdminDeleteVpsOffer)
			admin.POST("/vps-offers/:id/poll", s.handleAdminPollSingleVpsOffer)
			admin.POST("/vps-offers/:id/provision-node", s.handleAdminProvisionNodeFromOffer)
			admin.POST("/poller/run", s.handleAdminRunPoller)
			admin.GET("/poller/status", s.handleAdminPollerStatus)

			admin.GET("/plans", s.handleAdminListPlans)
			admin.POST("/plans", s.handleAdminCreatePlan)
			admin.PATCH("/plans/:id", s.handleAdminUpdatePlan)

			admin.GET("/redemption-codes", s.handleAdminListRedemptionCodes)
			admin.POST("/redemption-codes/batch", s.handleAdminGenerateRedemptionBatch)

			admin.GET("/orders", s.handleAdminListOrders)
			admin.POST("/orders/:order_no/refund", s.handleAdminRefundOrder)

			admin.GET("/online-sessions", s.handleAdminListOnlineSessions)
			admin.POST("/online-sessions/kick", s.handleAdminKickOnlineSession)

			admin.GET("/agents", s.handleAdminListAgents)
			admin.POST("/agents", s.handleAdminUpsertAgent)
			admin.POST("/commissions/settle", s.handleAdminSettleCommissions)
			admin.GET("/withdrawals", s.handleAdminListWithdrawals)
			admin.POST("/withdrawals/:id/review", s.handleAdminReviewWithdrawal)

			admin.GET("/coupons", s.handleAdminListCoupons)
			admin.POST("/coupons", s.handleAdminCreateCoupon)
			admin.PATCH("/coupons/:id", s.handleAdminToggleCoupon)
			admin.GET("/announcements", s.handleAdminListAnnouncements)
			admin.POST("/announcements", s.handleAdminCreateAnnouncement)
			admin.DELETE("/announcements/:id", s.handleAdminDeleteAnnouncement)
			admin.GET("/tickets", s.handleAdminListTickets)
			admin.POST("/tickets/:id/replies", s.handleAdminReplyTicket)
			admin.GET("/releases", s.handleAdminListReleases)
			admin.POST("/releases", s.handleAdminCreateRelease)
			admin.PATCH("/releases/:id", s.handleAdminUpdateRelease)
			admin.DELETE("/releases/:id", s.handleAdminDeleteRelease)
			admin.POST("/releases/upload", s.handleAdminUploadReleasePackage)
			admin.GET("/audit-rules", s.handleAdminListAuditRules)
			admin.POST("/audit-rules", s.handleAdminCreateAuditRule)
			admin.PATCH("/audit-rules/:id", s.handleAdminToggleAuditRule)
			admin.DELETE("/audit-rules/:id", s.handleAdminDeleteAuditRule)

			admin.GET("/settings", s.handleAdminGetSettings)
			admin.PUT("/settings/smtp", s.handleAdminSaveSMTP)
			admin.POST("/settings/smtp/test", s.handleAdminTestSMTP)
			admin.PUT("/settings/ai", s.handleAdminSaveAI)
			admin.POST("/settings/ai/test", s.handleAdminTestAI)
			admin.PUT("/settings/payment", s.handleAdminSavePayment)

			admin.GET("/ai-ops/overview", s.handleAdminAIOpsOverview)
			admin.POST("/ai-ops/patrol", s.handleAdminAIOpsPatrol)
			admin.POST("/ai-ops/actions/:id/execute", s.handleAdminAIOpsExecute)
			admin.POST("/ai-ops/actions/:id/dismiss", s.handleAdminAIOpsDismiss)
			admin.POST("/ai-ops/chat", s.handleAdminAIOpsChat)
			admin.POST("/ai-ops/ssh-deploy", s.handleAdminAIOpsSSHDeploy)
			admin.GET("/ai-ops/deploy-jobs", s.handleAdminAIOpsListDeployJobs)
			admin.GET("/ai-ops/deploy-jobs/:id", s.handleAdminAIOpsGetDeployJob)
		}
	}

	// Optional embedded static consoles (ultra-light single-binary production deployment)
	if s.cfg.AdminDistDir != "" {
		var adminGuard gin.HandlerFunc
		if s.cfg.AdminLoopbackOnly {
			adminGuard = loopbackOnlyMiddleware()
		}
		mountSPA(r, "/admin", s.cfg.AdminDistDir, adminGuard)
		if adminGuard != nil {
			r.GET("/", adminGuard, func(c *gin.Context) {
				c.Redirect(http.StatusTemporaryRedirect, "/admin/")
			})
		} else {
			r.GET("/", func(c *gin.Context) {
				c.Redirect(http.StatusTemporaryRedirect, "/admin/")
			})
		}
	}
	if s.cfg.AgentDistDir != "" {
		mountSPA(r, "/agent", s.cfg.AgentDistDir, nil)
	}

	return r
}

func loopbackOnlyMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		if strings.TrimSpace(c.GetHeader("X-Forwarded-For")) != "" || strings.TrimSpace(c.GetHeader("X-Real-IP")) != "" {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		host, _, err := net.SplitHostPort(c.Request.RemoteAddr)
		if err != nil {
			host = c.Request.RemoteAddr
		}
		ip := net.ParseIP(strings.TrimSpace(host))
		if ip == nil || !ip.IsLoopback() {
			c.AbortWithStatus(http.StatusNotFound)
			return
		}
		c.Next()
	}
}

func mountSPA(r *gin.Engine, prefix, distDir string, guard gin.HandlerFunc) {
	cleanDir, err := filepath.Abs(distDir)
	if err != nil {
		return
	}
	indexPath := filepath.Join(cleanDir, "index.html")
	if _, err := os.Stat(indexPath); err != nil {
		return
	}
	redirectHandler := func(c *gin.Context) {
		c.Redirect(http.StatusMovedPermanently, prefix+"/")
	}
	fileHandler := func(c *gin.Context) {
		rel := strings.TrimPrefix(c.Param("filepath"), "/")
		if rel == "" {
			c.Header("Cache-Control", "no-cache")
			c.File(indexPath)
			return
		}
		target := filepath.Clean(filepath.Join(cleanDir, rel))
		if !strings.HasPrefix(target, cleanDir+string(filepath.Separator)) {
			c.AbortWithStatus(http.StatusForbidden)
			return
		}
		if fi, err := os.Stat(target); err == nil && !fi.IsDir() {
			if strings.HasPrefix(rel, "assets/") {
				c.Header("Cache-Control", "public, max-age=31536000, immutable")
			}
			c.File(target)
			return
		}
		c.Header("Cache-Control", "no-cache")
		c.File(indexPath)
	}
	if guard != nil {
		r.GET(prefix, guard, redirectHandler)
		r.GET(prefix+"/*filepath", guard, fileHandler)
	} else {
		r.GET(prefix, redirectHandler)
		r.GET(prefix+"/*filepath", fileHandler)
	}
}

func originAllowed(origin string, patterns []string) bool {
	for _, p := range patterns {
		if p == "*" || p == origin {
			return true
		}
		if strings.HasPrefix(p, "https://*.") && strings.HasPrefix(origin, "https://") {
			suffix := strings.TrimPrefix(p, "https://*")
			if strings.HasSuffix(origin, suffix) && len(origin) > len("https://")+len(suffix) {
				return true
			}
		}
	}
	return false
}

func (s *Server) corsMiddleware() gin.HandlerFunc {
	patterns := s.cfg.CORSAllowOrigins
	return func(c *gin.Context) {
		origin := c.GetHeader("Origin")
		if origin != "" {
			if originAllowed(origin, patterns) || s.cfg.AppEnv != "production" {
				c.Header("Access-Control-Allow-Origin", origin)
				c.Header("Access-Control-Allow-Credentials", "true")
				c.Header("Access-Control-Allow-Headers", "Authorization, Content-Type, X-Device-UID, X-Agent-Token")
				c.Header("Access-Control-Allow-Methods", "GET, POST, PUT, PATCH, DELETE, OPTIONS")
			}
		}
		if c.Request.Method == http.MethodOptions {
			c.AbortWithStatus(http.StatusNoContent)
			return
		}
		c.Next()
	}
}

func (s *Server) authMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		raw := c.GetHeader("Authorization")
		if !strings.HasPrefix(raw, "Bearer ") {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "missing bearer token"})
			return
		}
		claims, err := s.auth.ParseToken(strings.TrimSpace(strings.TrimPrefix(raw, "Bearer ")))
		if err != nil {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid or expired token"})
			return
		}
		if !s.auth.ValidateSessionToken(claims.UserID, claims.DeviceUID, claims.SessionID) {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{
				"code":  "SESSION_KICKED",
				"error": "该账号已在其他设备登录，当前登录已下线",
			})
			return
		}
		c.Set("uid", claims.UserID)
		c.Set("role", claims.Role)
		c.Next()
	}
}

func (s *Server) requireAnyRole(roles ...string) gin.HandlerFunc {
	allowed := make(map[string]struct{}, len(roles))
	for _, r := range roles {
		allowed[r] = struct{}{}
	}
	return func(c *gin.Context) {
		got, _ := c.Get("role")
		roleStr, _ := got.(string)
		if _, ok := allowed[roleStr]; !ok {
			c.AbortWithStatusJSON(http.StatusForbidden, gin.H{"error": "forbidden: insufficient role"})
			return
		}
		c.Next()
	}
}

func (s *Server) nodeAgentAuthMiddleware() gin.HandlerFunc {
	return func(c *gin.Context) {
		tok := c.GetHeader("X-Agent-Token")
		if tok == "" {
			raw := c.GetHeader("Authorization")
			tok = strings.TrimSpace(strings.TrimPrefix(raw, "Bearer "))
		}
		if subtle.ConstantTimeCompare([]byte(tok), []byte(s.cfg.NodeAgentSharedSecret)) != 1 {
			c.AbortWithStatusJSON(http.StatusUnauthorized, gin.H{"error": "invalid node agent credentials"})
			return
		}
		c.Next()
	}
}

func currentUID(c *gin.Context) uint {
	v, _ := c.Get("uid")
	uid, _ := v.(uint)
	return uid
}
