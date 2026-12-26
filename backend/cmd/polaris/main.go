package main

import (
	"context"
	"errors"
	"fmt"
	"log/slog"
	"net/http"
	"net/url"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"golang.org/x/crypto/bcrypt"

	"github.com/Mr-losfer/polaris-geo/backend/internal/api"
	"github.com/Mr-losfer/polaris-geo/backend/internal/config"
	"github.com/Mr-losfer/polaris-geo/backend/internal/store"
	"github.com/Mr-losfer/polaris-geo/backend/internal/submitter"
	"github.com/Mr-losfer/polaris-geo/backend/internal/updater"
)

// Build-time variables injected via -ldflags "-X main.version=...".
var (
	version   = "dev"
	commit    = ""
	buildTime = ""
)

func main() {
	args := os.Args[1:]
	// Tolerate `docker run <image> polaris version`: strip a redundant binary name.
	if len(args) > 0 && (args[0] == "polaris" || args[0] == "/app/polaris") {
		args = args[1:]
	}
	if len(args) > 0 {
		switch args[0] {
		case "self-update":
			// Handle the Docker update helper before any store/HTTP initialization.
			os.Exit(updater.RunHelperCommand(args[1:], version))
		case "version", "-version", "--version":
			cfg := config.Load(version, commit, buildTime)
			fmt.Printf("Polaris GEO %s\n", cfg.Version)
			if cfg.Commit != "" {
				fmt.Printf("commit: %s\n", cfg.Commit)
			}
			if cfg.BuildTime != "" {
				fmt.Printf("build_time: %s\n", cfg.BuildTime)
			}
			return
		case "server":
			// fall through to runServer
		default:
			fmt.Fprintf(os.Stderr, "未知子命令: %s\n用法: polaris [server|version|self-update helper ...]\n", args[0])
			os.Exit(2)
		}
	}
	if err := runServer(); err != nil {
		fmt.Fprintln(os.Stderr, "启动失败: "+err.Error())
		os.Exit(1)
	}
}

func runServer() error {
	cfg := config.Load(version, commit, buildTime)
	logger := newLogger(cfg.LogLevel)
	slog.SetDefault(logger)

	startTime := time.Now()
	st, err := store.Open(cfg.DBPath)
	if err != nil {
		return err
	}
	defer st.Close()

	secret, err := st.EnsureSecret(cfg.Secret)
	if err != nil {
		return fmt.Errorf("初始化密钥失败: %w", err)
	}
	cfg.Secret = secret
	if err := st.EnsureDefaults(config.DefaultSettings(cfg.GithubRepo)); err != nil {
		return fmt.Errorf("初始化默认设置失败: %w", err)
	}
	if err := upgradeLegacyMaxTokens(st); err != nil {
		logger.Warn("升级 ai.max_tokens 默认值失败", "error", err)
	}
	if _, err := config.EnsureIndexNowKey(st); err != nil {
		return fmt.Errorf("初始化 IndexNow key 失败: %w", err)
	}
	if err := bootstrapAdmin(cfg, st, logger); err != nil {
		return err
	}

	ctx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()

	apiSrv := api.New(api.Deps{
		Store:     st,
		Cfg:       cfg,
		Version:   cfg.Version,
		Commit:    cfg.Commit,
		BuildTime: cfg.BuildTime,
		StartTime: startTime,
		Logger:    logger,
		BaseCtx:   ctx,
	})

	httpServer := &http.Server{
		Addr:              cfg.Addr,
		Handler:           apiSrv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
	}

	go cleanupVisitsLoop(ctx, st, logger)
	go scheduledSubmitLoop(ctx, st, logger)

	errCh := make(chan error, 1)
	go func() {
		if err := httpServer.ListenAndServe(); err != nil && !errors.Is(err, http.ErrServerClosed) {
			errCh <- err
		}
	}()

	mode := updater.New(st, cfg.Version).DetectMode()
	logger.Info("Polaris GEO server started",
		"version", cfg.Version,
		"addr", cfg.Addr,
		"db_path", cfg.DBPath,
		"mode", mode,
		"log_level", cfg.LogLevel,
	)

	select {
	case <-ctx.Done():
		logger.Info("shutdown signal received")
	case err := <-errCh:
		logger.Error("http server error", "error", err.Error())
		shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		_ = httpServer.Shutdown(shutdownCtx)
		cancel()
		return err
	}

	shutdownCtx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()
	if err := httpServer.Shutdown(shutdownCtx); err != nil {
		logger.Warn("http server shutdown error", "error", err.Error())
	}
	logger.Info("Polaris GEO server stopped")
	return nil
}

