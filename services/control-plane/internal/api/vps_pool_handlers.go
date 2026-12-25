package api

import (
	"encoding/json"
	"fmt"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/gin-gonic/gin"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

func (s *Server) handleAdminListVpsOffers(c *gin.Context) {
	var offers []model.VpsOffer
	_ = s.db.Order("monthly_cost_cents asc, id asc").Find(&offers).Error
	c.JSON(http.StatusOK, gin.H{
		"offers":       offers,
		"last_summary": s.poller.LastSummary(),
	})
}

func (s *Server) handleAdminCreateVpsOffer(c *gin.Context) {
	var req model.VpsOffer
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	req.ID = 0
	if strings.TrimSpace(req.Provider) == "" || strings.TrimSpace(req.PlanTitle) == "" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "provider and plan_title are required"})
		return
	}
	if req.Category == "" {
		req.Category = "low_cost"
	}
	if req.BillingCycle == "" {
		if req.MonthlyCostCents == 0 {
			req.BillingCycle = "free"
		} else {
			req.BillingCycle = "monthly"
		}
	}
	if req.PollMode == "" {
		req.PollMode = "http"
	}
	if req.RouteType == "" {
		req.RouteType = "standard"
	}
	if strings.TrimSpace(req.IPChangeCostNote) == "" {
		req.IPChangeCostNote = "按厂商政策"
	}
	if req.CountryCode == "" {
		req.CountryCode = "US"
	}
	if req.StockStatus == "" {
		req.StockStatus = "available"
	}
	if req.PollIntervalMin <= 0 {
		req.PollIntervalMin = 30
	}
	req.Enabled = true
	if err := s.db.Create(&req).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusCreated, gin.H{"offer": req})
}

