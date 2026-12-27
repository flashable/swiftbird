package service

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net"
	"net/http"
	"strconv"
	"strings"
	"sync"
	"time"

	"golang.org/x/crypto/bcrypt"
	"golang.org/x/crypto/ssh"
	"gorm.io/gorm"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
)

type PatrolSummary struct {
	ScannedAt    time.Time `json:"scanned_at"`
	AutonomyMode string    `json:"autonomy_mode"`
	Findings     int       `json:"findings"`
	AutoExecuted int       `json:"auto_executed"`
	PendingCount int       `json:"pending_count"`
	ResolvedOld  int       `json:"resolved_old"`
	UsedLLM      bool      `json:"used_llm"`
}

type AIChatMessage struct {
	Role    string `json:"role"` // user | assistant
	Content string `json:"content"`
}

type SSHDeployRequest struct {
	NodeID     uint   `json:"node_id"`
	Host       string `json:"host" binding:"required"`
	Port       int    `json:"port"`
	Username   string `json:"username"`
	Password   string `json:"password"`
	PrivateKey string `json:"private_key"`
	Command    string `json:"command"`
}

type AIOpsService struct {
	db       *gorm.DB
	cfg      *config.Config
	settings *SettingsService
	poller   *PoolPoller
	mu       sync.RWMutex
	lastRun  *PatrolSummary
}

func NewAIOpsService(db *gorm.DB, cfg *config.Config, settings *SettingsService, poller *PoolPoller) *AIOpsService {
	return &AIOpsService{
		db:       db,
		cfg:      cfg,
		settings: settings,
		poller:   poller,
	}
}

func (a *AIOpsService) LastPatrol() *PatrolSummary {
	a.mu.RLock()
	defer a.mu.RUnlock()
	if a.lastRun == nil {
		return nil
	}
	cp := *a.lastRun
	return &cp
}

func (a *AIOpsService) recordAudit(actor, action, target, summary, detail string, ok bool) {
	_ = a.db.Create(&model.AiOpsAuditLog{
		Actor:     actor,
		Action:    action,
		Target:    target,
		Summary:   summary,
		Detail:    truncateRunes(detail, 2000),
		Success:   ok,
		CreatedAt: time.Now().UTC(),
	}).Error
}

type patrolCandidate struct {
	Fingerprint string
	Category    string
	Severity    string
	RiskLevel   string
	Title       string
	Detail      string
	Suggestion  string
	ActionType  string
	TargetType  string
	TargetID    string
	Payload     map[string]any
}

