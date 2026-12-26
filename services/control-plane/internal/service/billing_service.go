package service

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"errors"
	"fmt"
	"math"
	"strconv"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/payment"
)

type BillingService struct {
	db       *gorm.DB
	registry *payment.Registry
	cfg      *config.Config
}

func NewBillingService(db *gorm.DB, registry *payment.Registry) *BillingService {
	if registry == nil {
		registry = payment.NewRegistry(map[string]string{}, true)
	}
	return &BillingService{
		db:       db,
		registry: registry,
	}
}

func (s *BillingService) SetConfig(cfg *config.Config) {
	s.cfg = cfg
}

func (s *BillingService) affiliateHoldDays() int {
	if s.cfg != nil && s.cfg.AffiliateHoldDays > 0 {
		return s.cfg.AffiliateHoldDays
	}
	return 35
}

func (s *BillingService) affiliateEnableL2() bool {
	return s.cfg != nil && s.cfg.AffiliateEnableL2
}

func (s *BillingService) inviteRewardDays() int {
	if s.cfg != nil && s.cfg.InviteRewardDays > 0 {
		return s.cfg.InviteRewardDays
	}
	return 15
}

func (s *BillingService) inviteRewardBoth() bool {
	if s.cfg != nil {
		return s.cfg.InviteRewardBoth
	}
	return true
}

func (s *BillingService) PaymentChannels() []string {
	return s.registry.Channels()
}

func (s *BillingService) PublicPaymentMethods() []payment.PublicPaymentMethod {
	return s.registry.PublicMethods()
}

func (s *BillingService) GetProvider(channel string) (payment.Provider, bool) {
	return s.registry.Get(channel)
}

func (s *BillingService) ApplyPaymentConfig(cfg PaymentConfig) {
	if s.registry == nil {
		return
	}
	rt := make(map[string]payment.ChannelRuntime, len(cfg.Channels))
	for ch, item := range cfg.Channels {
		rt[ch] = payment.ChannelRuntime{
			Enabled:            item.Enabled,
			Sandbox:            item.Sandbox,
			AppID:              item.AppID,
			MerchantID:         item.MerchantID,
			MchSerialNo:        item.MchSerialNo,
			APIKey:             item.APIKey,
			Secret:             item.Secret,
			PrivateKey:         item.PrivateKey,
			PublicKey:          item.PublicKey,
			PublicKeyID:        item.PublicKeyID,
			IssuerID:           item.IssuerID,
			ServiceAccountJSON: item.ServiceAccountJSON,
			GatewayMode:        item.GatewayMode,
			APIBaseURL:         item.APIBaseURL,
			ReturnURL:          item.ReturnURL,
			CancelURL:          item.CancelURL,
			H5Domain:           item.H5Domain,
			WalletAddress:      item.WalletAddress,
			ExchangeRate:       item.ExchangeRate,
			SupportApp:         item.SupportApp,
			SupportQR:          item.SupportQR,
		}
	}
	s.registry.Configure(rt, cfg.SandboxEnabled && !cfg.SandboxLocked, cfg.PublicBaseURL)
}

func (s *BillingService) ListEnabledPlans() ([]model.Plan, error) {
	var plans []model.Plan
	err := s.db.Where("enabled = ?", true).Order("sort_order asc, id asc").Find(&plans).Error
	return plans, err
}

func (s *BillingService) ValidateCoupon(code string, planPriceCents int64) (*model.Coupon, int64, error) {
	code = strings.ToUpper(strings.TrimSpace(code))
	if code == "" {
		return nil, 0, nil
	}
	var c model.Coupon
	if err := s.db.Where("code = ? AND enabled = ?", code, true).First(&c).Error; err != nil {
		return nil, 0, errors.New("优惠券不存在或已停用")
	}
	if c.ExpireAt != nil && time.Now().UTC().After(*c.ExpireAt) {
		return nil, 0, errors.New("优惠券已过期")
	}
	if c.MaxUses > 0 && c.UsedCount >= c.MaxUses {
		return nil, 0, errors.New("优惠券已领完")
	}
	if planPriceCents < c.MinOrderCents {
		return nil, 0, errors.New("当前套餐金额未达到优惠券使用门槛")
	}

	var discount int64
	switch c.DiscountType {
	case "percent":
		discount = planPriceCents * c.DiscountValue / 100
	case "fixed_cents":
		discount = c.DiscountValue
	default:
		discount = 0
	}
	if discount >= planPriceCents {
		discount = planPriceCents - 100 // keep at least 1 CNY
		if discount < 0 {
			discount = 0
		}
	}
	return &c, discount, nil
}

