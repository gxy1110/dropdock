package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata"

	"dropdock/server/internal/api"
	"dropdock/server/internal/auth"
	"dropdock/server/internal/config"
	"dropdock/server/internal/fsops"
	"dropdock/server/internal/links"
	"dropdock/server/internal/storage"
	"dropdock/server/internal/upload"
)

func main() {
	configPath := flag.String("config", "", "path to DropDock config.yaml")
	showVersion := flag.Bool("version", false, "print DropDock version and exit")
	flag.Parse()

	if *showVersion {
		fmt.Printf("DropDock Server v%s\n", api.Version)
		return
	}

	cfg, err := config.Load(*configPath)
	if err != nil {
		log.Fatalf("load config failed: %v", err)
	}

	db, err := storage.Open(cfg.DataDir)
	if err != nil {
		log.Fatalf("open database failed: %v", err)
	}
	defer db.Close()

	if err := db.EnsureDefaults(cfg.ServerName); err != nil {
		log.Fatalf("init defaults failed: %v", err)
	}
	if cfg.SessionTTLHours > 0 || cfg.InvalidateOnRestart != nil {
		_, _ = db.UpdateRuntimeSettings(func(st *storage.RuntimeSettings) {
			if cfg.SessionTTLHours > 0 {
				st.SessionTTLHours = cfg.SessionTTLHours
			}
			if cfg.InvalidateOnRestart != nil {
				st.InvalidateOnRestart = *cfg.InvalidateOnRestart
			}
		})
	}

	authSvc, generatedPW, err := auth.NewService(
		db,
		cfg.JWTSecret,
		cfg.AdminPassword,
		cfg.TrustedProxies,
		cfg.RateLimitPerMin,
	)
	if err != nil {
		log.Fatalf("init auth service failed: %v", err)
	}
	if generatedPW != "" {
		log.Println("============================================================")
		log.Printf("  FIRST BOOT INITIAL ADMIN PASSWORD: %s", generatedPW)
		log.Println("  Please log in and change it in Settings -> Security.")
		log.Println("============================================================")
	}

	trashSvc := fsops.NewTrashService(cfg, db)
	uploadMgr := upload.NewManager(cfg, db)
	linkSvc := links.NewService(cfg, db)

	apiServer := api.NewServer(cfg, db, authSvc, trashSvc, uploadMgr, linkSvc)

	httpServer := &http.Server{
		Addr:              cfg.Listen,
		Handler:           apiServer.Handler(),
		ReadHeaderTimeout: 30 * time.Second,
		IdleTimeout:       120 * time.Second,
		// No tight WriteTimeout / ReadTimeout because single file downloads,
		// streaming ZIPs, and slow WAN chunk uploads may span long transfers.
	}

	// Background cleanup worker for expired .part upload sessions and .trash entries.
	stopCleaner := make(chan struct{})
	go func() {
		runCleanup := func() {
			if n, err := uploadMgr.CleanExpired(); err == nil && n > 0 {
				log.Printf("cleanup: removed %d expired upload sessions", n)
			}
			if n, err := trashSvc.CleanExpired(); err == nil && n > 0 {
				log.Printf("cleanup: purged %d expired trash items", n)
			}
			if n, err := linkSvc.PruneMissingTargets(); err == nil && n > 0 {
				log.Printf("cleanup: pruned %d orphaned links", n)
			}
		}
		runCleanup()
		ticker := time.NewTicker(15 * time.Minute)
		defer ticker.Stop()
		for {
			select {
			case <-ticker.C:
				runCleanup()
			case <-stopCleaner:
				return
			}
		}
	}()

	settings, _ := db.GetRuntimeSettings()
	log.Printf("DropDock v%s starting on %s (server_id=%s, roots=%d)", api.Version, cfg.Listen, settings.ServerID, len(cfg.Roots))
	for _, r := range cfg.Roots {
		log.Printf("  mounted root [%s] %s -> %s", r.ID, r.Name, r.Path)
	}

	errCh := make(chan error, 1)
	go func() {
		var serveErr error
		if cfg.TLS.CertFile != "" && cfg.TLS.KeyFile != "" {
			log.Printf("TLS enabled with cert=%s", cfg.TLS.CertFile)
			serveErr = httpServer.ListenAndServeTLS(cfg.TLS.CertFile, cfg.TLS.KeyFile)
		} else {
			serveErr = httpServer.ListenAndServe()
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) {
			errCh <- serveErr
		}
		close(errCh)
	}()

	sigCh := make(chan os.Signal, 1)
	signal.Notify(sigCh, syscall.SIGINT, syscall.SIGTERM)

	select {
	case sig := <-sigCh:
		log.Printf("received signal %s, shutting down gracefully (up to 15s for active chunks)...", sig)
	case serveErr := <-errCh:
		if serveErr != nil {
			log.Fatalf("server failed: %v", serveErr)
		}
	}

	close(stopCleaner)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		log.Printf("graceful shutdown error: %v", err)
	}
	log.Println("DropDock stopped cleanly.")
}