// RunPatrol inspects nodes, traffic, expirations, tickets, withdrawals, and admin password safety.
func (a *AIOpsService) RunPatrol(ctx context.Context, actor string) PatrolSummary {
	aiCfg := a.settings.GetAIConfig(true)
	now := time.Now().UTC()
	var candidates []patrolCandidate

	// 1. Nodes inspection
	var nodes []model.Node
	_ = a.db.Order("id asc").Find(&nodes).Error
	for _, n := range nodes {
		idStr := strconv.FormatUint(uint64(n.ID), 10)
		isPlaceholder := strings.HasSuffix(strings.ToLower(n.Host), ".example") || n.Host == "127.0.0.1"

		if !isPlaceholder && n.Status == "online" && n.LastHeartbeatAt != nil && now.Sub(*n.LastHeartbeatAt) > 5*time.Minute {
			candidates = append(candidates, patrolCandidate{
				Fingerprint: fmt.Sprintf("node_offline:%d", n.ID),
				Category:    "node",
				Severity:    "critical",
				RiskLevel:   "low",
				Title:       fmt.Sprintf("节点「%s」心跳超时（已失联 %d 分钟）", n.Name, int(now.Sub(*n.LastHeartbeatAt).Minutes())),
				Detail:      fmt.Sprintf("主机 %s:%d 最后心跳 %s，客户端若继续调度到该节点可能连接失败。", n.Host, n.ProbePort, n.LastHeartbeatAt.Format(time.RFC3339)),
				Suggestion:  "建议立即将节点标记为离线（offline），把新连接流量自动切走，待恢复心跳或 SSH 重启后再上线。",
				ActionType:  "set_node_status",
				TargetType:  "node",
				TargetID:    idStr,
				Payload:     map[string]any{"status": "offline"},
			})
		}

		if n.MonthlyTrafficCapBytes > 0 {
			pct := int(n.MonthlyTrafficUsedBytes * 100 / n.MonthlyTrafficCapBytes)
			th := n.AutoThrottlePct
			if th <= 0 || th > 100 {
				th = 95
			}
			if pct >= 100 && n.Status != "maintenance" {
				candidates = append(candidates, patrolCandidate{
					Fingerprint: fmt.Sprintf("node_traffic_full:%d", n.ID),
					Category:    "traffic",
					Severity:    "critical",
					RiskLevel:   "low",
					Title:       fmt.Sprintf("节点「%s」月流量已耗尽（%d%%）", n.Name, pct),
					Detail:      fmt.Sprintf("已用 %d / 上限 %d 字节，继续放行可能产生高额超量账单。", n.MonthlyTrafficUsedBytes, n.MonthlyTrafficCapBytes),
					Suggestion:  "建议自动切换为维护状态（maintenance），待次月重置或更换节点后再恢复。",
					ActionType:  "set_node_status",
					TargetType:  "node",
					TargetID:    idStr,
					Payload:     map[string]any{"status": "maintenance"},
				})
			} else if pct >= th && pct < 100 && n.Status == "online" {
				candidates = append(candidates, patrolCandidate{
					Fingerprint: fmt.Sprintf("node_traffic_warn:%d", n.ID),
					Category:    "traffic",
					Severity:    "warning",
					RiskLevel:   "low",
					Title:       fmt.Sprintf("节点「%s」月流量接近上限（%d%%）", n.Name, pct),
					Detail:      fmt.Sprintf("已触发自动降级阈值 %d%%。", th),
					Suggestion:  "建议降级为 degraded，降低调度权重并准备同区备用节点。",
					ActionType:  "set_node_status",
					TargetType:  "node",
					TargetID:    idStr,
					Payload:     map[string]any{"status": "degraded"},
				})
			}
		}

		if n.ExpireAt != nil {
			rem := n.ExpireAt.Sub(now)
			if rem <= 0 && n.Status == "online" {
				candidates = append(candidates, patrolCandidate{
					Fingerprint: fmt.Sprintf("node_expired:%d", n.ID),
					Category:    "expiry",
					Severity:    "critical",
					RiskLevel:   "low",
					Title:       fmt.Sprintf("节点「%s」已到期", n.Name),
					Detail:      fmt.Sprintf("到期时间：%s，供应商：%s。", n.ExpireAt.Format("2006-01-02"), n.Provider),
					Suggestion:  "建议自动设为离线避免客户端调度，续费后请更新到期日并重新上线。",
					ActionType:  "set_node_status",
					TargetType:  "node",
					TargetID:    idStr,
					Payload:     map[string]any{"status": "offline"},
				})
			} else if rem > 0 && rem <= 7*24*time.Hour {
				days := int(rem.Hours()/24) + 1
				candidates = append(candidates, patrolCandidate{
					Fingerprint: fmt.Sprintf("node_expiring:%d", n.ID),
					Category:    "expiry",
					Severity:    "warning",
					RiskLevel:   "low",
					Title:       fmt.Sprintf("节点「%s」将在 %d 天内到期", n.Name, days),
					Detail:      fmt.Sprintf("到期时间：%s，月成本 ¥%.2f。", n.ExpireAt.Format("2006-01-02"), float64(n.MonthlyCostCents)/100),
					Suggestion:  "请提前续费或在 VPS 货源池挑选替代机房完成迁移。",
					ActionType:  "remind_only",
					TargetType:  "node",
					TargetID:    idStr,
				})
			}
		}

		if n.Status == "online" && n.LoadPercent >= 85 {
			candidates = append(candidates, patrolCandidate{
				Fingerprint: fmt.Sprintf("node_high_load:%d", n.ID),
				Category:    "node",
				Severity:    "warning",
				RiskLevel:   "low",
				Title:       fmt.Sprintf("节点「%s」负载偏高（%d%%）", n.Name, n.LoadPercent),
				Detail:      fmt.Sprintf("当前在线 %d 人，延迟 %dms。", n.OnlineUsers, n.LatencyMs),
				Suggestion:  "建议在同区域新增节点分担流量，或检查是否有异常占用。",
				ActionType:  "remind_only",
				TargetType:  "node",
				TargetID:    idStr,
			})
		}
	}

	// 2. Open tickets
	var openTickets []model.Ticket
	_ = a.db.Preload("Replies").Where("status = ?", "open").Order("id asc").Limit(10).Find(&openTickets).Error
	usedLLM := false
	for _, t := range openTickets {
		lastMsg := t.Subject
		if len(t.Replies) > 0 {
			lastMsg = t.Replies[len(t.Replies)-1].Message
		}
		draft := a.draftTicketReply(ctx, aiCfg, t, lastMsg)
		if aiCfg.Enabled && aiCfg.APIKey != "" {
			usedLLM = true
		}
		candidates = append(candidates, patrolCandidate{
			Fingerprint: fmt.Sprintf("ticket_open:%d", t.ID),
			Category:    "ticket",
			Severity:    "warning",
			RiskLevel:   "high",
			Title:       fmt.Sprintf("待回复工单 #%d：%s", t.ID, truncateRunes(t.Subject, 48)),
			Detail:      fmt.Sprintf("用户 #%d 留言：%s", t.UserID, truncateRunes(lastMsg, 180)),
			Suggestion:  "建议回复草稿：" + draft,
			ActionType:  "draft_ticket_reply",
			TargetType:  "ticket",
			TargetID:    strconv.FormatUint(uint64(t.ID), 10),
			Payload:     map[string]any{"message": draft},
		})
	}

	// 3. Pending withdrawals
	var pendingWd []model.WithdrawalRequest
	_ = a.db.Where("status = ?", "pending").Order("id asc").Limit(10).Find(&pendingWd).Error
	for _, w := range pendingWd {
		candidates = append(candidates, patrolCandidate{
			Fingerprint: fmt.Sprintf("withdrawal_pending:%d", w.ID),
			Category:    "withdrawal",
			Severity:    "warning",
			RiskLevel:   "high",
			Title:       fmt.Sprintf("待审核代理提现 #%d（¥%.2f）", w.ID, float64(w.AmountCents)/100),
			Detail:      fmt.Sprintf("代理用户 #%d，方式：%s，账户：%s。", w.AgentUserID, w.PayoutMethod, w.PayoutAccount),
			Suggestion:  "资金操作须人工核实收款账户后在「代理与提现」页面审批打款。",
			ActionType:  "remind_only",
			TargetType:  "withdrawal",
			TargetID:    strconv.FormatUint(uint64(w.ID), 10),
		})
	}

	// 4. Default admin password check (look up actual admin account so migrated emails don't spam errors)
	var admin model.User
	if err := a.db.Where("role = ?", "admin").Order("id asc").First(&admin).Error; err == nil {
		if bcrypt.CompareHashAndPassword([]byte(admin.PasswordHash), []byte(a.cfg.SeedAdminPassword)) == nil {
			adminLabel := a.cfg.SeedAdminEmail
			if admin.Email != nil && strings.TrimSpace(*admin.Email) != "" {
				adminLabel = *admin.Email
			}
			candidates = append(candidates, patrolCandidate{
				Fingerprint: "security_default_admin_pw",
				Category:    "security",
				Severity:    "critical",
				RiskLevel:   "high",
				Title:       "管理员仍在使用默认初始密码",
				Detail:      fmt.Sprintf("账号 %s 密码尚未修改，上线前存在严重安全风险。", adminLabel),
				Suggestion:  "请立即点击左侧栏底部「修改管理员密码」更换为高强度密码。",
				ActionType:  "remind_only",
				TargetType:  "admin",
				TargetID:    strconv.FormatUint(uint64(admin.ID), 10),
			})
		}
	}

	activeFP := make(map[string]struct{}, len(candidates))
	autoExecuted := 0
	for _, cand := range candidates {
		activeFP[cand.Fingerprint] = struct{}{}
		payloadBytes, _ := json.Marshal(cand.Payload)
		var existing model.AiOpsAction
		err := a.db.Where("fingerprint = ? AND status = ?", cand.Fingerprint, "pending").First(&existing).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			rec := model.AiOpsAction{
				Fingerprint: cand.Fingerprint,
				Category:    cand.Category,
				Severity:    cand.Severity,
				RiskLevel:   cand.RiskLevel,
				Title:       cand.Title,
				Detail:      cand.Detail,
				Suggestion:  cand.Suggestion,
				ActionType:  cand.ActionType,
				TargetType:  cand.TargetType,
				TargetID:    cand.TargetID,
				PayloadJSON: string(payloadBytes),
				Status:      "pending",
			}
			_ = a.db.Create(&rec).Error
			existing = rec
		} else if err == nil {
			existing.Title = cand.Title
			existing.Detail = cand.Detail
			existing.Severity = cand.Severity
			existing.Suggestion = cand.Suggestion
			existing.PayloadJSON = string(payloadBytes)
			_ = a.db.Save(&existing).Error
		}

		// Apply autonomy policy
		shouldAuto := false
		if cand.ActionType != "remind_only" {
			if aiCfg.AutonomyMode == "semi_auto" && cand.RiskLevel == "low" {
				shouldAuto = true
			} else if aiCfg.AutonomyMode == "full_auto" && (cand.RiskLevel == "low" || cand.ActionType == "draft_ticket_reply") {
				shouldAuto = true
			}
		}
		if shouldAuto && existing.ID > 0 {
			if _, execErr := a.ExecuteAction(ctx, existing.ID, "ai_auto", ""); execErr == nil {
				autoExecuted++
			}
		}
	}

	// Auto-dismiss stale pending items whose condition cleared
	var allPending []model.AiOpsAction
	_ = a.db.Where("status = ?", "pending").Find(&allPending).Error
	resolvedOld := 0
	for _, p := range allPending {
		if _, still := activeFP[p.Fingerprint]; !still {
			t := time.Now().UTC()
			p.Status = "dismissed"
			p.Result = "系统巡检确认问题已恢复"
			p.ResolvedAt = &t
			_ = a.db.Save(&p).Error
			resolvedOld++
		}
	}

	var pendingCount int64
	_ = a.db.Model(&model.AiOpsAction{}).Where("status = ?", "pending").Count(&pendingCount).Error

	summary := PatrolSummary{
		ScannedAt:    now,
		AutonomyMode: aiCfg.AutonomyMode,
		Findings:     len(candidates),
		AutoExecuted: autoExecuted,
		PendingCount: int(pendingCount),
		ResolvedOld:  resolvedOld,
		UsedLLM:      usedLLM,
	}
	a.mu.Lock()
	a.lastRun = &summary
	a.mu.Unlock()

	a.recordAudit(actor, "patrol", "cluster",
		fmt.Sprintf("巡检完成：发现 %d 项，自动处理 %d 项，待处理 %d 项", summary.Findings, summary.AutoExecuted, summary.PendingCount),
		fmt.Sprintf("mode=%s resolved_old=%d used_llm=%v", summary.AutonomyMode, summary.ResolvedOld, summary.UsedLLM), true)
	return summary
}

