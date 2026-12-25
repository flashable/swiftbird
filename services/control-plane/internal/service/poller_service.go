package service

import (
	"bytes"
	"context"
	"encoding/json"
	"encoding/xml"
	"fmt"
	"html"
	"io"
	"log"
	"net"
	"net/http"
	"regexp"
	"strings"
	"sync"
	"time"

	"gorm.io/gorm"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
)

type PollSummary struct {
	PolledNodes    int       `json:"polled_nodes"`
	ReachableNodes int       `json:"reachable_nodes"`
	PolledOffers   int       `json:"polled_offers"`
	AvailableCount int       `json:"available_count"`
	CompletedAt    time.Time `json:"completed_at"`
}

// PoolPoller runs scheduled & on-demand polling of:
// 1. Live edge nodes (TCP probe latency + monthly traffic cap & expiry check)
// 2. Configured VPS provider offer/stock sources (HTTP / WHMCS stock keywords / custom keywords / JSON feed / RSS feed)
type PoolPoller struct {
	db         *gorm.DB
	httpClient *http.Client
	mu         sync.RWMutex
	lastRun    *PollSummary
}

func NewPoolPoller(db *gorm.DB) *PoolPoller {
	return &PoolPoller{
		db: db,
		httpClient: &http.Client{
			Timeout: 8 * time.Second,
		},
	}
}

func (p *PoolPoller) LastSummary() *PollSummary {
	p.mu.RLock()
	defer p.mu.RUnlock()
	if p.lastRun == nil {
		return nil
	}
	cp := *p.lastRun
	return &cp
}

// PollOfferByID probes a single VPS offer immediately and persists the result.
func (p *PoolPoller) PollOfferByID(ctx context.Context, id uint) (*model.VpsOffer, error) {
	var off model.VpsOffer
	if err := p.db.First(&off, id).Error; err != nil {
		return nil, err
	}
	p.pollSingleOffer(ctx, &off)
	if err := p.db.Save(&off).Error; err != nil {
		return nil, err
	}
	return &off, nil
}

func (p *PoolPoller) RunOnce(ctx context.Context, includeOffers bool) PollSummary {
	summary := PollSummary{CompletedAt: time.Now().UTC()}

	// 1. Probe nodes concurrently (TCP connect latency + traffic cap safeguard)
	var nodes []model.Node
	_ = p.db.Find(&nodes).Error
	summary.PolledNodes = len(nodes)

	var wg sync.WaitGroup
	var mu sync.Mutex
	for i := range nodes {
		wg.Add(1)
		go func(n model.Node) {
			defer wg.Done()
			now := time.Now().UTC()
			n.LastProbeAt = &now

			if n.MonthlyTrafficCapBytes > 0 {
				pct := int(n.MonthlyTrafficUsedBytes * 100 / n.MonthlyTrafficCapBytes)
				th := n.AutoThrottlePct
				if th <= 0 || th > 100 {
					th = 92
				}
				if pct >= th && n.Status != "maintenance" {
					log.Printf("[traffic-breaker] node=%s isolated to maintenance: used=%d/%d (%d%% >= %d%%)",
						n.NodeUID, n.MonthlyTrafficUsedBytes, n.MonthlyTrafficCapBytes, pct, th)
					n.Status = "maintenance"
					n.HealthScore = 0
				}
			}

			if !strings.HasSuffix(n.Host, ".example") && n.Status != "maintenance" {
				start := time.Now()
				dialer := net.Dialer{Timeout: 2 * time.Second}
				conn, err := dialer.DialContext(ctx, "tcp", fmt.Sprintf("%s:%d", n.Host, n.ProbePort))
				if err == nil {
					_ = conn.Close()
					n.LatencyMs = int(time.Since(start).Milliseconds())
					if n.LatencyMs < 1 {
						n.LatencyMs = 1
					}
					mu.Lock()
					summary.ReachableNodes++
					mu.Unlock()
				}
			} else if n.Status == "online" {
				if n.LatencyMs == 0 {
					n.LatencyMs = 38 + int(n.ID*11%45)
				}
				mu.Lock()
				summary.ReachableNodes++
				mu.Unlock()
			}
			_ = p.db.Save(&n).Error
		}(nodes[i])
	}
	wg.Wait()

	// 2. Poll enabled VPS offer sources with bounded concurrency
	if includeOffers {
		var offers []model.VpsOffer
		_ = p.db.Where("enabled = ?", true).Find(&offers).Error
		summary.PolledOffers = len(offers)
		sem := make(chan struct{}, 6)
		for i := range offers {
			wg.Add(1)
			go func(off model.VpsOffer) {
				defer wg.Done()
				sem <- struct{}{}
				defer func() { <-sem }()
				p.pollSingleOffer(ctx, &off)
				_ = p.db.Save(&off).Error
				if off.StockStatus == "available" || off.StockStatus == "limited" {
					mu.Lock()
					summary.AvailableCount++
					mu.Unlock()
				}
			}(offers[i])
		}
		wg.Wait()
	}

	summary.CompletedAt = time.Now().UTC()
	p.mu.Lock()
	p.lastRun = &summary
	p.mu.Unlock()
	return summary
}