func (s *Server) handleAdminUpdateVpsOffer(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid offer id"})
		return
	}
	var off model.VpsOffer
	if err := s.db.First(&off, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "offer not found"})
		return
	}
	var req struct {
		Provider               *string `json:"provider"`
		PlanTitle              *string `json:"plan_title"`
		Category               *string `json:"category"`
		BillingCycle           *string `json:"billing_cycle"`
		RouteType              *string `json:"route_type"`
		IPChangeCostNote       *string `json:"ip_change_cost_note"`
		Region                 *string `json:"region"`
		CountryCode            *string `json:"country_code"`
		Specs                  *string `json:"specs"`
		StockStatus            *string `json:"stock_status"`
		MonthlyCostCents       *int64  `json:"monthly_cost_cents"`
		MonthlyTrafficCapBytes *int64  `json:"monthly_traffic_cap_bytes"`
		ApplyURL               *string `json:"apply_url"`
		ConsoleURL             *string `json:"console_url"`
		Authorized             *bool   `json:"authorized"`
		PollURL                *string `json:"poll_url"`
		PollMode               *string `json:"poll_mode"`
		InStockKeyword         *string `json:"in_stock_keyword"`
		OutOfStockKeyword      *string `json:"out_of_stock_keyword"`
		PollIntervalMin        *int    `json:"poll_interval_min"`
		Notes                  *string `json:"notes"`
		Enabled                *bool   `json:"enabled"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Provider != nil && strings.TrimSpace(*req.Provider) != "" {
		off.Provider = strings.TrimSpace(*req.Provider)
	}
	if req.PlanTitle != nil && strings.TrimSpace(*req.PlanTitle) != "" {
		off.PlanTitle = strings.TrimSpace(*req.PlanTitle)
	}
	if req.Category != nil && *req.Category != "" {
		off.Category = *req.Category
	}
	if req.BillingCycle != nil && *req.BillingCycle != "" {
		off.BillingCycle = *req.BillingCycle
	}
	if req.RouteType != nil && *req.RouteType != "" {
		off.RouteType = *req.RouteType
	}
	if req.IPChangeCostNote != nil {
		off.IPChangeCostNote = strings.TrimSpace(*req.IPChangeCostNote)
	}
	if req.Region != nil {
		off.Region = strings.TrimSpace(*req.Region)
	}
	if req.CountryCode != nil && strings.TrimSpace(*req.CountryCode) != "" {
		off.CountryCode = strings.ToUpper(strings.TrimSpace(*req.CountryCode))
	}
	if req.Specs != nil {
		off.Specs = strings.TrimSpace(*req.Specs)
	}
	if req.StockStatus != nil {
		off.StockStatus = *req.StockStatus
	}
	if req.MonthlyCostCents != nil {
		off.MonthlyCostCents = *req.MonthlyCostCents
	}
	if req.MonthlyTrafficCapBytes != nil {
		off.MonthlyTrafficCapBytes = *req.MonthlyTrafficCapBytes
	}
	if req.ApplyURL != nil {
		off.ApplyURL = strings.TrimSpace(*req.ApplyURL)
	}
	if req.ConsoleURL != nil {
		off.ConsoleURL = strings.TrimSpace(*req.ConsoleURL)
	}
	if req.Authorized != nil {
		off.Authorized = *req.Authorized
	}
	if req.PollURL != nil {
		off.PollURL = strings.TrimSpace(*req.PollURL)
	}
	if req.PollMode != nil && *req.PollMode != "" {
		off.PollMode = *req.PollMode
	}
	if req.InStockKeyword != nil {
		off.InStockKeyword = strings.TrimSpace(*req.InStockKeyword)
	}
	if req.OutOfStockKeyword != nil {
		off.OutOfStockKeyword = strings.TrimSpace(*req.OutOfStockKeyword)
	}
	if req.PollIntervalMin != nil && *req.PollIntervalMin > 0 {
		off.PollIntervalMin = *req.PollIntervalMin
	}
	if req.Notes != nil {
		off.Notes = *req.Notes
	}
	if req.Enabled != nil {
		off.Enabled = *req.Enabled
	}
	_ = s.db.Save(&off).Error
	c.JSON(http.StatusOK, gin.H{"offer": off})
}

func (s *Server) handleAdminPollSingleVpsOffer(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid offer id"})
		return
	}
	off, err := s.poller.PollOfferByID(c.Request.Context(), uint(id))
	if err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "offer not found"})
		return
	}
	c.JSON(http.StatusOK, gin.H{"offer": off})
}

func (s *Server) handleAdminDeleteVpsOffer(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid offer id"})
		return
	}
	_ = s.db.Delete(&model.VpsOffer{}, uint(id)).Error
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

// handleAdminProvisionNodeFromOffer creates a ready-to-use Node from a VPS offer in one click
// and returns the exact bash one-liner to deploy swiftbird-node-agent on the VPS.
func (s *Server) handleAdminProvisionNodeFromOffer(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid offer id"})
		return
	}
	var off model.VpsOffer
	if err := s.db.First(&off, uint(id)).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "offer not found"})
		return
	}

	var req struct {
		Host        string `json:"host" binding:"required"`
		Name        string `json:"name"`
		NodeUID     string `json:"node_uid"`
		GroupID     uint   `json:"group_id"`
		CountryCode string `json:"country_code"`
		ExpireDays  int    `json:"expire_days"`
		ProbePort   int    `json:"probe_port"`
		UDPFullCone bool   `json:"udp_full_cone"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	host := strings.TrimSpace(req.Host)
	cc := strings.ToUpper(strings.TrimSpace(req.CountryCode))
	if cc == "" {
		cc = off.CountryCode
	}
	nodeUID := strings.TrimSpace(req.NodeUID)
	if nodeUID == "" {
		nodeUID = fmt.Sprintf("node-%s-%s", strings.ToLower(cc), time.Now().UTC().Format("01021504"))
	}
	name := strings.TrimSpace(req.Name)
	if name == "" {
		name = fmt.Sprintf("%s %s", off.Region, strings.ToUpper(cc))
	}
	groupID := req.GroupID
	if groupID == 0 {
		var g model.NodeGroup
		if err := s.db.Order("sort_order asc").First(&g).Error; err == nil {
			groupID = g.ID
		} else {
			groupID = 1
		}
	}
	port := req.ProbePort
	if port <= 0 {
		port = 443
	}

	eps := []store.ProtocolEndpoint{
		{
			Priority:       1,
			Protocol:       "vless_reality",
			Port:           port,
			SNI:            "www.microsoft.com",
			RealityPubKey:  "REPLACE_WITH_NODE_REALITY_PUBKEY",
			RealityShortID: "6ba85179e30d4fc2",
		},
		{
			Priority:     2,
			Protocol:     "hysteria2",
			Port:         port + 1000,
			SNI:          host,
			ObfsPassword: "swiftbird-hy2-obfs",
		},
		{
			Priority: 3,
			Protocol: "vless_ws_cdn",
			Port:     443,
			SNI:      host,
			CDNHost:  host,
			WSPath:   "/sb-edge-ws",
		},
	}
	epBytes, _ := json.Marshal(eps)

	var exp *time.Time
	if req.ExpireDays > 0 {
		t := time.Now().UTC().Add(time.Duration(req.ExpireDays) * 24 * time.Hour)
		exp = &t
	}

	node := model.Node{
		NodeUID:                nodeUID,
		GroupID:                groupID,
		Name:                   name,
		CountryCode:            cc,
		Region:                 off.Region,
		Provider:               off.Provider,
		MonthlyCostCents:       off.MonthlyCostCents,
		MonthlyTrafficCapBytes: off.MonthlyTrafficCapBytes,
		AutoThrottlePct:        92,
		MaxUserBandwidthMbps:   100,
		RouteType:              off.RouteType,
		UDPFullCone:            req.UDPFullCone,
		SceneTags:              "general,ai",
		Host:                   host,
		ProbePort:              port,
		EndpointsJSON:          string(epBytes),
		TrafficMultiplier:      1.0,
		HealthScore:            96,
		Status:                 "online",
		ExpireAt:               exp,
	}
	if err := s.db.Create(&node).Error; err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	c.JSON(http.StatusCreated, gin.H{
		"node":            node,
		"install_command": s.buildNodeInstallCommand(node.NodeUID),
	})
}