func (s *BillingService) CheckCouponReferrerConflict(userID uint, couponCode string) error {
	if userID == 0 {
		return nil
	}
	code := strings.ToUpper(strings.TrimSpace(couponCode))
	if code != "" {
		var coupon model.Coupon
		if err := s.db.Select("id", "bound_agent_id").Where("code = ? AND enabled = ?", code, true).First(&coupon).Error; err == nil {
			if coupon.BoundAgentID != nil && *coupon.BoundAgentID > 0 {
				if *coupon.BoundAgentID == userID {
					return errors.New("creator promo codes cannot be redeemed by the owner account")
				}
				// Dedicated creator/KOL promo codes are allowed to combine discount + attribution.
				return nil
			}
		}
	}
	var user model.User
	if err := s.db.Select("id", "referrer_id").First(&user, userID).Error; err != nil {
		return nil
	}
	if user.ReferrerID != nil {
		return errors.New("该优惠券不可与邀请/代理返佣同时使用")
	}
	return nil
}

// ResetDueSubscriptionQuotas resets monthly traffic usage for active paid subscriptions
// whose traffic_reset_at has elapsed. Trial subscriptions are never auto-reset.
func (s *BillingService) ResetDueSubscriptionQuotas() (int64, error) {
	now := time.Now().UTC()
	var due []model.Subscription
	err := s.db.Where("status = ? AND expire_at > ? AND traffic_reset_at <= ?", "active", now, now).Find(&due).Error
	if err != nil {
		return 0, err
	}
	var resetCount int64
	for _, sub := range due {
		nextReset := sub.TrafficResetAt
		if nextReset.IsZero() {
			nextReset = now.Add(30 * 24 * time.Hour)
		} else {
			for !nextReset.After(now) {
				nextReset = nextReset.Add(30 * 24 * time.Hour)
			}
		}
		if nextReset.After(sub.ExpireAt) {
			nextReset = sub.ExpireAt
		}
		res := s.db.Model(&model.Subscription{}).
			Where("id = ? AND status = ? AND traffic_reset_at = ?", sub.ID, "active", sub.TrafficResetAt).
			Updates(map[string]any{
				"traffic_used_bytes": 0,
				"traffic_reset_at":   nextReset,
			})
		if res.Error == nil && res.RowsAffected > 0 {
			resetCount += res.RowsAffected
		}
	}
	return resetCount, nil
}

func (s *BillingService) CreateOrder(userID, planID uint, channel, couponCode string) (*model.Order, map[string]any, error) {
	return s.CreateOrderWithOptions(userID, planID, channel, "", couponCode, "")
}

