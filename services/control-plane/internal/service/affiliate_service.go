package service

import (
	"errors"
	"strings"
	"time"

	"gorm.io/gorm"
	"gorm.io/gorm/clause"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/model"
)

type AgentOverview struct {
	Profile            model.AgentProfile `json:"profile"`
	InviteCode         string             `json:"invite_code"`
	TotalReferrals     int64              `json:"total_referrals"`
	PaidReferrals      int64              `json:"paid_referrals"`
	ConversionRatePct  float64            `json:"conversion_rate_pct"`
	FrozenCents        int64              `json:"frozen_cents"`
	AvailableCents     int64              `json:"available_cents"`
	WithdrawnCents     int64              `json:"withdrawn_cents"`
	ClawedBackCents    int64              `json:"clawed_back_cents"`
	PendingWithdrawals int64              `json:"pending_withdrawals"`
}

type AffiliateService struct {
	db *gorm.DB
}

func NewAffiliateService(db *gorm.DB) *AffiliateService {
	return &AffiliateService{db: db}
}

func (s *AffiliateService) EnsureAgentProfile(userID uint, channelCode string, rateBps int) (*model.AgentProfile, error) {
	if rateBps <= 0 || rateBps > 6000 {
		rateBps = 2000
	}
	var ap model.AgentProfile
	err := s.db.Where("user_id = ?", userID).First(&ap).Error
	if err == nil {
		if channelCode != "" {
			ap.ChannelCode = strings.ToUpper(strings.TrimSpace(channelCode))
		}
		ap.CommissionRateBps = rateBps
		ap.Status = "active"
		if err := s.db.Save(&ap).Error; err != nil {
			return nil, err
		}
		_ = s.db.Model(&model.User{}).Where("id = ? AND role = ?", userID, "user").Update("role", "agent").Error
		return &ap, nil
	}

	if channelCode == "" {
		channelCode = "CH" + strings.ToUpper(generateInviteCode())
	}
	ap = model.AgentProfile{
		UserID:            userID,
		ChannelCode:       strings.ToUpper(strings.TrimSpace(channelCode)),
		Level:             1,
		CommissionRateBps: rateBps,
		Status:            "active",
	}
	if err := s.db.Create(&ap).Error; err != nil {
		return nil, err
	}
	_ = s.db.Model(&model.User{}).Where("id = ? AND role = ?", userID, "user").Update("role", "agent").Error
	return &ap, nil
}

func (s *AffiliateService) GetAgentOverview(userID uint) (*AgentOverview, error) {
	var user model.User
	if err := s.db.First(&user, userID).Error; err != nil {
		return nil, err
	}
	var ap model.AgentProfile
	if err := s.db.Where("user_id = ?", userID).First(&ap).Error; err != nil {
		return nil, errors.New("agent profile not found")
	}

	var totalRefs int64
	s.db.Model(&model.User{}).Where("referrer_id = ?", userID).Count(&totalRefs)

	var paidRefs int64
	s.db.Model(&model.CommissionLedger{}).
		Where("beneficiary_id = ? AND level = 1 AND status <> ?", userID, "clawed_back").
		Distinct("source_user_id").Count(&paidRefs)

	var frozen, available, withdrawn, clawed int64
	s.db.Model(&model.CommissionLedger{}).Where("beneficiary_id = ? AND status = ?", userID, "frozen").Select("COALESCE(SUM(amount_cents),0)").Scan(&frozen)
	s.db.Model(&model.CommissionLedger{}).Where("beneficiary_id = ? AND status = ?", userID, "available").Select("COALESCE(SUM(amount_cents),0)").Scan(&available)
	s.db.Model(&model.CommissionLedger{}).Where("beneficiary_id = ? AND status = ?", userID, "withdrawn").Select("COALESCE(SUM(amount_cents),0)").Scan(&withdrawn)
	s.db.Model(&model.CommissionLedger{}).Where("beneficiary_id = ? AND status = ?", userID, "clawed_back").Select("COALESCE(SUM(amount_cents),0)").Scan(&clawed)

	var pendingW int64
	s.db.Model(&model.WithdrawalRequest{}).Where("agent_user_id = ? AND status IN ?", userID, []string{"pending", "approved"}).Select("COALESCE(SUM(amount_cents),0)").Scan(&pendingW)

	conv := 0.0
	if totalRefs > 0 {
		conv = float64(paidRefs) * 100.0 / float64(totalRefs)
	}

	return &AgentOverview{
		Profile:            ap,
		InviteCode:         user.InviteCode,
		TotalReferrals:     totalRefs,
		PaidReferrals:      paidRefs,
		ConversionRatePct:  conv,
		FrozenCents:        frozen,
		AvailableCents:     available - pendingW,
		WithdrawnCents:     withdrawn,
		ClawedBackCents:    clawed,
		PendingWithdrawals: pendingW,
	}, nil
}

