// Command t11n is the single binary of the panel.
//
//	t11n panel      [-config path]          web panel (unprivileged user)
//	t11n agent      [-config path]          privileged agent (root)
//	t11n info       [-config path]          print URL, port and login
//	t11n passwd     [-config path] <user>   set a password (read from stdin)
//	t11n reset-2fa  [-config path] <user>   turn off two-factor login
//	t11n backup     -kind app|site|db-mariadb|db-postgresql -name X [-upload] [-keep N]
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
	"net"
	"net/http"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"t11n/panel/internal/acme"
	"t11n/panel/internal/agent"
	"t11n/panel/internal/api"
	"t11n/panel/internal/apps"
	"t11n/panel/internal/auth"
	"t11n/panel/internal/backup"
	"t11n/panel/internal/config"
	"t11n/panel/internal/db"
	"t11n/panel/internal/mail"
	"t11n/panel/internal/runtime"
	"t11n/panel/internal/sites"
	"t11n/panel/internal/store"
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
	kind := fl.String("kind", "", "backup kind")
	name := fl.String("name", "", "backup target name")
	upload := fl.Bool("upload", false, "upload backup to S3")
	keep := fl.Int("keep", backup.DefKeep, "local backups to keep")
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
	case "info":
		err = runInfo(cfg)
	case "passwd":
		if fl.NArg() != 1 {
			usage()
		}
		err = runPasswd(ctx, cfg, fl.Arg(0))
	case "reset-2fa":
		if fl.NArg() != 1 {
			usage()
		}
		err = runReset2FA(ctx, cfg, fl.Arg(0))
	case "backup":
		_, err = backup.Create(ctx, backup.Req{Kind: *kind, Name: *name, Upload: *upload, Keep: *keep},
			func(l string) { fmt.Println(time.Now().Format("2006-01-02 15:04:05"), l) })
	default:
		usage()
	}
	if err != nil {
		fatal(err)
	}
}

func usage() {
	fmt.Fprintln(os.Stderr, "usage: t11n panel|agent|info|passwd <user>|reset-2fa <user>|backup|version [-config path]")
	os.Exit(2)
}

func fatal(err error) {
	slog.Error("fatal", "err", err)
	os.Exit(1)
}