func (a *AIOpsService) ExecuteAction(ctx context.Context, id uint, actor, customMessage string) (*model.AiOpsAction, error) {
	var act model.AiOpsAction
	if err := a.db.First(&act, id).Error; err != nil {
		return nil, errors.New("未找到该告警记录")
	}
	if act.Status == "executed" {
		return &act, nil
	}

	var payload map[string]any
	_ = json.Unmarshal([]byte(act.PayloadJSON), &payload)
	if payload == nil {
		payload = map[string]any{}
	}

	var resultMsg string
	var execErr error

	switch act.ActionType {
	case "set_node_status":
		nid, err := strconv.ParseUint(act.TargetID, 10, 64)
		if err != nil {
			execErr = errors.New("节点 ID 无效")
			break
		}
		nextStatus, _ := payload["status"].(string)
		if nextStatus != "online" && nextStatus != "degraded" && nextStatus != "offline" && nextStatus != "maintenance" {
			execErr = errors.New("目标节点状态无效")
			break
		}
		execErr = a.db.Model(&model.Node{}).Where("id = ?", uint(nid)).Update("status", nextStatus).Error
		if execErr == nil {
			resultMsg = fmt.Sprintf("已将节点 #%d 状态更新为 %s", nid, nextStatus)
		}

	case "run_vps_poll":
		s := a.poller.RunOnce(ctx, true)
		resultMsg = fmt.Sprintf("已巡检 %d 个节点、%d 个 VPS 货源（可用 %d）", s.PolledNodes, s.PolledOffers, s.AvailableCount)

	case "draft_ticket_reply":
		tid, err := strconv.ParseUint(act.TargetID, 10, 64)
		if err != nil {
			execErr = errors.New("工单 ID 无效")
			break
		}
		msg := strings.TrimSpace(customMessage)
		if msg == "" {
			msg, _ = payload["message"].(string)
		}
		if strings.TrimSpace(msg) == "" {
			execErr = errors.New("回复内容不能为空")
			break
		}
		execErr = a.db.Transaction(func(tx *gorm.DB) error {
			if err := tx.Create(&model.TicketReply{
				TicketID:  uint(tid),
				SenderID:  1,
				IsAdmin:   true,
				Message:   msg,
				CreatedAt: time.Now().UTC(),
			}).Error; err != nil {
				return err
			}
			return tx.Model(&model.Ticket{}).Where("id = ?", uint(tid)).Update("status", "answered").Error
		})
		if execErr == nil {
			resultMsg = fmt.Sprintf("已回复工单 #%d", tid)
		}

	case "remind_only":
		resultMsg = "已确认知晓并归档"

	default:
		execErr = fmt.Errorf("暂不支持的动作类型：%s", act.ActionType)
	}

	now := time.Now().UTC()
	if execErr != nil {
		act.Status = "failed"
		act.Result = execErr.Error()
		_ = a.db.Save(&act).Error
		a.recordAudit(actor, act.ActionType, fmt.Sprintf("%s:%s", act.TargetType, act.TargetID),
			"执行失败："+act.Title, execErr.Error(), false)
		return &act, execErr
	}

	act.Status = "executed"
	act.AutoExecuted = actor == "ai_auto"
	act.Result = resultMsg
	act.ResolvedAt = &now
	_ = a.db.Save(&act).Error
	a.recordAudit(actor, act.ActionType, fmt.Sprintf("%s:%s", act.TargetType, act.TargetID),
		resultMsg, act.Title, true)
	return &act, nil
}

