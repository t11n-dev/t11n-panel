// Package config loads the shared configuration used by both t11n-panel and t11n-agent.
package config

import (
	"encoding/json"
	"errors"
	"fmt"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
)

type Config struct {
	// Listen is the address of the web panel, e.g. ":28443".
	Listen string `json:"listen"`
	// Entrance is a secret path segment ("/<entrance>") that must be visited
	// before the panel answers anything but 404. Empty disables it (dev only).
	Entrance string `json:"entrance"`
	// TLSCert/TLSKey enable HTTPS when both are set.
	TLSCert string `json:"tls_cert"`
	TLSKey  string `json:"tls_key"`
	// SecureCookie sets the Secure flag on cookies. Keep true in production.
	SecureCookie bool `json:"secure_cookie"`

	// DataDir holds panel.db and secret.key.
	DataDir string `json:"data_dir"`
	// AgentSocket is the Unix socket between panel (unprivileged) and agent (root).
	AgentSocket string `json:"agent_socket"`
	// PanelUID is the only non-root uid the agent accepts on its socket.
	// -1 disables the peer check (development on a workstation only).
	PanelUID int `json:"panel_uid"`
	// PanelGID owns the socket file so the panel user can connect. -1 = leave as is.
	PanelGID int `json:"panel_gid"`

	// ToolsDir holds mise and uv (installed on first use).
	ToolsDir string `json:"tools_dir"`
	// RuntimesDir holds every runtime the panel installs; it never touches the system PATH.
	RuntimesDir string `json:"runtimes_dir"`
}

func Default() Config {
	return Config{
		Listen:       ":28443",
		SecureCookie: true,
		DataDir:      "/var/lib/t11n",
		AgentSocket:  "/run/t11n/agent.sock",
		PanelUID:     -1,
		PanelGID:     -1,
		ToolsDir:     "/opt/t11n/bin",
		RuntimesDir:  "/opt/t11n/runtimes",
	}
}

var entranceRe = regexp.MustCompile(`^[A-Za-z0-9_-]{8,64}$`)

// Load reads a JSON config on top of the defaults. A missing file yields the defaults.
func Load(path string) (Config, error) {
	cfg := Default()
	if path != "" {
		b, err := os.ReadFile(path)
		switch {
		case errors.Is(err, fs.ErrNotExist):
		case err != nil:
			return cfg, err
		default:
			if err := json.Unmarshal(b, &cfg); err != nil {
				return cfg, fmt.Errorf("parse %s: %w", path, err)
			}
		}
	}
	return cfg, cfg.validate()
}

func (c *Config) validate() error {
	if c.Entrance != "" && !entranceRe.MatchString(c.Entrance) {
		return errors.New("entrance must be 8-64 chars of [A-Za-z0-9_-]")
	}
	if (c.TLSCert == "") != (c.TLSKey == "") {
		return errors.New("tls_cert and tls_key must be set together")
	}
	for _, p := range []string{c.DataDir, c.AgentSocket, c.ToolsDir, c.RuntimesDir} {
		if p == "" || !filepath.IsAbs(p) {
			return fmt.Errorf("path %q must be absolute", p)
		}
	}
	return nil
}

// Port returns the numeric panel port from Listen (":28443" → 28443).
func (c Config) Port() int {
	_, p, ok := strings.Cut(c.Listen, ":")
	for ok && strings.Contains(p, ":") { // [::]:port
		_, p, ok = strings.Cut(p, ":")
	}
	n, _ := strconv.Atoi(p)
	return n
}