// SettleMatureCommissions moves frozen commissions whose unfreeze_at <= cutoff (or all if forceAll) into available.
func (s *AffiliateService) SettleMatureCommissions(forceAll bool) (int64, error) {
	q := s.db.Model(&model.CommissionLedger{}).Where("status = ?", "frozen")
	if !forceAll {
		q = q.Where("unfreeze_at <= ?", time.Now().UTC())
	}
	res := q.Update("status", "available")
	return res.RowsAffected, res.Error
}

func (s *AffiliateService) RequestWithdrawal(agentUserID uint, amountCents int64, method, account string) (*model.WithdrawalRequest, error) {
	if amountCents < 1000 {
		return nil, errors.New("最低提现金额为 ¥10.00 (1000 cents)")
	}
	account = strings.TrimSpace(account)
	if account == "" {
		return nil, errors.New("收款账号不能为空")
	}
	if method == "" {
		method = "alipay"
	}

	var wr model.WithdrawalRequest
	err := s.db.Transaction(func(tx *gorm.DB) error {
		var available int64
		tx.Model(&model.CommissionLedger{}).
			Where("beneficiary_id = ? AND status = ?", agentUserID, "available").
			Select("COALESCE(SUM(amount_cents),0)").Scan(&available)

		var pending int64
		tx.Model(&model.WithdrawalRequest{}).
			Where("agent_user_id = ? AND status IN ?", agentUserID, []string{"pending", "approved"}).
			Select("COALESCE(SUM(amount_cents),0)").Scan(&pending)

		if amountCents > available-pending {
			return errors.New("可提现余额不足")
		}
		wr = model.WithdrawalRequest{
			AgentUserID:   agentUserID,
			AmountCents:   amountCents,
			PayoutMethod:  method,
			PayoutAccount: account,
			Status:        "pending",
		}
		return tx.Create(&wr).Error
	})
	if err != nil {
		return nil, err
	}
	return &wr, nil
}

func (s *AffiliateService) ReviewWithdrawal(id uint, decision, note string) (*model.WithdrawalRequest, error) {
	decision = strings.ToLower(strings.TrimSpace(decision))
	if decision != "paid" && decision != "rejected" && decision != "approved" {
		return nil, errors.New("decision must be approved | paid | rejected")
	}

	var wr model.WithdrawalRequest
	err := s.db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).First(&wr, id).Error; err != nil {
			return errors.New("withdrawal request not found")
		}
		if wr.Status == "paid" || wr.Status == "rejected" {
			return errors.New("withdrawal already finalized")
		}
		now := time.Now().UTC()
		wr.Status = decision
		wr.ReviewerNote = note
		wr.ProcessedAt = &now
		if err := tx.Save(&wr).Error; err != nil {
			return err
		}

		if decision == "paid" {
			// Consume available ledgers FIFO up to withdrawal amount
			var ledgers []model.CommissionLedger
			if err := tx.Where("beneficiary_id = ? AND status = ?", wr.AgentUserID, "available").
				Order("id asc").Find(&ledgers).Error; err != nil {
				return err
			}
			remaining := wr.AmountCents
			for i := range ledgers {
				if remaining <= 0 {
					break
				}
				if ledgers[i].AmountCents <= remaining {
					remaining -= ledgers[i].AmountCents
					ledgers[i].Status = "withdrawn"
					if err := tx.Save(&ledgers[i]).Error; err != nil {
						return err
					}
				} else {
					// Split ledger row cleanly so residual stays available
					residual := ledgers[i].AmountCents - remaining
					ledgers[i].AmountCents = remaining
					ledgers[i].Status = "withdrawn"
					if err := tx.Save(&ledgers[i]).Error; err != nil {
						return err
					}
					split := model.CommissionLedger{
						BeneficiaryID: ledgers[i].BeneficiaryID,
						SourceUserID:  ledgers[i].SourceUserID,
						OrderID:       ledgers[i].OrderID,
						Level:         ledgers[i].Level,
						RateBps:       ledgers[i].RateBps,
						AmountCents:   residual,
						Status:        "available",
						UnfreezeAt:    ledgers[i].UnfreezeAt,
					}
					if err := tx.Create(&split).Error; err != nil {
						return err
					}
					remaining = 0
				}
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	return &wr, nil
}
