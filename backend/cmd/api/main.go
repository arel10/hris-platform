package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"hris/internal/buildinfo"
	"hris/internal/config"
	"hris/internal/rbac"
	"hris/internal/server"
	"hris/internal/store"
	"hris/migrations"
)

func main() {
	healthcheck := flag.Bool("healthcheck", false, "cek kesiapan API lokal (/api/v1/readyz) lalu keluar")
	flag.Parse()
	if *healthcheck {
		if err := runHealthcheck(); err != nil {
			fmt.Fprintln(os.Stderr, err)
			os.Exit(1)
		}
		return
	}
	slog.SetDefault(slog.New(slog.NewJSONHandler(os.Stdout, nil)))
	if err := run(); err != nil {
		slog.Error("fatal", "err", err)
		os.Exit(1)
	}
}

func runHealthcheck() error {
	addr := strings.TrimSpace(os.Getenv("HTTP_ADDR"))
	if addr == "" {
		if port := strings.TrimSpace(os.Getenv("PORT")); port != "" {
			addr = ":" + strings.TrimPrefix(port, ":")
		} else {
			addr = ":8080"
		}
	}
	host, port, err := net.SplitHostPort(addr)
	if err != nil {
		return fmt.Errorf("HTTP_ADDR tidak valid: %w", err)
	}
	if host == "" || host == "0.0.0.0" || host == "::" {
		host = "127.0.0.1"
	}
	target := "http://" + net.JoinHostPort(host, port) + "/api/v1/readyz"
	cli := &http.Client{Timeout: 3 * time.Second}
	resp, err := cli.Get(target)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("readyz mengembalikan status %d", resp.StatusCode)
	}
	return nil
}

func run() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	pool, err := store.ConnectWithPool(ctx, cfg.DatabaseURL, cfg.DBMinConns, cfg.DBMaxConns)
	if err != nil {
		return err
	}
	defer pool.Close()

	var app *server.App
	skipMigrate := strings.EqualFold(strings.TrimSpace(os.Getenv("SKIP_STARTUP_MIGRATE")), "true")
	if err := store.WithStartupLock(ctx, pool, func() error {
		if !skipMigrate {
			if err := store.Migrate(ctx, pool, migrations.FS); err != nil {
				return err
			}
			if err := rbac.Seed(ctx, pool); err != nil {
				return err
			}
		}
		var err error
		app, err = server.New(cfg, pool)
		if err != nil {
			return err
		}
		if skipMigrate {
			return nil
		}
		return app.Auth.BootstrapSuperAdmin(ctx)
	}); err != nil {
		if app != nil {
			app.Close()
		}
		return err
	}
	defer app.Close()

	srv := &http.Server{
		Addr:              cfg.HTTPAddr,
		Handler:           app.Handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       120 * time.Second,
	}
	errCh := make(chan error, 1)
	go func() {
		bi := buildinfo.Get()
		slog.Info("API berjalan", "addr", cfg.HTTPAddr, "env", cfg.Env, "version", bi.Version, "commit", bi.Commit)
		errCh <- srv.ListenAndServe()
	}()
	select {
	case <-ctx.Done():
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer cancel()
		return srv.Shutdown(shutdownCtx)
	case err := <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}
