package main

import (
	"context"
	"errors"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"syscall"
	"time"

	"github.com/jsxcultivator/ferry/internal/access"
	"github.com/jsxcultivator/ferry/internal/auth"
	"github.com/jsxcultivator/ferry/internal/config"
	"github.com/jsxcultivator/ferry/internal/httpapi"
	"github.com/jsxcultivator/ferry/internal/logx"
	"github.com/jsxcultivator/ferry/internal/store"
	"github.com/jsxcultivator/ferry/internal/terminal"
	"github.com/jsxcultivator/ferry/internal/upload"
)

func parseFlagConfig(args []string) (configFile string, rest []string) {
	for i := 0; i < len(args); i++ {
		if args[i] == "--config" && i+1 < len(args) {
			return args[i+1], append(append([]string{}, args[:i]...), args[i+2:]...)
		}
	}
	return "", args
}

func cmdServe(args []string) error {
	configFile, _ := parseFlagConfig(args)
	cfg, err := config.Load(configFile)
	if err != nil {
		return fmt.Errorf("loading config: %w", err)
	}
	logx.Setup(cfg.LogLevel, cfg.LogFormat)

	if os.Geteuid() == 0 && !cfg.AllowRoot {
		return fmt.Errorf("refusing to start as root; set FERRY_ALLOW_ROOT=true if this is intentional (not recommended)")
	}
	if os.Geteuid() == 0 && cfg.AllowRoot {
		fmt.Fprintln(os.Stderr, "WARNING: ferry is running as root (FERRY_ALLOW_ROOT=true). This is not recommended.")
	}

	if err := dropAmbientCaps(); err != nil {
		return fmt.Errorf("clearing inherited capabilities: %w", err)
	}

	if err := os.MkdirAll(cfg.DataDir, 0700); err != nil {
		return fmt.Errorf("creating data dir %s: %w", cfg.DataDir, err)
	}
	if fi, err := os.Stat(cfg.Root); err != nil || !fi.IsDir() {
		return fmt.Errorf("FERRY_ROOT %s must exist and be a directory", cfg.Root)
	}

	db, err := store.Open(filepath.Join(cfg.DataDir, "ferry.db"))
	if err != nil {
		return fmt.Errorf("opening database: %w", err)
	}
	defer db.Close()

	n, err := db.CountUsers()
	if err != nil {
		return fmt.Errorf("counting users: %w", err)
	}
	if n == 0 {
		fmt.Fprintln(os.Stderr, "No users exist yet. Create one with: ferry user add <name> --admin")
	}

	uploadMgr, err := upload.NewManager(cfg.DataDir, cfg.UploadChunkBytes, cfg.UploadMaxBytes, cfg.UploadTTL)
	if err != nil {
		return fmt.Errorf("initializing upload manager: %w", err)
	}
	uploadMgr.Janitor()

	acc, err := access.New(access.Options{
		DataDir: cfg.DataDir, Addr: cfg.Addr, TLS: cfg.TLS,
		CertFile: cfg.TLSCert, KeyFile: cfg.TLSKey,
		ACMEDirectory: cfg.ACMEDirectory, ACMEEmail: cfg.ACMEEmail,
		HTTPSPort: cfg.DomainHTTPS, HTTPPort: cfg.DomainHTTP,
		Settings: db,
	})
	if err != nil {
		return err
	}

	app := &httpapi.App{
		Cfg:        cfg,
		DB:         db,
		Sessions:   auth.NewSessionManager(db, cfg.SessionTTL, cfg.SessionIdle),
		Limiter:    auth.NewLoginLimiter(cfg.LoginMaxFails, cfg.LoginWindow),
		Challenges: auth.NewChallengeStore(),
		Terminals: terminal.NewManager(terminal.Config{
			DefaultShell: cfg.TerminalShell, MaxPerUser: cfg.TerminalMaxPerUser,
			MaxTotal: cfg.TerminalMaxTotal, IdleTimeout: cfg.TerminalIdleTimeout,
		}),
		Uploads: uploadMgr,
		Access:  acc,
		Started: time.Now().UTC(),
	}

	stopJanitor := make(chan struct{})
	go func() {
		t := time.NewTicker(1 * time.Hour)
		defer t.Stop()
		for {
			select {
			case <-stopJanitor:
				return
			case <-t.C:
				uploadMgr.Janitor()
				app.Sessions.SweepExpired()
				app.Challenges.Sweep()
			}
		}
	}()

	handler := httpapi.NewRouter(app)
	srv := &http.Server{
		Addr:              cfg.Addr,
		Handler:           handler,
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		TLSConfig:         acc.MainTLSConfig(),
	}

	// Bind before announcing, so "listening" is only printed once the port
	// is really ours and a port clash fails fast with a clear message.
	ln, err := net.Listen("tcp", cfg.Addr)
	if err != nil {
		if errors.Is(err, syscall.EADDRINUSE) {
			return fmt.Errorf("cannot listen on %s: the port is already in use by another program. Set FERRY_ADDR to a free port (for example 127.0.0.1:8090) and restart", cfg.Addr)
		}
		return fmt.Errorf("cannot listen on %s: %w", cfg.Addr, err)
	}
	errCh := make(chan error, 2)
	var redirect *http.Server
	go func() {
		var serveErr error
		if srv.TLSConfig != nil {
			// One port, both schemes: TLS is served, plain http:// gets
			// redirected to https:// instead of an error page.
			split := access.NewSplitListener(ln)
			redirect = &http.Server{Handler: access.RedirectToHTTPS(), ReadHeaderTimeout: 10 * time.Second}
			go func() {
				if err := redirect.Serve(split.Plain()); err != nil && !errors.Is(err, http.ErrServerClosed) && !errors.Is(err, net.ErrClosed) {
					errCh <- err
				}
			}()
			serveErr = srv.ServeTLS(split.TLS(), "", "")
		} else {
			serveErr = srv.Serve(ln)
		}
		if serveErr != nil && !errors.Is(serveErr, http.ErrServerClosed) && !errors.Is(serveErr, net.ErrClosed) {
			errCh <- serveErr
		}
	}()
	acc.Start(handler)
	fmt.Fprintf(os.Stderr, "ferry listening on %s (%s)\n", ln.Addr(), describeMode(acc))
	for _, u := range access.MainURLs(cfg.Addr, acc.Mode()) {
		fmt.Fprintf(os.Stderr, "  open %s\n", u)
	}
	if fp := acc.Fingerprint(); fp != "" {
		fmt.Fprintf(os.Stderr, "  self-signed certificate SHA-256 %s\n", fp)
	}

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	select {
	case err := <-errCh:
		return fmt.Errorf("server error: %w", err)
	case <-ctx.Done():
	}

	fmt.Fprintln(os.Stderr, "shutting down...")
	close(stopJanitor)
	shutdownCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()
	app.Terminals.Shutdown()
	acc.Shutdown(shutdownCtx)
	if redirect != nil {
		_ = redirect.Shutdown(shutdownCtx)
	}
	if err := srv.Shutdown(shutdownCtx); err != nil {
		return fmt.Errorf("graceful shutdown: %w", err)
	}
	return nil
}

func describeMode(acc *access.Manager) string {
	switch acc.Mode() {
	case access.ModeSelfSigned:
		return "https, self-signed certificate"
	case access.ModeFiles:
		return "https, certificate from FERRY_TLS_CERT"
	}
	return "plain http"
}