func bootstrapAdmin(cfg config.Config, st *store.Store, logger *slog.Logger) error {
	if cfg.AdminUser == "" {
		return nil
	}
	count, err := st.CountUsers()
	if err != nil {
		return fmt.Errorf("检查用户失败: %w", err)
	}
	if count > 0 {
		return nil
	}
	if cfg.AdminPassword == "" {
		logger.Warn("POLARIS_ADMIN_USER set but POLARIS_ADMIN_PASSWORD is empty; skipping admin creation")
		return nil
	}
	hash, err := bcrypt.GenerateFromPassword([]byte(cfg.AdminPassword), bcrypt.DefaultCost)
	if err != nil {
		return fmt.Errorf("加密管理员密码失败: %w", err)
	}
	if _, err := st.CreateUser(cfg.AdminUser, string(hash), "admin"); err != nil {
		if errors.Is(err, store.ErrConflict) {
			return nil
		}
		return fmt.Errorf("创建管理员失败: %w", err)
	}
	logger.Info("admin user created from environment", "username", cfg.AdminUser)
	return nil
}

// cleanupVisitsLoop deletes visits older than 400 days once at startup and then daily.
func cleanupVisitsLoop(ctx context.Context, st *store.Store, logger *slog.Logger) {
	run := func() {
		cutoff := time.Now().AddDate(0, 0, -400).Unix()
		n, err := st.DeleteVisitsBefore(cutoff)
		if err != nil {
			if !strings.Contains(err.Error(), "closed") {
				logger.Warn("cleanup old visits failed", "error", err.Error())
			}
			return
		}
		if n > 0 {
			logger.Info("cleaned up old visits", "deleted", n)
		}
	}
	run()
	ticker := time.NewTicker(24 * time.Hour)
	defer ticker.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

// scheduledSubmitLoop 每 6 小时（可由 POLARIS_SUBMIT_INTERVAL 覆盖）扫描已发布文章补提交。
// 去重逻辑由 submitter.Runner 负责，ctx 取消时优雅退出。
func scheduledSubmitLoop(ctx context.Context, st *store.Store, logger *slog.Logger) {
	interval := 6 * time.Hour
	if raw := strings.TrimSpace(os.Getenv("POLARIS_SUBMIT_INTERVAL")); raw != "" {
		if d, err := time.ParseDuration(raw); err == nil && d >= time.Minute {
			interval = d
		} else {
			logger.Warn("POLARIS_SUBMIT_INTERVAL 无效，已回退为 6h", "raw", raw)
		}
	}
	ticker := time.NewTicker(interval)
	defer ticker.Stop()
	runner := &submitter.Runner{Store: st, Logger: logger}

	run := func() {
		if ctx.Err() != nil || !st.BoolSetting(submitter.KeyScheduledRetry, true) {
			return
		}
		site := strings.TrimRight(strings.TrimSpace(st.StringSetting("site.url", "")), "/")
		u, err := url.Parse(site)
		if err != nil || (u.Scheme != "http" && u.Scheme != "https") || strings.TrimSpace(u.Hostname()) == "" {
			return
		}
		engines := submitter.ActiveSubmitEngines(st)
		if len(engines) == 0 {
			return
		}
		arts, err := st.AllPublishedArticles()
		if err != nil {
			logger.Warn("scheduled submission load articles failed", "error", err.Error())
			return
		}
		if len(arts) == 0 {
			return
		}
		targets := make([]submitter.Target, 0, len(arts))
		for i := range arts {
			targets = append(targets, submitter.Target{
				URL:       site + "/blog/" + url.PathEscape(arts[i].Slug),
				ArticleID: arts[i].ID,
				UpdatedAt: arts[i].UpdatedAt,
			})
		}
		stats := runner.Run(ctx, submitter.RunOptions{
			Engines: engines, Targets: targets, Mode: "scheduled",
		})
		logger.Info("scheduled submission completed",
			"engines", len(engines), "targets", len(targets),
			"success", stats.Success, "failed", stats.Failed, "skipped", stats.Skipped)
	}
	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			run()
		}
	}
}

// upgradeLegacyMaxTokens raises the old 4096 default once for databases created
// before reasoning-model support, without overriding custom values on later runs.
func upgradeLegacyMaxTokens(st *store.Store) error {
	const marker = "migration.max_tokens_16384"
	if st.StringSetting(marker, "") == "1" {
		return nil
	}
	if st.StringSetting("ai.max_tokens", "16384") == "4096" {
		if err := st.SetSetting("ai.max_tokens", "16384"); err != nil {
			return err
		}
	}
	return st.SetSetting(marker, "1")
}
