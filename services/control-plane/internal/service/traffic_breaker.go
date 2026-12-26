package service

import (
	"log"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
)

const DegradedHealthScoreCap = 40

// ApplyTrafficBreaker enforces a two-stage monthly traffic circuit breaker on a node:
//   - >= AutoThrottlePct (default 92%) and < 100%: soft-degrade to "degraded" with capped HealthScore
//   - >= 100%: hard-isolate to "maintenance" with HealthScore = 0
//
// It never recovers a "maintenance" node back to "degraded" or "online".
func ApplyTrafficBreaker(node *model.Node) (stage string, throttled bool) {
	if node == nil || node.MonthlyTrafficCapBytes <= 0 {
		return "", false
	}
	pct := int(node.MonthlyTrafficUsedBytes * 100 / node.MonthlyTrafficCapBytes)
	threshold := node.AutoThrottlePct
	if threshold <= 0 || threshold > 100 {
		threshold = 92
	}

	if pct >= 100 {
		if node.Status != "maintenance" {
			log.Printf("[traffic-breaker] node=%s isolated to maintenance: used=%d/%d (%d%% >= 100%%)",
				node.NodeUID, node.MonthlyTrafficUsedBytes, node.MonthlyTrafficCapBytes, pct)
		}
		node.Status = "maintenance"
		node.HealthScore = 0
		return "maintenance", true
	}

	if pct >= threshold {
		if node.Status == "maintenance" {
			node.HealthScore = 0
			return "maintenance", true
		}
		prevStatus := node.Status
		node.Status = "degraded"
		if node.HealthScore <= 0 || node.HealthScore > DegradedHealthScoreCap {
			node.HealthScore = DegradedHealthScoreCap
		}
		if prevStatus != "degraded" {
			log.Printf("[traffic-breaker] node=%s degraded: used=%d/%d (%d%% >= %d%%), health_score=%d",
				node.NodeUID, node.MonthlyTrafficUsedBytes, node.MonthlyTrafficCapBytes, pct, threshold, node.HealthScore)
		}
		return "degraded", true
	}

	return "", false
}