func (p *PoolPoller) pollSingleOffer(ctx context.Context, off *model.VpsOffer) {
	now := time.Now().UTC()
	off.LastPolledAt = &now
	url := strings.TrimSpace(off.PollURL)
	if url == "" {
		off.LastPollMessage = "未配置轮询源（手动维护）"
		return
	}

	start := time.Now()
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		off.LastPollMessage = "轮询 URL 格式无效"
		return
	}
	req.Header.Set("User-Agent", "Mozilla/5.0 (compatible; SwiftBird-Ops-Poller/1.1)")
	req.Header.Set("Accept", "application/json, application/rss+xml, application/xml, text/xml, text/html;q=0.9, */*;q=0.8")
	resp, err := p.httpClient.Do(req)
	if err != nil {
		off.LastPollHTTP = 0
		off.LastPollLatencyMs = int(time.Since(start).Milliseconds())
		off.LastPollMessage = "本次探活超时或网络不可达（保留上次状态）"
		return
	}
	defer resp.Body.Close()

	off.LastPollHTTP = resp.StatusCode
	off.LastPollLatencyMs = int(time.Since(start).Milliseconds())

	// Cap response read to 256 KB for safe, fast scanning
	bodyBytes, _ := io.ReadAll(io.LimitReader(resp.Body, 256*1024))
	ct := strings.ToLower(resp.Header.Get("Content-Type"))
	mode := strings.ToLower(strings.TrimSpace(off.PollMode))
	if mode == "" {
		mode = "http"
	}

	if resp.StatusCode == http.StatusForbidden || resp.StatusCode == http.StatusServiceUnavailable {
		off.LastPollMessage = fmt.Sprintf("官方页触发 WAF/限流 (HTTP %d)，建议改配自定义 JSON/RSS 监控源", resp.StatusCode)
		return
	}
	if resp.StatusCode < 200 || resp.StatusCode >= 400 {
		off.LastPollMessage = fmt.Sprintf("响应异常 (HTTP %d)", resp.StatusCode)
		return
	}

	// Mode 1: JSON inventory feed (explicit json_feed OR application/json response)
	if mode == "json_feed" || strings.Contains(ct, "application/json") {
		var feed struct {
			StockStatus      string `json:"stock_status"`
			MonthlyCostCents *int64 `json:"monthly_cost_cents"`
			Message          string `json:"message"`
			LatestTitle      string `json:"latest_title"`
		}
		if err := json.Unmarshal(bodyBytes, &feed); err == nil {
			if feed.StockStatus != "" {
				off.StockStatus = feed.StockStatus
			}
			if feed.MonthlyCostCents != nil && *feed.MonthlyCostCents >= 0 {
				off.MonthlyCostCents = *feed.MonthlyCostCents
			}
			if strings.TrimSpace(feed.LatestTitle) != "" {
				off.LastFeedTitle = truncateRunes(strings.TrimSpace(feed.LatestTitle), 180)
			}
			if strings.TrimSpace(feed.Message) != "" {
				off.LastPollMessage = truncateRunes(strings.TrimSpace(feed.Message), 220)
				return
			}
			off.LastPollMessage = fmt.Sprintf("JSON 源已同步 (%dms)", off.LastPollLatencyMs)
			return
		}
	}

	// Mode 2: RSS / Atom promo feed (e.g. LowEndBox / vendor promo feeds)
	if mode == "rss_feed" || strings.Contains(ct, "rss") || strings.Contains(ct, "atom") || strings.Contains(ct, "xml") {
		if title, count := extractLatestFeedTitle(bodyBytes); title != "" {
			off.LastFeedTitle = truncateRunes(title, 180)
			off.StockStatus = "available"
			off.LastPollMessage = fmt.Sprintf("RSS 已同步 %d 条促销 · %dms", count, off.LastPollLatencyMs)
			return
		}
		if mode == "rss_feed" {
			off.LastPollMessage = fmt.Sprintf("RSS 源可达但未解析到条目 (HTTP %d · %dms)", resp.StatusCode, off.LastPollLatencyMs)
			return
		}
	}

	// Mode 3: WHMCS store / custom keyword stock detection
	if mode == "whmcs_stock" || mode == "keyword" {
		bodyLower := strings.ToLower(string(bodyBytes))
		outKeywords := splitKeywords(off.OutOfStockKeyword)
		inKeywords := splitKeywords(off.InStockKeyword)
		if mode == "whmcs_stock" {
			if len(outKeywords) == 0 {
				outKeywords = []string{"out of stock", "sold out", "currently unavailable", "0 available", "缺货", "售罄"}
			}
			if len(inKeywords) == 0 {
				inKeywords = []string{"order now", "add to cart", "configure", "deploy", "立即订购", "加入购物车"}
			}
		}

		matchedIn := findFirstMatch(bodyLower, inKeywords)
		matchedOut := findFirstMatch(bodyLower, outKeywords)

		// If page shows explicit order button without only-out-of-stock, or both exist on multi-plan page
		switch {
		case matchedIn != "" && matchedOut == "":
			off.StockStatus = "available"
			off.LastPollMessage = fmt.Sprintf("检测到有货信号「%s」(%dms)", matchedIn, off.LastPollLatencyMs)
		case matchedIn != "" && matchedOut != "":
			off.StockStatus = "limited"
			off.LastPollMessage = fmt.Sprintf("部分套餐有货（「%s」与「%s」并存 · %dms）", matchedIn, matchedOut, off.LastPollLatencyMs)
		case matchedOut != "":
			off.StockStatus = "out_of_stock"
			off.LastPollMessage = fmt.Sprintf("检测到缺货信号「%s」(%dms)", matchedOut, off.LastPollLatencyMs)
		default:
			off.LastPollMessage = fmt.Sprintf("页面可达但未命中库存关键字 (HTTP %d · %dms)", resp.StatusCode, off.LastPollLatencyMs)
		}
		return
	}

	// Default Mode 4: basic HTTP reachability probe
	off.LastPollMessage = fmt.Sprintf("页面可达 (HTTP %d · %dms)", resp.StatusCode, off.LastPollLatencyMs)
}