func (s *Server) handleAdminGetNodeInstallCommand(c *gin.Context) {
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
	c.JSON(http.StatusOK, gin.H{
		"node_uid":        node.NodeUID,
		"install_command": s.buildNodeInstallCommand(node.NodeUID),
	})
}

func (s *Server) handleAdminDeleteNode(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid node id"})
		return
	}
	_ = s.db.Delete(&model.Node{}, uint(id)).Error
	c.JSON(http.StatusOK, gin.H{"deleted": true})
}

func (s *Server) handleAdminRunPoller(c *gin.Context) {
	var req struct {
		IncludeOffers bool `json:"include_offers"`
	}
	_ = c.ShouldBindJSON(&req)
	summary := s.poller.RunOnce(c.Request.Context(), req.IncludeOffers)
	c.JSON(http.StatusOK, gin.H{"summary": summary})
}

func (s *Server) handleAdminPollerStatus(c *gin.Context) {
	c.JSON(http.StatusOK, gin.H{"last_summary": s.poller.LastSummary()})
}

func (s *Server) handleAdminUpdateUserStatus(c *gin.Context) {
	id, err := strconv.ParseUint(c.Param("id"), 10, 64)
	if err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": "invalid user id"})
		return
	}
	var req struct {
		Status string `json:"status" binding:"required"` // active | banned
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}
	if req.Status != "active" && req.Status != "banned" {
		c.JSON(http.StatusBadRequest, gin.H{"error": "status must be active or banned"})
		return
	}
	if err := s.db.Model(&model.User{}).Where("id = ?", uint(id)).Update("status", req.Status).Error; err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, gin.H{"updated": true, "status": req.Status})
}

func (s *Server) buildNodeInstallCommand(nodeUID string) string {
	pubURL := s.settings.GetAIConfig(false).ControlPlanePubURL
	if pubURL == "" {
		pubURL = "https://api.your-domain.com"
	}
	return fmt.Sprintf(
		"CONTROL_PLANE_URL=\"%s\" NODE_UID=\"%s\" NODE_AGENT_SHARED_SECRET=\"%s\" REALITY_PRIVATE_KEY=\"$(sing-box generate reality-keypair | awk '/PrivateKey/{print $2}')\" bash deploy/node-install.sh",
		pubURL,
		nodeUID,
		s.cfg.NodeAgentSharedSecret,
	)
}
