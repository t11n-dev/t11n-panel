// Command t11n is the single binary of the panel.
//
//	t11n panel   [-config path]           web panel (unprivileged user)
//	t11n agent   [-config path]           privileged agent (root)
//	t11n passwd  [-config path] <user>    set a password (read from stdin)
//	t11n version
package main

import (
	"bufio"
	"context"
	"crypto/rand"
	"errors"
	"flag"
	"fmt"
	"io/fs"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"t11n/panel/internal/agent"
	"t11n/panel/internal/api"
	"t11n/panel/internal/auth"
	"t11n/panel/internal/config"
	"t11n/panel/internal/db"
	"t11n/panel/internal/runtime"
)

var version = "dev" // set with -ldflags "-X main.version=..."

const defaultConfig = "/etc/t11n/config.json"

func main() {
	slog.SetDefault(slog.New(slog.NewTextHandler(os.Stderr, nil)))
	if len(os.Args) < 2 {
		usage()
	}
	cmd, args := os.Args[1], os.Args[2:]
	fl := flag.NewFlagSet(cmd, flag.ExitOnError)
	cfgPath := fl.String("config", defaultConfig, "config file")
	fl.Parse(args)

	if cmd == "version" {
		fmt.Println(version)
		return
	}
	cfg, err := config.Load(*cfgPath)
	if err != nil {
		fatal(err)
	}
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	switch cmd {
	case "panel":
		err = runPanel(ctx, cfg)
	case "agent":
		err = runAgent(ctx, cfg)
	case "passwd":
		if fl.NArg() != 1 {
			usage()
		}
		err = runPasswd(ctx, cfg, fl.Arg(0))
	default:
		usage()
	}
	if err != nil {
		fatal(err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: t11n panel|agent|passwd <user>|version [-config path]")
	os.Exit(2)
}

func fatal(err error) {
	slog.Error("fatal", "err", err)
	os.Exit(1)
}

func runAgent(ctx context.Context, cfg config.Config) error {
	reg := runtime.NewRegistry(runtime.Paths{ToolsDir: cfg.ToolsDir, RuntimesDir: cfg.RuntimesDir})
	srv := agent.NewServer(cfg.AgentSocket, cfg.PanelUID, cfg.PanelGID)
	agent.RegisterOps(srv, reg)
	return srv.Serve(ctx)
}

// loadSecret reads (or creates) the 32-byte key that signs the entrance cookie.
func loadSecret(dataDir string) ([]byte, error) {
	p := filepath.Join(dataDir, "secret.key")
	b, err := os.ReadFile(p)
	if err == nil && len(b) == 32 {
		return b, nil
	}
	if err != nil && !errors.Is(err, fs.ErrNotExist) {
		return nil, err
	}
	b = make([]byte, 32)
	if _, err := rand.Read(b); err != nil {
		return nil, err
	}
	return b, os.WriteFile(p, b, 0o600)
}

func openStore(ctx context.Context, cfg config.Config) (*auth.Store, func(), error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return nil, nil, err
	}
	d, err := db.Open(ctx, cfg.DataDir)
	if err != nil {
		return nil, nil, err
	}
	return &auth.Store{DB: d}, func() { d.Close() }, nil
}

func runPanel(ctx context.Context, cfg config.Config) error {
	store, closeDB, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer closeDB()
	secret, err := loadSecret(cfg.DataDir)
	if err != nil {
		return err
	}
	if err := ensureAdmin(ctx, cfg, store); err != nil {
		return err
	}

	srv := api.New(ctx, cfg, secret, store, &agent.Client{Socket: cfg.AgentSocket})
	hs := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		ReadTimeout:       60 * time.Second,
		IdleTimeout:       120 * time.Second,
		// No WriteTimeout: task logs are streamed over SSE.
	}

	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				store.PurgeExpired(ctx)
			}
		}
	}()
	go func() {
		<-ctx.Done()
		sctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		hs.Shutdown(sctx)
	}()

	slog.Info("panel listening", "addr", cfg.Listen, "tls", cfg.TLSCert != "", "version", version)
	if cfg.TLSCert != "" {
		err = hs.ListenAndServeTLS(cfg.TLSCert, cfg.TLSKey)
	} else {
		err = hs.ListenAndServe()
	}
	if errors.Is(err, http.ErrServerClosed) {
		return nil
	}
	return err
}

// ensureAdmin creates "admin" with a random password on first start and
// writes it to a root/panel-only file (never to the log).
func ensureAdmin(ctx context.Context, cfg config.Config, store *auth.Store) error {
	n, err := store.UserCount(ctx)
	if err != nil || n > 0 {
		return err
	}
	pw := auth.RandomToken(15)
	if err := store.SetPassword(ctx, "admin", pw); err != nil {
		return err
	}
	p := filepath.Join(cfg.DataDir, "initial-admin-password")
	if err := os.WriteFile(p, []byte(pw+"\n"), 0o600); err != nil {
		return err
	}
	slog.Info("created user admin; password written", "file", p)
	return nil
}

func runPasswd(ctx context.Context, cfg config.Config, user string) error {
	store, closeDB, err := openStore(ctx, cfg)
	if err != nil {
		return err
	}
	defer closeDB()
	fmt.Fprint(os.Stderr, "New password: ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return err
	}
	pw := strings.TrimRight(line, "\r\n")
	if len(pw) < 10 {
		return errors.New("password must be at least 10 characters")
	}
	if err := store.SetPassword(ctx, user, pw); err != nil {
		return err
	}
	os.Remove(filepath.Join(cfg.DataDir, "initial-admin-password"))
	fmt.Fprintln(os.Stderr, "password updated, sessions of", user, "ended")
	return nil
}