func (a *AIOpsService) DismissAction(id uint, actor string) (*model.AiOpsAction, error) {
	var act model.AiOpsAction
	if err := a.db.First(&act, id).Error; err != nil {
		return nil, errors.New("未找到该告警记录")
	}
	now := time.Now().UTC()
	act.Status = "dismissed"
	act.Result = "管理员手动忽略"
	act.ResolvedAt = &now
	_ = a.db.Save(&act).Error
	a.recordAudit(actor, "dismiss", fmt.Sprintf("%s:%s", act.TargetType, act.TargetID),
		"已忽略告警："+act.Title, "", true)
	return &act, nil
}

func (a *AIOpsService) ListActions(status string, limit int) []model.AiOpsAction {
	if limit <= 0 || limit > 200 {
		limit = 60
	}
	q := a.db.Order("CASE status WHEN 'pending' THEN 0 ELSE 1 END, id desc").Limit(limit)
	if status != "" && status != "all" {
		q = q.Where("status = ?", status)
	}
	var out []model.AiOpsAction
	_ = q.Find(&out).Error
	return out
}

func (a *AIOpsService) ListAuditLogs(limit int) []model.AiOpsAuditLog {
	if limit <= 0 || limit > 200 {
		limit = 80
	}
	var out []model.AiOpsAuditLog
	_ = a.db.Order("id desc").Limit(limit).Find(&out).Error
	return out
}

