package main

import (
	"context"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	"github.com/ibs-next/backend/internal/api"
	"github.com/ibs-next/backend/internal/billing"
	"github.com/ibs-next/backend/internal/config"
	"github.com/ibs-next/backend/internal/radius"
	"github.com/ibs-next/backend/internal/radius/dict"
	"github.com/ibs-next/backend/internal/ras"
	"github.com/ibs-next/backend/internal/store"
	"github.com/ibs-next/backend/internal/tgbot"
	"github.com/ibs-next/backend/internal/xui"
)

func main() {
	cfg := config.Load()
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	// 1. Initialize Storage (PostgreSQL + Redis OR MemoryStore for instant local dev)
	var repo store.Repository
	if cfg.StorageMode == "postgres" {
		ps, err := store.NewPostgresStore(ctx, cfg.DatabaseURL, cfg.RedisAddr, cfg.RedisPassword, cfg.DefaultAdminUser, cfg.DefaultAdminPass)
		if err != nil {
			log.Fatalf("[FATAL] postgres init failed: %v", err)
		}
		repo = ps
		log.Printf("[STORE] Connected to PostgreSQL (Redis=%q)", cfg.RedisAddr)
	} else {
		repo = store.NewMemoryStore(cfg.DefaultAdminUser, cfg.DefaultAdminPass)
		log.Printf("[STORE] Running in MEMORY mode (demo admin: %s / %s, demo RAS: 127.0.0.1 secret=testing123, demo user: demo_vpn / demo1234)",
			cfg.DefaultAdminUser, cfg.DefaultAdminPass)
	}
	defer repo.Close()

	// 2. Initialize Universal VSA Dictionary & load custom DB VSAs
	dictReg := dict.NewRegistry()
	if customVSAs, err := repo.ListVSAs(ctx); err == nil {
		for _, v := range customVSAs {
			dictReg.RegisterVSA(dict.VSADef{
				VendorName:  v.VendorName,
				VendorID:    v.VendorID,
				AttrName:    v.AttrName,
				AttrID:      v.AttrID,
				DataType:    v.DataType,
				Description: v.Description,
			})
		}
	}

	// 3. Initialize CoA/PoD Client & Universal RAS Driver Manager
	coaClient := radius.NewCoAClient(4 * time.Second)
	rasMgr := ras.NewManager(coaClient, dictReg)
	log.Printf("[RAS] Loaded universal RAS drivers: %v", rasMgr.SupportedVendors())

	// 4. Initialize IBSng Billing/AAA Engine & Session Watcher
	engine := billing.NewEngine(repo, rasMgr, dictReg)
	watcher := &billing.Watcher{
		Engine:       engine,
		Interval:     cfg.SessionWatcherInterval,
		StaleTimeout: cfg.StaleSessionTimeout,
	}
	watcher.Start(ctx)

	// 5. Start RADIUS UDP Server (Auth :1812 + Acct :1813)
	radServer := &radius.Server{
		AuthAddr: cfg.RadiusAuthAddr,
		AcctAddr: cfg.RadiusAcctAddr,
		Resolver: engine,
		Handler:  engine,
	}
	if err := radServer.Start(ctx); err != nil {
		log.Fatalf("[FATAL] RADIUS server start failed: %v", err)
	}

	// 5.5 Initialize Sanaei 3X-UI Manager & background traffic syncer
	xuiMgr := xui.NewManager(repo)
	xuiMgr.StartSyncLoop(ctx, 60*time.Second)

	// 5.6 Initialize Native Telegram Bot Manager (auto-starts if enabled in PostgreSQL)
	botMgr := tgbot.NewManager(repo, engine, xuiMgr)
	botMgr.Start(ctx)

	// 6. Start REST API + SSE Server
	apiServer := api.NewServer(repo, engine, rasMgr, dictReg, xuiMgr, botMgr, cfg.JWTSecret, cfg.CORSOrigins)
	apiServer.SibVPN = cfg.SibVPN
	if cfg.SibVPN.Enabled {
		log.Printf("[SIBVPN] Optional SibVPN Client App API is ENABLED (/api/v1/sibvpn/*)")
	} else {
		log.Printf("[SIBVPN] Optional SibVPN Client App API is disabled (set ENABLE_SIBVPN_API=true to enable)")
	}
	httpSrv := &http.Server{
		Addr:              cfg.APIListenAddr,
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
	}
	go func() {
		log.Printf("[API] HTTP server listening on %s", cfg.APIListenAddr)
		if err := httpSrv.ListenAndServe(); err != nil && err != http.ErrServerClosed {
			log.Fatalf("[FATAL] HTTP server failed: %v", err)
		}
	}()

	<-ctx.Done()
	log.Println("[SERVER] Shutting down gracefully...")
	shutCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = httpSrv.Shutdown(shutCtx)
	radServer.Wait()
	log.Println("[SERVER] Stopped cleanly.")
}
