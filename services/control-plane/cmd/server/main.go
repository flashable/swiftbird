package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/api"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/config"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/crypto"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/payment"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/service"
	"github.com/swiftbird/ai-vpn-system/services/control-plane/internal/store"
)

func main() {
	cfg, err := config.Load()
	if err != nil {
		log.Fatalf("load config: %v", err)
	}

	db, err := store.OpenDB(cfg)
	if err != nil {
		log.Fatalf("open db: %v", err)
	}

	var stateStore store.StateStore
	if cfg.RedisAddr == "" {
		stateStore, err = store.NewSQLiteStateStore(db)
		if err != nil {
			log.Fatalf("init sqlite state store: %v", err)
		}
		log.Printf("[state-store] using persistent SQLite state store")
	} else {
		stateStore, err = store.NewStateStore(cfg)
		if err != nil {
			log.Fatalf("init state store: %v", err)
		}
		log.Printf("[state-store] using %s state store", stateStore.BackendName())
	}

	signer, err := crypto.NewSigner(cfg.ConfigSigningSeedHex)
	if err != nil {
		log.Fatalf("init config signer: %v", err)
	}

	payRegistry := payment.NewRegistry(map[string]string{
		"apple_iap":   os.Getenv("APPLE_IAP_WEBHOOK_SECRET"),
		"google_play": os.Getenv("GOOGLE_PLAY_RTDN_TOKEN"),
		"stripe":      os.Getenv("STRIPE_WEBHOOK_SECRET"),
		"alipay":      os.Getenv("ALIPAY_SIGN_SECRET"),
		"wechat":      os.Getenv("WECHAT_APIV3_KEY"),
		"usdt":        os.Getenv("USDT_WEBHOOK_SECRET"),
	}, cfg.AppEnv != "production")

	authSvc := service.NewAuthService(db, cfg)
	billingSvc := service.NewBillingService(db, payRegistry)
	billingSvc.SetConfig(cfg)
	affiliateSvc := service.NewAffiliateService(db)
	affiliateSvc.SetConfig(cfg)
	connectSvc := service.NewConnectService(db, stateStore, signer)
	pollerSvc := service.NewPoolPoller(db)

	srv := api.NewServer(cfg, db, stateStore, signer, authSvc, billingSvc, affiliateSvc, connectSvc, pollerSvc)

	// Hourly background commission unfreeze & monthly quota reset scheduler
	bgCtx, bgCancel := context.WithCancel(context.Background())
	defer bgCancel()
	go func() {
		if resetN, err := billingSvc.ResetDueSubscriptionQuotas(); err == nil && resetN > 0 {
			log.Printf("[quota-scheduler] reset %d subscriptions", resetN)
		}
		ticker := time.NewTicker(1 * time.Hour)
		defer ticker.Stop()
		for {
			select {
			case <-bgCtx.Done():
				return
			case <-ticker.C:
				if settled, err := affiliateSvc.SettleMatureCommissions(false); err == nil && settled > 0 {
					log.Printf("[affiliate-scheduler] settled %d mature commissions", settled)
				}
				if resetN, err := billingSvc.ResetDueSubscriptionQuotas(); err == nil && resetN > 0 {
					log.Printf("[quota-scheduler] reset %d subscriptions", resetN)
				}
				portalBase := os.Getenv("PORTAL_BASE_URL")
				if portalBase == "" {
					portalBase = os.Getenv("PUBLIC_BASE_URL")
				}
				if sentN, err := billingSvc.SendDueRenewalReminders(bgCtx, srv.Mail(), portalBase); err == nil && sentN > 0 {
					log.Printf("[renewal-reminder] sent %d upcoming renewal notices", sentN)
				}
			}
		}
	}()
	go func() {
		pollTicker := time.NewTicker(15 * time.Minute)
		defer pollTicker.Stop()
		// Initial fast node probe on boot
		_ = pollerSvc.RunOnce(bgCtx, false)
		for {
			select {
			case <-bgCtx.Done():
				return
			case <-pollTicker.C:
				s := pollerSvc.RunOnce(bgCtx, true)
				log.Printf("[pool-poller] polled nodes=%d reachable=%d offers=%d", s.PolledNodes, s.ReachableNodes, s.PolledOffers)
			}
		}
	}()
	// Direct USDT-TRC20 on-chain confirmation poller (every 30s; no-op when unconfigured or no pending orders)
	go func() {
		ticker := time.NewTicker(30 * time.Second)
		defer ticker.Stop()
		for {
			select {
			case <-bgCtx.Done():
				return
			case <-ticker.C:
				if settled := billingSvc.PollUSDTDirectOrders(); settled > 0 {
					log.Printf("[usdt-poller] auto-settled %d direct TRC20 orders", settled)
				}
			}
		}
	}()
	// AI Ops autonomous patrol loop (checks every minute whether interval elapsed)
	go func() {
		ticker := time.NewTicker(1 * time.Minute)
		defer ticker.Stop()
		var lastPatrol time.Time
		for {
			select {
			case <-bgCtx.Done():
				return
			case now := <-ticker.C:
				aiCfg := srv.Settings().GetAIConfig(false)
				if !aiCfg.AutoPatrolEnabled {
					continue
				}
				interval := time.Duration(aiCfg.PatrolIntervalMin) * time.Minute
				if interval < time.Minute {
					interval = 10 * time.Minute
				}
				if !lastPatrol.IsZero() && now.Sub(lastPatrol) < interval {
					continue
				}
				lastPatrol = now
				ps := srv.AIOps().RunPatrol(bgCtx, "ai_auto")
				if ps.Findings > 0 || ps.AutoExecuted > 0 {
					log.Printf("[ai-ops] patrol findings=%d auto_executed=%d pending=%d", ps.Findings, ps.AutoExecuted, ps.PendingCount)
				}
			}
		}
	}()

	httpServer := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           srv.Router(),
		ReadHeaderTimeout: 10 * time.Second,
	}

	go func() {
		log.Printf("[swiftbird-control-plane] listening on %s (env=%s db=%s state=%s)",
			cfg.HTTPAddr, cfg.AppEnv, cfg.DBDriver, stateStore.BackendName())
		if err := httpServer.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("listen: %v", err)
		}
	}()

	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	bgCancel()
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpServer.Shutdown(ctx)
}