func (a *AIOpsService) draftTicketReply(ctx context.Context, aiCfg AIConfig, t model.Ticket, lastMsg string) string {
	fallback := fmt.Sprintf("您好，已收到您反馈的「%s」。请先在 App 首页「选择地区」点击右上角刷新后切换其他线路重试；如仍异常，请告知您当前所在网络环境及报错提示，我们将第一时间为您处理。", t.Subject)
	if !aiCfg.Enabled || aiCfg.APIKey == "" {
		return fallback
	}
	prompt := fmt.Sprintf("你是飞羽加速的客服工程师。请用友好、简洁、无技术黑话的简体中文，针对以下用户工单写一段 80-150 字的回复草稿：\n主题：%s\n内容：%s", t.Subject, lastMsg)
	reply, err := callLLM(ctx, aiCfg, "请直接输出可发送给用户的中文回复正文，不要加多余前缀。", []AIChatMessage{{Role: "user", Content: prompt}})
	if err != nil || strings.TrimSpace(reply) == "" {
		return fallback
	}
	return strings.TrimSpace(reply)
}

func (a *AIOpsService) buildClusterContext() string {
	var totalUsers, totalNodes, onlineNodes, pendingTickets, pendingWd, pendingActions int64
	_ = a.db.Model(&model.User{}).Count(&totalUsers).Error
	_ = a.db.Model(&model.Node{}).Count(&totalNodes).Error
	_ = a.db.Model(&model.Node{}).Where("status = ?", "online").Count(&onlineNodes).Error
	_ = a.db.Model(&model.Ticket{}).Where("status = ?", "open").Count(&pendingTickets).Error
	_ = a.db.Model(&model.WithdrawalRequest{}).Where("status = ?", "pending").Count(&pendingWd).Error
	_ = a.db.Model(&model.AiOpsAction{}).Where("status = ?", "pending").Count(&pendingActions).Error

	var nodes []model.Node
	_ = a.db.Order("id asc").Limit(20).Find(&nodes).Error
	var nb strings.Builder
	for _, n := range nodes {
		nb.WriteString(fmt.Sprintf("- #%d %s (%s/%s) host=%s status=%s load=%d%% latency=%dms online=%d\n",
			n.ID, n.Name, n.CountryCode, n.RouteType, n.Host, n.Status, n.LoadPercent, n.LatencyMs, n.OnlineUsers))
	}

	var acts []model.AiOpsAction
	_ = a.db.Where("status = ?", "pending").Order("id desc").Limit(10).Find(&acts).Error
	var ab strings.Builder
	for _, ac := range acts {
		ab.WriteString(fmt.Sprintf("- [%s/%s] %s：%s\n", ac.Severity, ac.RiskLevel, ac.Title, ac.Suggestion))
	}
	if ab.Len() == 0 {
		ab.WriteString("- 暂无待处理告警\n")
	}

	return fmt.Sprintf("实时集群快照（UTC %s）：\n总用户=%d，总节点=%d（在线 %d），待回复工单=%d，待审提现=%d，待处理告警=%d。\n\n节点列表：\n%s\n当前待处理告警：\n%s",
		time.Now().UTC().Format(time.RFC3339), totalUsers, totalNodes, onlineNodes, pendingTickets, pendingWd, pendingActions, nb.String(), ab.String())
}