func (s *BillingService) CreateOrderWithOptions(userID, planID uint, channel, payMode, couponCode, clientIP string) (*model.Order, map[string]any, error) {
	var plan model.Plan
	if err := s.db.Where("id = ? AND enabled = ?", planID, true).First(&plan).Error; err != nil {
		return nil, nil, errors.New("套餐不存在或已下架")
	}
	if channel == "" {
		methods := s.registry.PublicMethods()
		if len(methods) > 0 {
			channel = methods[0].Channel
		} else {
			return nil, nil, errors.New("暂未开启任何支付渠道")
		}
	}
	provider, ok := s.registry.Get(channel)
	if !ok {
		return nil, nil, fmt.Errorf("不支持的支付渠道: %s", channel)
	}
	if !s.registry.IsReady(provider.Channel()) {
		return nil, nil, errors.New("该支付渠道未开启或未配置完成")
	}

	var discount int64
	couponCode = strings.ToUpper(strings.TrimSpace(couponCode))
	if couponCode != "" {
		if err := s.CheckCouponReferrerConflict(userID, couponCode); err != nil {
			return nil, nil, err
		}
		coupon, d, err := s.ValidateCoupon(couponCode, plan.PriceCents)
		if err != nil {
			return nil, nil, err
		}
		discount = d
		// Attribute unreferred buyers to the creator bound to the promo code (never self-refer).
		if coupon != nil && coupon.BoundAgentID != nil && *coupon.BoundAgentID > 0 && *coupon.BoundAgentID != userID {
			_ = s.db.Model(&model.User{}).
				Where("id = ? AND referrer_id IS NULL", userID).
				Update("referrer_id", *coupon.BoundAgentID).Error
		}
	}

	finalAmount := plan.PriceCents - discount
	if finalAmount < 0 {
		finalAmount = 0
	}

	order := &model.Order{
		OrderNo:       generateOrderNo(),
		UserID:        userID,
		PlanID:        plan.ID,
		CouponCode:    couponCode,
		Channel:       provider.Channel(),
		AmountCents:   finalAmount,
		DiscountCents: discount,
		Currency:      plan.Currency,
		Status:        "pending",
	}
	if err := s.db.Create(order).Error; err != nil {
		return nil, nil, err
	}

	pubBase := s.registry.PublicBaseURL()
	notifyURL := ""
	if pubBase != "" {
		notifyURL = pubBase + "/api/v1/webhooks/" + provider.Channel()
	}

	checkout, err := provider.CreateCheckout(payment.CheckoutRequest{
		OrderNo:             order.OrderNo,
		AmountCents:         order.AmountCents,
		OriginalAmountCents: plan.PriceCents,
		DiscountCents:       discount,
		CouponCode:          couponCode,
		Currency:            order.Currency,
		PlanName:            plan.Name,
		DurationDays:        plan.DurationDays,
		PayMode:             payMode,
		ClientIP:            clientIP,
		NotifyURL:           notifyURL,
	})
	if err != nil {
		_ = s.db.Delete(order).Error
		return nil, nil, err
	}

	// For direct USDT-TRC20 mode, assign a unique 0.01 USDT amount offset among pending orders (last 45 min) to prevent collisions.
	if provider.Channel() == "usdt" {
		if gm, _ := checkout["gateway_mode"].(string); gm == "direct" {
			if rawAmt, ok := checkout["usdt_amount"].(string); ok {
				if baseF, err := strconv.ParseFloat(rawAmt, 64); err == nil {
					units := s.allocateUniqueUSDTUnits(order.ID, int64(math.Round(baseF*100)))
					formatted := fmt.Sprintf("%.2f", float64(units)/100.0)
					checkout["usdt_amount"] = formatted
					_ = s.db.Model(order).Update("external_ref", fmt.Sprintf("TRC20_EXPECT:%d", units)).Error
					order.ExternalRef = fmt.Sprintf("TRC20_EXPECT:%d", units)
				}
			}
		}
	}

	return order, checkout, nil
}

func (s *BillingService) allocateUniqueUSDTUnits(excludeOrderID uint, baseUnits int64) int64 {
	if baseUnits < 1 {
		baseUnits = 1
	}
	cutoff := time.Now().UTC().Add(-45 * time.Minute)
	var pending []model.Order
	_ = s.db.Where("channel = ? AND status = ? AND created_at >= ? AND id <> ?", "usdt", "pending", cutoff, excludeOrderID).Find(&pending).Error
	used := make(map[int64]bool, len(pending))
	for _, o := range pending {
		if strings.HasPrefix(o.ExternalRef, "TRC20_EXPECT:") {
			if v, err := strconv.ParseInt(strings.TrimPrefix(o.ExternalRef, "TRC20_EXPECT:"), 10, 64); err == nil {
				used[v] = true
			}
		}
	}
	for offset := int64(0); offset < 99; offset++ {
		cand := baseUnits + offset
		if !used[cand] {
			return cand
		}
	}
	return baseUnits
}

// PollUSDTDirectOrders checks TronGrid for confirmed incoming USDT-TRC20 transfers matching pending direct orders.
func (s *BillingService) PollUSDTDirectOrders() int {
	if s.registry == nil || !s.registry.IsReady("usdt") {
		return 0
	}
	rt := s.registry.GetRuntime("usdt")
	if strings.ToLower(strings.TrimSpace(rt.GatewayMode)) != "" && strings.ToLower(strings.TrimSpace(rt.GatewayMode)) != "direct" {
		return 0
	}
	cutoff := time.Now().UTC().Add(-45 * time.Minute)
	var pending []model.Order
	if err := s.db.Where("channel = ? AND status = ? AND created_at >= ?", "usdt", "pending", cutoff).Find(&pending).Error; err != nil || len(pending) == 0 {
		return 0
	}
	transfers, err := payment.FetchRecentTronGridUSDT(rt.APIBaseURL, rt.APIKey, rt.WalletAddress, cutoff.UnixMilli())
	if err != nil || len(transfers) == 0 {
		return 0
	}
	settled := 0
	for _, o := range pending {
		if !strings.HasPrefix(o.ExternalRef, "TRC20_EXPECT:") {
			continue
		}
		wantUnits, err := strconv.ParseInt(strings.TrimPrefix(o.ExternalRef, "TRC20_EXPECT:"), 10, 64)
		if err != nil || wantUnits <= 0 {
			continue
		}
		for _, tr := range transfers {
			if tr.AmountUnits == wantUnits && tr.TimestampMs >= o.CreatedAt.Add(-2*time.Minute).UnixMilli() {
				if _, _, err := s.CompleteOrder(o.OrderNo, "usdt", "TRC20-"+tr.TxID, fmt.Sprintf(`{"txid":"%s","usdt_units":%d}`, tr.TxID, tr.AmountUnits)); err == nil {
					settled++
					break
				}
			}
		}
	}
	return settled
}

