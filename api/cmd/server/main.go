// Command server runs the KAKILIMA API.
package main

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"
	_ "time/tzdata" // Asia/Jakarta must work in minimal containers

	"kakilima/api/internal/cleanup"
	"kakilima/api/internal/config"
	"kakilima/api/internal/db"
	"kakilima/api/internal/httpapi"
	"kakilima/api/internal/logging"
	"kakilima/api/internal/notify"
	"kakilima/api/internal/store"
	"kakilima/api/migrations"
)

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "kakilima server:", err)
		os.Exit(1)
	}
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	log := logging.New(os.Stdout)
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := db.Connect(ctx, cfg.DatabaseURL, 60*time.Second, log)
	if err != nil {
		return err
	}
	defer pool.Close()
	applied, err := db.Migrate(ctx, pool, migrations.FS)
	if err != nil {
		return fmt.Errorf("migrate: %w", err)
	}
	if len(applied) > 0 {
		log.Info("migrations applied", "versions", applied)
	}

	st := store.New(pool)
	now := time.Now
	sender := &notify.WebPushSender{PublicKey: cfg.VAPIDPublicKey, PrivateKey: cfg.VAPIDPrivateKey, Subject: cfg.VAPIDSubject,
		Client: &http.Client{Timeout: 15 * time.Second}}
	dispatcher := notify.NewDispatcher(st, sender, httpapi.NotifySettings(cfg), log, now)
	dispatcher.Start()

	cleaner := &cleanup.Cleaner{Store: st, Limits: httpapi.SessionLimits(cfg), Log: log, Now: now}
	cleanCtx, cancelClean := context.WithCancel(context.Background())
	defer cancelClean()
	cleanDone := make(chan struct{})
	go func() { cleaner.Run(cleanCtx, cfg.CleanupInterval); close(cleanDone) }()

	if cfg.EnableTestEndpoints {
		log.Warn("test endpoints are enabled; disable them after device testing")
	}

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           httpapi.New(cfg, st, log, now, dispatcher).Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       15 * time.Second,
		WriteTimeout:      30 * time.Second,
		IdleTimeout:       60 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		log.Info("listening", "addr", cfg.HTTPAddr, "env", cfg.Env)
		errCh <- srv.ListenAndServe()
	}()

	select {
	case err := <-errCh:
		if !errors.Is(err, http.ErrServerClosed) {
			return err
		}
	case <-ctx.Done():
	}

	log.Info("shutting down")
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := srv.Shutdown(shutdownCtx); err != nil {
		log.Error("http shutdown", "err", err)
	}
	cancelClean()
	<-cleanDone
	if err := dispatcher.Stop(shutdownCtx); err != nil {
		log.Error("notifier shutdown", "err", err)
	}
	log.Info("stopped")
	return nil
}