func (a *AIOpsService) TestLLM(ctx context.Context) (string, error) {
	aiCfg := a.settings.GetAIConfig(true)
	if aiCfg.APIKey == "" {
		return "", errors.New("请先填写 AI API Key")
	}
	reply, err := callLLM(ctx, aiCfg, "你是系统连通性测试助手。", []AIChatMessage{{Role: "user", Content: "请回复：AI 运维引擎连接正常。"}})
	if err != nil {
		return "", err
	}
	return strings.TrimSpace(reply), nil
}

func (a *AIOpsService) Chat(ctx context.Context, history []AIChatMessage, userMsg string) (string, bool, error) {
	userMsg = strings.TrimSpace(userMsg)
	if userMsg == "" {
		return "", false, errors.New("请输入问题")
	}
	snapshot := a.buildClusterContext()
	aiCfg := a.settings.GetAIConfig(true)

	if !aiCfg.Enabled || aiCfg.APIKey == "" {
		fallback := fmt.Sprintf("【规则引擎快照模式（未启用外部大模型）】\n\n%s\n提示：前往左侧「系统设置 → AI 引擎」填入 DeepSeek / OpenAI 兼容或 Gemini API Key 并开启开关后，即可获得深度自然语言分析、工单智能起草与排障建议。", snapshot)
		return fallback, false, nil
	}

	sysPrompt := "你是飞羽加速（SwiftBird）运营与运维助手。请基于以下实时集群快照，用简洁、专业、可直接执行的简体中文回答管理员问题。严禁编造快照中不存在的数据。\n\n" + snapshot
	msgs := append([]AIChatMessage{}, history...)
	if len(msgs) > 12 {
		msgs = msgs[len(msgs)-12:]
	}
	msgs = append(msgs, AIChatMessage{Role: "user", Content: userMsg})

	reply, err := callLLM(ctx, aiCfg, sysPrompt, msgs)
	if err != nil {
		return "", false, err
	}
	return strings.TrimSpace(reply), true, nil
}