func (s *BillingService) GetUserOrder(userID uint, orderNo string) (*model.Order, error) {
	var o model.Order
	if err := s.db.Where("user_id = ? AND order_no = ?", userID, strings.TrimSpace(orderNo)).First(&o).Error; err != nil {
		return nil, errors.New("订单不存在")
	}
	return &o, nil
}

func (s *BillingService) ProcessWebhook(channel string, headers map[string]string, body []byte) (*model.Order, string, error) {
	provider, ok := s.registry.Get(channel)
	if !ok {
		return nil, "", fmt.Errorf("unknown payment channel: %s", channel)
	}
	if !s.registry.IsReady(provider.Channel()) {
		return nil, "", errors.New("该支付渠道未开启或未配置完成，拒绝回调")
	}
	res, err := provider.VerifyWebhook(headers, body)
	if err != nil {
		return nil, "", err
	}
	switch res.EventType {
	case "refund", "chargeback":
		if err := s.RefundOrder(res.OrderNo, res.RawPayload); err != nil {
			return nil, res.EventType, err
		}
		var o model.Order
		_ = s.db.Where("order_no = ?", res.OrderNo).First(&o).Error
		return &o, res.EventType, nil
	case "subscription_status":
		if err := s.syncStripeSubscriptionStatus(res); err != nil {
			return nil, res.EventType, err
		}
		return nil, res.EventType, nil
	case "renew":
		order, _, err := s.RenewOrder(res.OrderNo, provider.Channel(), res.ExternalTxID, res.AmountCents, res.RawPayload)
		if err == nil && provider.Channel() == "stripe" && order != nil && order.UserID > 0 {
			s.persistStripeLinks(order.UserID, res.CustomerID, res.SubscriptionID, true)
		}
		return order, res.EventType, err
	default:
		order, _, err := s.CompleteOrder(res.OrderNo, provider.Channel(), res.ExternalTxID, res.RawPayload)
		if err == nil && provider.Channel() == "stripe" && order != nil && order.UserID > 0 {
			s.persistStripeLinks(order.UserID, res.CustomerID, res.SubscriptionID, res.SubscriptionID != "")
		}
		return order, res.EventType, err
	}
}

func (s *BillingService) persistStripeLinks(userID uint, customerID, subscriptionID string, resetCancel bool) {
	if customerID != "" {
		_ = s.db.Model(&model.User{}).Where("id = ?", userID).Update("stripe_customer_id", customerID).Error
	}
	subUpdates := map[string]any{}
	if subscriptionID != "" {
		subUpdates["stripe_subscription_id"] = subscriptionID
	}
	if resetCancel {
		subUpdates["cancel_at_period_end"] = false
	}
	if len(subUpdates) > 0 {
		_ = s.db.Model(&model.Subscription{}).Where("user_id = ?", userID).Updates(subUpdates).Error
	}
}

func (s *BillingService) syncStripeSubscriptionStatus(res *payment.WebhookResult) error {
	if res == nil || !res.HasCancelFlag {
		return nil
	}
	var userID uint
	if res.SubscriptionID != "" {
		var sub model.Subscription
		if err := s.db.Select("id", "user_id").Where("stripe_subscription_id = ?", res.SubscriptionID).First(&sub).Error; err == nil {
			userID = sub.UserID
		}
	}
	if userID == 0 && res.OrderNo != "" {
		var ord model.Order
		if err := s.db.Select("user_id").Where("order_no = ?", res.OrderNo).First(&ord).Error; err == nil {
			userID = ord.UserID
		}
	}
	if userID == 0 {
		return errors.New("matching subscription not found for Stripe lifecycle event")
	}
	updates := map[string]any{"cancel_at_period_end": res.CancelAtPeriodEnd}
	if res.SubscriptionID != "" {
		updates["stripe_subscription_id"] = res.SubscriptionID
	}
	return s.db.Model(&model.Subscription{}).Where("user_id = ?", userID).Updates(updates).Error
}