func runAgent(ctx context.Context, cfg config.Config) error {
	reg := runtime.NewRegistry(runtime.Paths{ToolsDir: cfg.ToolsDir, RuntimesDir: cfg.RuntimesDir})
	if err := os.MkdirAll(agent.StageDir(cfg), 0o700); err != nil {
		return err
	}
	if cfg.PanelUID >= 0 {
		os.Chown(agent.StageDir(cfg), cfg.PanelUID, cfg.PanelGID)
	}
	srv := agent.NewServer(cfg.AgentSocket, cfg.PanelUID, cfg.PanelGID)
	agent.RegisterOps(srv, agent.Deps{Cfg: cfg, Reg: reg, Apps: &apps.Manager{Runtimes: reg}, Version: version})
	go acme.RenewLoop(ctx, func() {
		sites.Reload(context.Background())
		mail.Reload(context.Background())
	})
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

type stores struct {
	auth  *auth.Store
	store *store.Store
	close func()
}

func openStores(ctx context.Context, cfg config.Config) (stores, error) {
	if err := os.MkdirAll(cfg.DataDir, 0o700); err != nil {
		return stores{}, err
	}
	d, err := db.Open(ctx, cfg.DataDir)
	if err != nil {
		return stores{}, err
	}
	return stores{auth: &auth.Store{DB: d}, store: &store.Store{DB: d}, close: func() { d.Close() }}, nil
}

func runPanel(ctx context.Context, cfg config.Config) error {
	st, err := openStores(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.close()
	secret, err := loadSecret(cfg.DataDir)
	if err != nil {
		return err
	}
	if err := ensureAdmin(ctx, cfg, st.auth); err != nil {
		return err
	}
	stage := agent.StageDir(cfg)
	if err := os.MkdirAll(stage, 0o700); err != nil {
		return err
	}
	cleanStage(stage, 0)
	st.store.MarkStaleDeploys(ctx)

	srv := api.New(ctx, api.Options{Config: cfg, Version: version, Secret: secret, Auth: st.auth, Store: st.store,
		Agent: &agent.Client{Socket: cfg.AgentSocket}})
	hs := &http.Server{
		Addr:              cfg.Listen,
		Handler:           srv.Handler(),
		ReadHeaderTimeout: 10 * time.Second,
		IdleTimeout:       120 * time.Second,
		MaxHeaderBytes:    64 << 10,
		// No ReadTimeout/WriteTimeout: large uploads, SSE and the terminal are long-lived.
	}

	go func() {
		t := time.NewTicker(time.Hour)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				st.auth.PurgeExpired(ctx)
				st.store.PruneAudit(ctx)
				cleanStage(stage, 6*time.Hour)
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

// cleanStage removes leftover staged transfers older than age.
func cleanStage(dir string, age time.Duration) {
	ents, _ := os.ReadDir(dir)
	for _, e := range ents {
		if info, err := e.Info(); err == nil && time.Since(info.ModTime()) >= age {
			os.Remove(filepath.Join(dir, e.Name()))
		}
	}
}

// ensureAdmin creates "admin" with a random password on first start and
// writes it to a root/panel-only file (never to the log).
func ensureAdmin(ctx context.Context, cfg config.Config, a *auth.Store) error {
	n, err := a.UserCount(ctx)
	if err != nil || n > 0 {
		return err
	}
	pw := auth.RandomToken(15)
	if err := a.SetPassword(ctx, "admin", pw); err != nil {
		return err
	}
	p := filepath.Join(cfg.DataDir, "initial-admin-password")
	if err := os.WriteFile(p, []byte(pw+"\n"), 0o600); err != nil {
		return err
	}
	slog.Info("created user admin; password written", "file", p)
	return nil
}

func readPassword() (string, error) {
	fmt.Fprint(os.Stderr, "New password: ")
	line, err := bufio.NewReader(os.Stdin).ReadString('\n')
	if err != nil && line == "" {
		return "", err
	}
	pw := strings.TrimRight(line, "\r\n")
	if len(pw) < 10 {
		return "", errors.New("password must be at least 10 characters")
	}
	return pw, nil
}

func runPasswd(ctx context.Context, cfg config.Config, user string) error {
	st, err := openStores(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.close()
	pw, err := readPassword()
	if err != nil {
		return err
	}
	if err := st.auth.SetPassword(ctx, user, pw); err != nil {
		return err
	}
	os.Remove(filepath.Join(cfg.DataDir, "initial-admin-password"))
	fmt.Fprintln(os.Stderr, "password updated, sessions of", user, "ended")
	return nil
}

func runReset2FA(ctx context.Context, cfg config.Config, user string) error {
	st, err := openStores(ctx, cfg)
	if err != nil {
		return err
	}
	defer st.close()
	res, err := st.auth.DB.ExecContext(ctx, `UPDATE users SET totp_secret = '' WHERE username = ?`, user)
	if err != nil {
		return err
	}
	if n, _ := res.RowsAffected(); n == 0 {
		return fmt.Errorf("no user %q", user)
	}
	fmt.Fprintln(os.Stderr, "two-factor login disabled for", user)
	return nil
}

// runInfo prints how to reach the panel (run as root on the server).
func runInfo(cfg config.Config) error {
	ip := "SERVER_IP"
	if c, err := net.Dial("udp", "1.1.1.1:53"); err == nil { // no packet is sent
		ip = c.LocalAddr().(*net.UDPAddr).IP.String()
		c.Close()
	}
	scheme := "http"
	if cfg.TLSCert != "" {
		scheme = "https"
	}
	fmt.Printf("\n  T11N Panel %s\n\n", version)
	fmt.Printf("  URL:       %s://%s:%d/%s\n", scheme, ip, cfg.Port(), cfg.Entrance)
	fmt.Printf("  Port:      %d\n", cfg.Port())
	if b, err := os.ReadFile(filepath.Join(cfg.DataDir, "initial-admin-password")); err == nil {
		fmt.Printf("  Username:  admin\n  Password:  %s\n", strings.TrimSpace(string(b)))
	} else {
		fmt.Printf("  Username:  admin  (password was changed; reset: t11n passwd admin)\n")
	}
	fmt.Println()
	return nil
}