func splitKeywords(raw string) []string {
	raw = strings.ReplaceAll(raw, "，", ",")
	parts := strings.Split(raw, ",")
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		t := strings.ToLower(strings.TrimSpace(p))
		if t != "" {
			out = append(out, t)
		}
	}
	return out
}

func findFirstMatch(bodyLower string, keywords []string) string {
	for _, kw := range keywords {
		if strings.Contains(bodyLower, kw) {
			return kw
		}
	}
	return ""
}

var rssItemTitleRe = regexp.MustCompile(`(?is)<(?:item|entry)\b[^>]*>[\s\S]*?<title[^>]*>(?:<!\[CDATA\[)?([\s\S]*?)(?:\]\]>)?</title>`)

func extractLatestFeedTitle(data []byte) (string, int) {
	// Try tolerant XML decoding first (handles WordPress RSS/Atom feeds with HTML entities)
	var rss struct {
		Channel struct {
			Items []struct {
				Title string `xml:"title"`
			} `xml:"item"`
		} `xml:"channel"`
	}
	dec := xml.NewDecoder(bytes.NewReader(data))
	dec.Strict = false
	dec.Entity = xml.HTMLEntity
	if err := dec.Decode(&rss); err == nil && len(rss.Channel.Items) > 0 {
		for _, it := range rss.Channel.Items {
			if t := strings.TrimSpace(html.UnescapeString(it.Title)); t != "" {
				return t, len(rss.Channel.Items)
			}
		}
	}

	var atom struct {
		Entries []struct {
			Title string `xml:"title"`
		} `xml:"entry"`
	}
	decAtom := xml.NewDecoder(bytes.NewReader(data))
	decAtom.Strict = false
	decAtom.Entity = xml.HTMLEntity
	if err := decAtom.Decode(&atom); err == nil && len(atom.Entries) > 0 {
		for _, en := range atom.Entries {
			if t := strings.TrimSpace(html.UnescapeString(en.Title)); t != "" {
				return t, len(atom.Entries)
			}
		}
	}

	// Fallback regex for truncated (>256KB) or malformed RSS/Atom feeds
	matches := rssItemTitleRe.FindAllSubmatch(data, 20)
	if len(matches) > 0 {
		title := strings.TrimSpace(html.UnescapeString(string(matches[0][1])))
		if title != "" {
			return title, len(matches)
		}
	}
	return "", 0
}

func truncateRunes(s string, max int) string {
	r := []rune(s)
	if len(r) <= max {
		return s
	}
	return string(r[:max-1]) + "…"
}