// CreateBillingPortalSession creates a Stripe self-service billing portal link for an authenticated user.
func (s *BillingService) CreateBillingPortalSession(userID uint, returnURL string) (string, error) {
	var user model.User
	if err := s.db.Select("id", "stripe_customer_id").First(&user, userID).Error; err != nil {
		return "", errors.New("user not found")
	}
	if strings.TrimSpace(user.StripeCustomerID) == "" {
		return "", errors.New("no Stripe subscription profile linked to this account yet")
	}
	provider, ok := s.registry.Get("stripe")
	if !ok || !s.registry.IsReady("stripe") {
		return "", errors.New("Stripe billing portal is not enabled")
	}
	sp, ok := provider.(*payment.StripeProvider)
	if !ok {
		return "", errors.New("Stripe provider unavailable")
	}
	return sp.CreateBillingPortalSession(user.StripeCustomerID, returnURL)
}

// SendDueRenewalReminders emails active subscribers once per cycle within 7 days before expire_at.
func (s *BillingService) SendDueRenewalReminders(ctx context.Context, mailSvc *MailService, portalBaseURL string) (int, error) {
	if mailSvc == nil {
		return 0, nil
	}
	now := time.Now().UTC()
	horizon := now.Add(7 * 24 * time.Hour)
	var due []model.Subscription
	err := s.db.Where(
		"status = ? AND expire_at > ? AND expire_at <= ? AND (renewal_reminder_sent_for IS NULL OR renewal_reminder_sent_for < expire_at)",
		"active", now, horizon,
	).Find(&due).Error
	if err != nil {
		return 0, err
	}
	manageURL := "https://swiftbird.app/account"
	if base := strings.TrimRight(strings.TrimSpace(portalBaseURL), "/"); base != "" {
		manageURL = base + "/account"
	}
	sent := 0
	for _, sub := range due {
		var user model.User
		if err := s.db.Select("id", "email").First(&user, sub.UserID).Error; err != nil || user.Email == nil || strings.TrimSpace(*user.Email) == "" {
			continue
		}
		if err := mailSvc.SendRenewalReminderEmail(ctx, *user.Email, sub.PlanName, sub.ExpireAt, manageURL, sub.CancelAtPeriodEnd); err != nil {
			continue
		}
		expCopy := sub.ExpireAt
		if err := s.db.Model(&model.Subscription{}).Where("id = ?", sub.ID).
			Update("renewal_reminder_sent_for", &expCopy).Error; err == nil {
			sent++
		}
	}
	return sent, nil
}

// RenewOrder idempotently creates a distinct renewal order from an original subscription order,
// extends the user's subscription, and credits single-tier renewal commissions under hold controls.
func (s *BillingService) RenewOrder(originOrderNo, channel, externalTxID string, amountCents int64, rawPayload string) (*model.Order, *model.Subscription, error) {
	var (
		renewalOrder model.Order
		sub          model.Subscription
	)
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var existingTx model.PaymentTransaction
		if externalTxID != "" {
			if err := tx.Where("external_tx_id = ?", externalTxID).First(&existingTx).Error; err == nil {
				_ = tx.Where("order_no = ?", existingTx.OrderNo).First(&renewalOrder).Error
				if renewalOrder.UserID > 0 {
					_ = tx.Where("user_id = ?", renewalOrder.UserID).First(&sub).Error
				}
				return nil
			}
		}

		var origin model.Order
		if err := tx.Where("order_no = ?", strings.TrimSpace(originOrderNo)).First(&origin).Error; err != nil {
			return errors.New("origin subscription order not found")
		}
		var plan model.Plan
		if err := tx.First(&plan, origin.PlanID).Error; err != nil {
			return err
		}

		chargeAmt := amountCents
		if chargeAmt <= 0 {
			chargeAmt = plan.PriceCents
		}
		now := time.Now().UTC()
		renewalOrder = model.Order{
			OrderNo:     generateOrderNo(),
			UserID:      origin.UserID,
			PlanID:      origin.PlanID,
			Channel:     channel,
			AmountCents: chargeAmt,
			Currency:    origin.Currency,
			Status:      "provisioned",
			ExternalRef: externalTxID,
			PaidAt:      &now,
		}
		if err := tx.Create(&renewalOrder).Error; err != nil {
			return err
		}

		ptx := model.PaymentTransaction{
			OrderNo:      renewalOrder.OrderNo,
			Channel:      channel,
			ExternalTxID: externalTxID,
			EventType:    "renew",
			AmountCents:  chargeAmt,
			RawPayload:   rawPayload,
			Verified:     true,
		}
		if err := tx.Create(&ptx).Error; err != nil {
			return err
		}

		appliedSub, err := applyPlanToSubscriptionTx(tx, origin.UserID, &plan)
		if err != nil {
			return err
		}
		sub = *appliedSub

		if err := s.recordCommissionsAndInviteBonusTx(tx, &renewalOrder); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &renewalOrder, &sub, nil
}