func callLLM(ctx context.Context, cfg AIConfig, systemPrompt string, msgs []AIChatMessage) (string, error) {
	client := &http.Client{Timeout: 45 * time.Second}

	if cfg.Provider == "gemini" {
		base := cfg.BaseURL
		if base == "" {
			base = "https://generativelanguage.googleapis.com/v1beta"
		}
		modelName := cfg.Model
		if modelName == "" {
			modelName = "gemini-2.5-flash"
		}
		contents := make([]map[string]any, 0, len(msgs))
		for _, m := range msgs {
			role := "user"
			if m.Role == "assistant" {
				role = "model"
			}
			contents = append(contents, map[string]any{
				"role":  role,
				"parts": []map[string]string{{"text": m.Content}},
			})
		}
		body, _ := json.Marshal(map[string]any{
			"system_instruction": map[string]any{
				"parts": []map[string]string{{"text": systemPrompt}},
			},
			"contents": contents,
		})
		url := fmt.Sprintf("%s/models/%s:generateContent?key=%s", strings.TrimRight(base, "/"), modelName, cfg.APIKey)
		req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
		if err != nil {
			return "", err
		}
		req.Header.Set("Content-Type", "application/json")
		resp, err := client.Do(req)
		if err != nil {
			return "", err
		}
		defer resp.Body.Close()
		raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
		if resp.StatusCode < 200 || resp.StatusCode >= 300 {
			return "", fmt.Errorf("Gemini HTTP %d: %s", resp.StatusCode, truncateRunes(string(raw), 240))
		}
		var parsed struct {
			Candidates []struct {
				Content struct {
					Parts []struct {
						Text string `json:"text"`
					} `json:"parts"`
				} `json:"content"`
			} `json:"candidates"`
		}
		if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Candidates) == 0 || len(parsed.Candidates[0].Content.Parts) == 0 {
			return "", errors.New("Gemini 返回内容为空或无法解析")
		}
		return parsed.Candidates[0].Content.Parts[0].Text, nil
	}

	// Default: OpenAI-compatible (/chat/completions)
	base := cfg.BaseURL
	if base == "" {
		base = "https://api.deepseek.com/v1"
	}
	modelName := cfg.Model
	if modelName == "" {
		modelName = "deepseek-chat"
	}
	oaiMsgs := make([]map[string]string, 0, len(msgs)+1)
	if systemPrompt != "" {
		oaiMsgs = append(oaiMsgs, map[string]string{"role": "system", "content": systemPrompt})
	}
	for _, m := range msgs {
		oaiMsgs = append(oaiMsgs, map[string]string{"role": m.Role, "content": m.Content})
	}
	body, _ := json.Marshal(map[string]any{
		"model":    modelName,
		"messages": oaiMsgs,
	})
	url := strings.TrimRight(base, "/") + "/chat/completions"
	req, err := http.NewRequestWithContext(ctx, http.MethodPost, url, bytes.NewReader(body))
	if err != nil {
		return "", err
	}
	req.Header.Set("Authorization", "Bearer "+cfg.APIKey)
	req.Header.Set("Content-Type", "application/json")
	resp, err := client.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	raw, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	if resp.StatusCode < 200 || resp.StatusCode >= 300 {
		return "", fmt.Errorf("LLM HTTP %d: %s", resp.StatusCode, truncateRunes(string(raw), 240))
	}
	var parsed struct {
		Choices []struct {
			Message struct {
				Content string `json:"content"`
			} `json:"message"`
		} `json:"choices"`
	}
	if err := json.Unmarshal(raw, &parsed); err != nil || len(parsed.Choices) == 0 {
		return "", errors.New("AI 返回内容为空或无法解析")
	}
	return parsed.Choices[0].Message.Content, nil
}

// StartSSHDeploy connects to a VPS with transient (non-persisted) SSH credentials and runs install/maintenance script.
func (a *AIOpsService) StartSSHDeploy(req SSHDeployRequest) (*model.AiOpsDeployJob, error) {
	host := strings.TrimSpace(req.Host)
	if host == "" {
		return nil, errors.New("请输入目标服务器 IP 或域名")
	}
	port := req.Port
	if port <= 0 {
		port = 22
	}
	user := strings.TrimSpace(req.Username)
	if user == "" {
		user = "root"
	}
	if strings.TrimSpace(req.Password) == "" && strings.TrimSpace(req.PrivateKey) == "" {
		return nil, errors.New("请提供 SSH 密码或私钥（仅用于本次执行，不会落库保存）")
	}

	var nodeUID string
	if req.NodeID > 0 {
		var node model.Node
		if err := a.db.First(&node, req.NodeID).Error; err == nil {
			nodeUID = node.NodeUID
		}
	}

	aiCfg := a.settings.GetAIConfig(false)
	rawCmd := strings.TrimSpace(req.Command)
	displayCmd := rawCmd
	if rawCmd == "" {
		if nodeUID == "" {
			nodeUID = "node-" + strings.ReplaceAll(host, ".", "-")
		}
		rawCmd = fmt.Sprintf(
			"CONTROL_PLANE_URL=%q NODE_UID=%q NODE_AGENT_SHARED_SECRET=%q bash -lc 'if [ -f deploy/node-install.sh ]; then bash deploy/node-install.sh; else echo \"未在当前目录找到 deploy/node-install.sh，请先上传部署脚本或在命令框填入完整安装命令\"; exit 1; fi'",
			aiCfg.ControlPlanePubURL, nodeUID, a.cfg.NodeAgentSharedSecret,
		)
		displayCmd = fmt.Sprintf("CONTROL_PLANE_URL=%q NODE_UID=%q NODE_AGENT_SHARED_SECRET=\"***\" bash deploy/node-install.sh", aiCfg.ControlPlanePubURL, nodeUID)
	}

	job := model.AiOpsDeployJob{
		NodeID:    req.NodeID,
		NodeUID:   nodeUID,
		Host:      host,
		Port:      port,
		Username:  user,
		Status:    "running",
		Command:   displayCmd,
		LogOutput: fmt.Sprintf("[%s] 正在连接 %s@%s:%d ...\n", time.Now().UTC().Format("15:04:05"), user, host, port),
		StartedAt: time.Now().UTC(),
	}
	if err := a.db.Create(&job).Error; err != nil {
		return nil, err
	}

	// Copy transient credentials into goroutine only; never persist to DB
	password := req.Password
	privateKey := req.PrivateKey
	go a.runSSHJob(job.ID, host, port, user, password, privateKey, rawCmd, req.NodeID)
	return &job, nil
}

