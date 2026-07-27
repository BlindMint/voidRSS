package main

import (
	"context"
	"errors"
	"flag"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"voidrss/internal/config"
	"voidrss/internal/feed"
	"voidrss/internal/server"
	"voidrss/internal/store"
)

var version = "dev"

func main() {
	if err := run(); err != nil {
		fmt.Fprintln(os.Stderr, "voidrss:", err)
		os.Exit(1)
	}
}

func run() error {
	command := "serve"
	if len(os.Args) > 1 {
		command = os.Args[1]
	}

	switch command {
	case "serve":
		return serve()
	case "doctor":
		return doctor()
	case "backup":
		return backup(os.Args[2:])
	case "healthcheck":
		return healthcheck()
	case "version", "--version", "-version":
		fmt.Println(version)
		return nil
	default:
		return fmt.Errorf("unknown command %q", command)
	}
}

func serve() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	logger := newLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	if err := os.MkdirAll(cfg.DataDir, 0o750); err != nil {
		return fmt.Errorf("create data directory: %w", err)
	}
	dbPath := filepath.Join(cfg.DataDir, "voidrss.db")
	repository, err := store.Open(dbPath)
	if err != nil {
		return err
	}
	defer repository.Close()

	ctx, cancel := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer cancel()

	fetcher := feed.NewFetcher(cfg, repository, logger)
	scheduler := feed.NewScheduler(cfg, repository, fetcher, logger)
	go scheduler.Run(ctx)

	handler := server.New(cfg, repository, fetcher, version, logger)
	httpServer := &http.Server{
		Addr:              cfg.ListenAddr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       30 * time.Second,
		WriteTimeout:      60 * time.Second,
		IdleTimeout:       90 * time.Second,
	}

	errs := make(chan error, 1)
	go func() {
		logger.Info("VoidRSS listening", "address", cfg.ListenAddr, "version", version)
		errs <- httpServer.ListenAndServe()
	}()

	select {
	case <-ctx.Done():
		shutdownCtx, shutdownCancel := context.WithTimeout(context.Background(), 15*time.Second)
		defer shutdownCancel()
		return httpServer.Shutdown(shutdownCtx)
	case err := <-errs:
		if errors.Is(err, http.ErrServerClosed) {
			return nil
		}
		return err
	}
}

func doctor() error {
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	repository, err := store.Open(filepath.Join(cfg.DataDir, "voidrss.db"))
	if err != nil {
		return err
	}
	defer repository.Close()
	report, err := repository.Doctor(context.Background())
	if err != nil {
		return err
	}
	fmt.Print(report)
	return nil
}

func backup(args []string) error {
	flags := flag.NewFlagSet("backup", flag.ContinueOnError)
	output := flags.String("output", "", "backup database path")
	if err := flags.Parse(args); err != nil {
		return err
	}
	cfg, err := config.Load()
	if err != nil {
		return err
	}
	if *output == "" {
		backupDir := filepath.Join(cfg.DataDir, "backups")
		if err := os.MkdirAll(backupDir, 0o750); err != nil {
			return err
		}
		*output = filepath.Join(backupDir, "voidrss-"+time.Now().Format("20060102-150405")+".db")
	}
	repository, err := store.Open(filepath.Join(cfg.DataDir, "voidrss.db"))
	if err != nil {
		return err
	}
	defer repository.Close()
	if err := repository.Backup(context.Background(), *output); err != nil {
		return err
	}
	fmt.Println(*output)
	return nil
}

func healthcheck() error {
	addr := os.Getenv("VOIDRSS_HEALTHCHECK_URL")
	if addr == "" {
		addr = "http://127.0.0.1:8080/healthz"
	}
	client := &http.Client{Timeout: 3 * time.Second}
	resp, err := client.Get(addr)
	if err != nil {
		return err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return fmt.Errorf("healthcheck returned %s", resp.Status)
	}
	return nil
}

func newLogger(level string) *slog.Logger {
	var slogLevel slog.Level
	switch level {
	case "debug":
		slogLevel = slog.LevelDebug
	case "warn":
		slogLevel = slog.LevelWarn
	case "error":
		slogLevel = slog.LevelError
	default:
		slogLevel = slog.LevelInfo
	}
	return slog.New(slog.NewJSONHandler(os.Stdout, &slog.HandlerOptions{Level: slogLevel}))
}