// CompleteOrder atomically marks an order paid, provisions/extends subscription,
// increments coupon usage, grants first-order invite bonus days, and writes frozen affiliate commissions.
func (s *BillingService) CompleteOrder(orderNo, channel, externalTxID, rawPayload string) (*model.Order, *model.Subscription, error) {
	var (
		order model.Order
		sub   model.Subscription
	)

	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_no = ?", orderNo).First(&order).Error; err != nil {
			return errors.New("order not found")
		}
		if order.Status == "provisioned" {
			return tx.Where("user_id = ?", order.UserID).First(&sub).Error
		}
		if order.Status != "pending" && order.Status != "paid" {
			return fmt.Errorf("cannot complete order in status %s", order.Status)
		}

		var plan model.Plan
		if err := tx.First(&plan, order.PlanID).Error; err != nil {
			return err
		}

		now := time.Now().UTC()
		order.Status = "provisioned"
		order.ExternalRef = externalTxID
		order.PaidAt = &now
		if err := tx.Save(&order).Error; err != nil {
			return err
		}

		if order.CouponCode != "" {
			_ = tx.Model(&model.Coupon{}).Where("code = ?", order.CouponCode).
				UpdateColumn("used_count", gorm.Expr("used_count + 1")).Error
		}

		ptx := model.PaymentTransaction{
			OrderNo:      order.OrderNo,
			Channel:      channel,
			ExternalTxID: externalTxID,
			EventType:    "charge",
			AmountCents:  order.AmountCents,
			RawPayload:   rawPayload,
			Verified:     true,
		}
		if err := tx.Create(&ptx).Error; err != nil {
			return err
		}

		appliedSub, err := applyPlanToSubscriptionTx(tx, order.UserID, &plan)
		if err != nil {
			return err
		}
		sub = *appliedSub

		if err := s.recordCommissionsAndInviteBonusTx(tx, &order); err != nil {
			return err
		}
		return nil
	})
	if err != nil {
		return nil, nil, err
	}
	return &order, &sub, nil
}

func (s *BillingService) RefundOrder(orderNo, reason string) error {
	return s.db.Transaction(func(tx *gorm.DB) error {
		var order model.Order
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("order_no = ?", orderNo).First(&order).Error; err != nil {
			return err
		}
		if order.Status == "refunded" {
			return nil
		}
		order.Status = "refunded"
		if err := tx.Save(&order).Error; err != nil {
			return err
		}
		// Claw back both frozen and not-yet-withdrawn available commissions.
		if err := tx.Model(&model.CommissionLedger{}).
			Where("order_id = ? AND status IN ?", order.ID, []string{"frozen", "available"}).
			Update("status", "clawed_back").Error; err != nil {
			return err
		}
		// For commissions already withdrawn prior to a late refund/chargeback,
		// record a negative adjustment row against future available payouts.
		var paidOut []model.CommissionLedger
		if err := tx.Where("order_id = ? AND status = ? AND amount_cents > 0", order.ID, "withdrawn").
			Find(&paidOut).Error; err != nil {
			return err
		}
		now := time.Now().UTC()
		for _, l := range paidOut {
			adj := model.CommissionLedger{
				BeneficiaryID: l.BeneficiaryID,
				SourceUserID:  l.SourceUserID,
				OrderID:       l.OrderID,
				Level:         l.Level,
				RateBps:       l.RateBps,
				AmountCents:   -l.AmountCents,
				Currency:      l.Currency,
				Status:        "available",
				UnfreezeAt:    now,
			}
			if err := tx.Create(&adj).Error; err != nil {
				return err
			}
		}
		_ = tx.Create(&model.PaymentTransaction{
			OrderNo:      order.OrderNo,
			Channel:      order.Channel,
			ExternalTxID: "REFUND-" + order.OrderNo,
			EventType:    "refund",
			AmountCents:  -order.AmountCents,
			RawPayload:   reason,
			Verified:     true,
		}).Error
		return nil
	})
}

