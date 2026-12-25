package api

import (
	"net/http"
	"strconv"
	"strings"

	"github.com/gin-gonic/gin"
)

func (s *Server) handleAdminAnalytics(c *gin.Context) {
	rangeRaw := strings.TrimSuffix(strings.TrimSpace(strings.ToLower(c.DefaultQuery("range", "7d"))), "d")
	rangeDays, err := strconv.Atoi(rangeRaw)
	if err != nil || (rangeDays != 7 && rangeDays != 14 && rangeDays != 30) {
		rangeDays = 7
	}
	tzOffsetMin := 480 // default UTC+8
	if raw := strings.TrimSpace(c.Query("tz_offset")); raw != "" {
		if v, convErr := strconv.Atoi(raw); convErr == nil {
			tzOffsetMin = v
		}
	}
	data, err := s.analytics.GetAnalytics(c.Request.Context(), rangeDays, tzOffsetMin)
	if err != nil {
		c.JSON(http.StatusInternalServerError, gin.H{"error": err.Error()})
		return
	}
	c.JSON(http.StatusOK, data)
}
