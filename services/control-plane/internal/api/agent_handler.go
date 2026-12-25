package api

import (
	"log"
	"net/http"
	"time"

	"github.com/gin-gonic/gin"
	"gorm.io/gorm"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/service"
)

func (s *Server) handleAgentHeartbeat(c *gin.Context) {
	var req struct {
		NodeUID     string `json:"node_uid" binding:"required"`
		LoadPercent int    `json:"load_percent"`
		OnlineUsers int    `json:"online_users"`
		HealthScore int    `json:"health_score"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var node model.Node
	if err := s.db.Where("node_uid = ?", req.NodeUID).First(&node).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "node_uid not registered"})
		return
	}

	now := time.Now().UTC()
	node.LoadPercent = req.LoadPercent
	node.OnlineUsers = req.OnlineUsers
	if req.HealthScore > 0 && req.HealthScore <= 100 {
		node.HealthScore = req.HealthScore
	}
	node.LastHeartbeatAt = &now
	if node.Status == "offline" {
		node.Status = "online"
	}
	_ = s.db.Save(&node).Error
	service.RecordNodeHourlyHeartbeat(s.db, &node)

	creds, _ := s.state.ListNodeActiveCredentials(c.Request.Context(), req.NodeUID)
	kicks, _ := s.state.PopNodeKicks(c.Request.Context(), req.NodeUID)

	var auditRules []model.AuditRule
	_ = s.db.Where("enabled = ?", true).Find(&auditRules).Error

	c.JSON(http.StatusOK, gin.H{
		"node_uid":           node.NodeUID,
		"endpoints_json":     node.EndpointsJSON,
		"active_credentials": creds,
		"kick_session_ids":   kicks,
		"audit_rules":        auditRules,
		"server_time":        now.Unix(),
	})
}

func (s *Server) handleAgentTrafficReport(c *gin.Context) {
	var req struct {
		NodeUID string `json:"node_uid" binding:"required"`
		Records []struct {
			UserID        uint  `json:"user_id" binding:"required"`
			UploadBytes   int64 `json:"upload_bytes"`
			DownloadBytes int64 `json:"download_bytes"`
		} `json:"records" binding:"required"`
	}
	if err := c.ShouldBindJSON(&req); err != nil {
		c.JSON(http.StatusBadRequest, gin.H{"error": err.Error()})
		return
	}

	var node model.Node
	if err := s.db.Where("node_uid = ?", req.NodeUID).First(&node).Error; err != nil {
		c.JSON(http.StatusNotFound, gin.H{"error": "node_uid not registered"})
		return
	}
	multiplier := node.TrafficMultiplier
	if multiplier <= 0 {
		multiplier = 1.0
	}

	applied := 0
	var nodeTotalDelta, nodeUpDelta, nodeDownDelta int64
	for _, rec := range req.Records {
		if rec.UploadBytes > 0 {
			nodeUpDelta += rec.UploadBytes
		}
		if rec.DownloadBytes > 0 {
			nodeDownDelta += rec.DownloadBytes
		}
		rawBytes := rec.UploadBytes + rec.DownloadBytes
		if rawBytes > 0 {
			nodeTotalDelta += rawBytes
		}
		delta := int64(float64(rawBytes) * multiplier)
		if delta <= 0 {
			continue
		}
		res := s.db.Model(&model.Subscription{}).
			Where("user_id = ?", rec.UserID).
			UpdateColumn("traffic_used_bytes", gorm.Expr("traffic_used_bytes + ?", delta))
		if res.Error == nil && res.RowsAffected > 0 {
			applied++
		}
	}

	// Track node monthly traffic & auto-throttle/isolate before cloud provider overage billing
	throttled := false
	if nodeTotalDelta > 0 {
		node.MonthlyTrafficUsedBytes += nodeTotalDelta
		if node.MonthlyTrafficCapBytes > 0 {
			pct := int(node.MonthlyTrafficUsedBytes * 100 / node.MonthlyTrafficCapBytes)
			threshold := node.AutoThrottlePct
			if threshold <= 0 || threshold > 100 {
				threshold = 92
			}
			if pct >= threshold {
				if node.Status != "maintenance" {
					log.Printf("[traffic-breaker] node=%s isolated to maintenance: used=%d/%d (%d%% >= %d%%)",
						node.NodeUID, node.MonthlyTrafficUsedBytes, node.MonthlyTrafficCapBytes, pct, threshold)
				}
				node.Status = "maintenance"
				node.HealthScore = 0
				throttled = true
			}
		}
		_ = s.db.Save(&node).Error
		service.RecordNodeHourlyTraffic(s.db, &node, nodeUpDelta, nodeDownDelta)
	}

	c.JSON(http.StatusOK, gin.H{
		"accepted":        applied,
		"node_throttled":  throttled,
		"node_used_bytes": node.MonthlyTrafficUsedBytes,
		"node_status":     node.Status,
	})
}