func (s *BillingService) RedeemCode(userID uint, rawCode string) (*model.Subscription, *model.Plan, error) {
	code := strings.ToUpper(strings.TrimSpace(rawCode))
	if code == "" {
		return nil, nil, errors.New("empty redemption code")
	}

	var (
		sub  model.Subscription
		plan model.Plan
	)
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var rc model.RedemptionCode
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("code = ?", code).First(&rc).Error; err != nil {
			return errors.New("兑换码不存在")
		}
		if rc.Status != "unused" {
			return errors.New("兑换码已被使用或失效")
		}
		if rc.ExpireAt != nil && time.Now().UTC().After(*rc.ExpireAt) {
			return errors.New("兑换码已过期")
		}
		if err := tx.First(&plan, rc.PlanID).Error; err != nil {
			return errors.New("兑换码关联套餐不存在")
		}

		now := time.Now().UTC()
		rc.Status = "used"
		rc.UsedByUID = &userID
		rc.UsedAt = &now
		if err := tx.Save(&rc).Error; err != nil {
			return err
		}

		applied, err := applyPlanToSubscriptionTx(tx, userID, &plan)
		if err != nil {
			return err
		}
		sub = *applied

		order := model.Order{
			OrderNo:     generateOrderNo(),
			UserID:      userID,
			PlanID:      plan.ID,
			Channel:     "redeem",
			AmountCents: 0,
			Currency:    plan.Currency,
			Status:      "provisioned",
			ExternalRef: rc.Code,
			PaidAt:      &now,
		}
		return tx.Create(&order).Error
	})
	if err != nil {
		return nil, nil, err
	}
	return &sub, &plan, nil
}

func (s *BillingService) GenerateRedemptionBatch(planID uint, count int, validDays int) (string, []model.RedemptionCode, error) {
	if count <= 0 || count > 500 {
		return "", nil, errors.New("count must be 1..500")
	}
	var plan model.Plan
	if err := s.db.First(&plan, planID).Error; err != nil {
		return "", nil, errors.New("plan not found")
	}
	if validDays <= 0 {
		validDays = 180
	}
	batchNo := fmt.Sprintf("BATCH-%s", time.Now().UTC().Format("20060102-150405"))
	exp := time.Now().UTC().Add(time.Duration(validDays) * 24 * time.Hour)
	codes := make([]model.RedemptionCode, 0, count)
	for i := 0; i < count; i++ {
		codes = append(codes, model.RedemptionCode{
			BatchNo:  batchNo,
			Code:     generateRedeemCode(),
			PlanID:   plan.ID,
			Status:   "unused",
			ExpireAt: &exp,
		})
	}
	if err := s.db.Create(&codes).Error; err != nil {
		return "", nil, err
	}
	return batchNo, codes, nil
}

func applyPlanToSubscriptionTx(tx *gorm.DB, userID uint, plan *model.Plan) (*model.Subscription, error) {
	now := time.Now().UTC()
	var sub model.Subscription
	err := tx.Where("user_id = ?", userID).First(&sub).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		pid := plan.ID
		sub = model.Subscription{
			UserID:            userID,
			PlanID:            &pid,
			PlanName:          plan.Name,
			MaxDevices:        plan.MaxDevices,
			TrafficQuotaBytes: plan.MonthlyTrafficBytes,
			TrafficUsedBytes:  0,
			ExpireAt:          now.Add(time.Duration(plan.DurationDays) * 24 * time.Hour),
			TrafficResetAt:    now.Add(30 * 24 * time.Hour),
			Status:            "active",
		}
		if err := tx.Create(&sub).Error; err != nil {
			return nil, err
		}
		return &sub, nil
	} else if err != nil {
		return nil, err
	}

	baseTime := now
	if sub.Status == "active" && sub.ExpireAt.After(now) {
		baseTime = sub.ExpireAt
	}
	pid := plan.ID
	sub.PlanID = &pid
	sub.PlanName = plan.Name
	if plan.MaxDevices > sub.MaxDevices || sub.Status != "active" {
		sub.MaxDevices = plan.MaxDevices
	}
	sub.TrafficQuotaBytes = plan.MonthlyTrafficBytes
	if sub.Status != "active" {
		sub.TrafficUsedBytes = 0
		sub.TrafficResetAt = now.Add(30 * 24 * time.Hour)
	}
	sub.ExpireAt = baseTime.Add(time.Duration(plan.DurationDays) * 24 * time.Hour)
	sub.Status = "active"
	if err := tx.Save(&sub).Error; err != nil {
		return nil, err
	}
	return &sub, nil
}

