package main

import (
	"context"
	"database/sql"
	"errors"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"syscall"
	"time"

	_ "github.com/go-sql-driver/mysql"
	"scrumboard/internal/kanban"
	"scrumboard/internal/mysqlconfig"
)

func env(key, fallback string) string {
	if v := os.Getenv(key); v != "" {
		return v
	}
	return fallback
}
func main() {
	if err := run(); err != nil {
		slog.Error("server stopped", "error", err)
		os.Exit(1)
	}
}
func run() error {
	if err := checkSchedulerJobToken(os.Getenv); err != nil {
		return err
	}
	if err := checkChatSecrets(os.Getenv); err != nil {
		return err
	}
	cfg := mysqlconfig.ForServer(func(k string) string { return os.Getenv(k) })
	db, err := sql.Open("mysql", cfg.FormatDSN())
	if err != nil {
		return err
	}
	defer db.Close()
	db.SetMaxOpenConns(10)
	db.SetMaxIdleConns(5)
	db.SetConnMaxLifetime(3 * time.Minute)
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = db.PingContext(ctx)
	cancel()
	if err != nil {
		return err
	}
	repo := kanban.MySQLRepository{DB: db}
	migrationCtx, migrationCancel := context.WithTimeout(context.Background(), 2*time.Minute)
	err = runMigrations(migrationCtx, migrationSteps(repo, os.Getenv))
	if err == nil {
		// After the migrations it reads through, before the revision that makes its moves visible.
		kanban.ArchiveDoneOverflowBestEffort(migrationCtx, repo)
		// Writes made while an older revision of the service (no counter) was still serving, or by
		// hand, are invisible to the revision. Moving it once at startup, after the last startup write, drops every memo entry
		// that could predate them.
		kanban.BumpBoardRevisionBestEffort(migrationCtx, repo)
	}
	migrationCancel()
	if err != nil {
		return err
	}
	handler := buildHandler(repo, os.Getenv)
	// Read/Write timeouts allow multipart attachment uploads of up to 25 MiB (see ATTACHMENT_GCS_BUCKET); the upload routes extend them to 150s (withRouteTimeouts).
	server := &http.Server{Addr: env("LISTEN_ADDRESS", "127.0.0.1:8080"), Handler: handler, ReadHeaderTimeout: 5 * time.Second, ReadTimeout: serverReadTimeout, WriteTimeout: serverWriteTimeout, IdleTimeout: 60 * time.Second}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()
	errCh := make(chan error, 1)
	go func() { slog.Info("API listening", "address", server.Addr); errCh <- server.ListenAndServe() }()
	select {
	case err = <-errCh:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	case <-ctx.Done():
		shutdown, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		return server.Shutdown(shutdown)
	}
}