func (a *AIOpsService) runSSHJob(jobID uint, host string, port int, user, password, privateKey, cmd string, nodeID uint) {
	finish := func(status, logText, errMsg string) {
		now := time.Now().UTC()
		_ = a.db.Model(&model.AiOpsDeployJob{}).Where("id = ?", jobID).Updates(map[string]any{
			"status":      status,
			"log_output":  truncateRunes(logText, 30000),
			"error_msg":   errMsg,
			"finished_at": &now,
		}).Error
		a.recordAudit("admin", "ssh_deploy", fmt.Sprintf("%s:%d", host, port),
			fmt.Sprintf("SSH 装机任务 #%d %s", jobID, status), errMsg, status == "success")
		if status == "success" && nodeID > 0 {
			_ = a.db.Model(&model.Node{}).Where("id = ?", nodeID).Updates(map[string]any{
				"status":            "online",
				"last_heartbeat_at": &now,
			}).Error
		}
	}

	var authMethods []ssh.AuthMethod
	if strings.TrimSpace(privateKey) != "" {
		signer, err := ssh.ParsePrivateKey([]byte(privateKey))
		if err != nil {
			finish("failed", "解析 SSH 私钥失败\n", err.Error())
			return
		}
		authMethods = append(authMethods, ssh.PublicKeys(signer))
	}
	if strings.TrimSpace(password) != "" {
		authMethods = append(authMethods, ssh.Password(password))
	}

	sshCfg := &ssh.ClientConfig{
		User:            user,
		Auth:            authMethods,
		HostKeyCallback: ssh.InsecureIgnoreHostKey(), // Admin-initiated provisioning to newly bought VPS
		Timeout:         15 * time.Second,
	}

	addr := net.JoinHostPort(host, strconv.Itoa(port))
	client, err := ssh.Dial("tcp", addr, sshCfg)
	if err != nil {
		finish("failed", fmt.Sprintf("SSH 连接 %s 失败\n", addr), err.Error())
		return
	}
	defer client.Close()

	sess, err := client.NewSession()
	if err != nil {
		finish("failed", "创建 SSH 会话失败\n", err.Error())
		return
	}
	defer sess.Close()

	var buf bytes.Buffer
	sess.Stdout = &buf
	sess.Stderr = &buf

	done := make(chan error, 1)
	go func() {
		done <- sess.Run(cmd)
	}()

	select {
	case err := <-done:
		out := buf.String()
		if err != nil {
			finish("failed", out, err.Error())
			return
		}
		finish("success", out+"\n[完成] 远程命令执行成功。\n", "")
	case <-time.After(5 * time.Minute):
		_ = sess.Close()
		finish("failed", buf.String()+"\n[超时] 命令执行超过 5 分钟已终止。\n", "SSH execution timeout")
	}
}

func (a *AIOpsService) ListDeployJobs(limit int) []model.AiOpsDeployJob {
	if limit <= 0 || limit > 50 {
		limit = 20
	}
	var out []model.AiOpsDeployJob
	_ = a.db.Order("id desc").Limit(limit).Find(&out).Error
	return out
}

func (a *AIOpsService) GetDeployJob(id uint) (*model.AiOpsDeployJob, error) {
	var job model.AiOpsDeployJob
	if err := a.db.First(&job, id).Error; err != nil {
		return nil, errors.New("未找到装机任务")
	}
	return &job, nil
}