func (s *BillingService) sharesNonLoopbackIPTx(tx *gorm.DB, userA, userB uint) bool {
	var ipsA []string
	tx.Model(&model.UserDevice{}).
		Where("user_id = ? AND last_ip <> '' AND last_ip <> '127.0.0.1' AND last_ip <> '::1'", userA).
		Distinct("last_ip").Pluck("last_ip", &ipsA)
	if len(ipsA) == 0 {
		return false
	}
	var shared int64
	tx.Model(&model.UserDevice{}).
		Where("user_id = ? AND last_ip IN ?", userB, ipsA).
		Count(&shared)
	return shared > 0
}

func (s *BillingService) recordCommissionsAndInviteBonusTx(tx *gorm.DB, order *model.Order) error {
	if order.AmountCents <= 0 {
		return nil
	}
	var buyer model.User
	if err := tx.First(&buyer, order.UserID).Error; err != nil || buyer.ReferrerID == nil {
		return nil
	}
	// Anti-self-referral guard: block identical account or shared non-loopback device IP.
	if *buyer.ReferrerID == buyer.ID || s.sharesNonLoopbackIPTx(tx, buyer.ID, *buyer.ReferrerID) {
		return nil
	}

	holdDays := s.affiliateHoldDays()
	rewardDays := s.inviteRewardDays()
	unfreezeAt := time.Now().UTC().Add(time.Duration(holdDays) * 24 * time.Hour)
	currency := strings.ToUpper(strings.TrimSpace(order.Currency))
	if currency == "" {
		currency = "USD"
	}

	// One-time give-get invite bonus on invitee's first paid order.
	var existingReward int64
	tx.Model(&model.InviteRewardLog{}).Where("invitee_id = ?", buyer.ID).Count(&existingReward)
	if existingReward == 0 && rewardDays > 0 {
		_ = tx.Create(&model.InviteRewardLog{
			InviterID:  *buyer.ReferrerID,
			InviteeID:  buyer.ID,
			RewardDays: rewardDays,
			OrderID:    order.ID,
		}).Error
		extendSub := func(uid uint, days int) {
			var sub model.Subscription
			if err := tx.Where("user_id = ?", uid).First(&sub).Error; err == nil {
				base := time.Now().UTC()
				if sub.ExpireAt.After(base) {
					base = sub.ExpireAt
				}
				sub.ExpireAt = base.Add(time.Duration(days) * 24 * time.Hour)
				if sub.Status == "expired" {
					sub.Status = "active"
				}
				_ = tx.Save(&sub).Error
			}
		}
		extendSub(*buyer.ReferrerID, rewardDays)
		if s.inviteRewardBoth() {
			extendSub(buyer.ID, rewardDays)
		}
	}

	var ref1 model.User
	if err := tx.First(&ref1, *buyer.ReferrerID).Error; err == nil {
		rateBps := 2000
		var ap model.AgentProfile
		if err := tx.Where("user_id = ? AND status = ?", ref1.ID, "active").First(&ap).Error; err == nil {
			rateBps = ap.CommissionRateBps
		}
		amt := order.AmountCents * int64(rateBps) / 10000
		if amt > 0 {
			_ = tx.Create(&model.CommissionLedger{
				BeneficiaryID: ref1.ID,
				SourceUserID:  buyer.ID,
				OrderID:       order.ID,
				Level:         1,
				RateBps:       rateBps,
				AmountCents:   amt,
				Currency:      currency,
				Status:        "frozen",
				UnfreezeAt:    unfreezeAt,
			}).Error
		}
		// Single-tier (L1) only by default for overseas compliance; enable L2 explicitly via env if needed.
		if s.affiliateEnableL2() && ref1.ReferrerID != nil && *ref1.ReferrerID != buyer.ID {
			amt2 := order.AmountCents * 500 / 10000
			if amt2 > 0 {
				_ = tx.Create(&model.CommissionLedger{
					BeneficiaryID: *ref1.ReferrerID,
					SourceUserID:  buyer.ID,
					OrderID:       order.ID,
					Level:         2,
					RateBps:       500,
					AmountCents:   amt2,
					Currency:      currency,
					Status:        "frozen",
					UnfreezeAt:    unfreezeAt,
				}).Error
			}
		}
	}
	return nil
}

func generateOrderNo() string {
	b := make([]byte, 4)
	_, _ = rand.Read(b)
	return fmt.Sprintf("SB%s%s", time.Now().UTC().Format("20060102150405"), strings.ToUpper(hex.EncodeToString(b)))
}

func generateRedeemCode() string {
	b := make([]byte, 6)
	_, _ = rand.Read(b)
	h := strings.ToUpper(hex.EncodeToString(b))
	return fmt.Sprintf("SB-%s-%s-%s", h[0:4], h[4:8], h[8:12])
}
