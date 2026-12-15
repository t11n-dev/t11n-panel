// Package apps runs long-lived applications as hardened systemd services,
// each under its own system user, with Git deploys into timestamped
// releases and an atomic "current" symlink (instant rollback).
//
//	/srv/apps/<name>/
//	  releases/<YYYYmmdd-HHMMSS>/   one checkout per deploy
//	  current -> releases/…        WorkingDirectory of the service
//	  shared/                      survives deploys (uploads, sqlite, …)
//	  .ssh/id_ed25519              deploy key (read-only on the Git host)
package apps

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strconv"
	"strings"
	"time"

	"t11n/panel/internal/runtime"
	"t11n/panel/internal/sysx"
	"t11n/panel/internal/validate"
)

const (
	Root        = "/srv/apps"
	envDir      = "/etc/t11n/apps"
	keepRelease = 5
)

type EnvVar struct {
	Key   string `json:"key"`
	Value string `json:"value"`
}

type Spec struct {
	Name       string   `json:"name"`
	Runtime    string   `json:"runtime"` // node | python | go | … | none
	Version    string   `json:"version"`
	Command    string   `json:"command"` // e.g. "node server.js"
	Port       int      `json:"port"`    // exported as $PORT; 0 = none
	Env        []EnvVar `json:"env"`
	MemoryMB   int      `json:"memory_mb"`   // 0 = unlimited
	CPUPercent int      `json:"cpu_percent"` // 0 = unlimited, 100 = one core
	Repo       string   `json:"repo"`
	Branch     string   `json:"branch"`
	Build      string   `json:"build"` // e.g. "npm ci && npm run build"
}

var (
	repoRe    = regexp.MustCompile(`^(https://[^\s'"\\]+|ssh://[^\s'"\\]+|[A-Za-z0-9._-]+@[A-Za-z0-9.-]+:[^\s'"\\]+)$`)
	branchRe  = regexp.MustCompile(`^[A-Za-z0-9][A-Za-z0-9._/-]{0,99}$`)
	releaseRe = regexp.MustCompile(`^[0-9]{8}-[0-9]{6}$|^initial$|^restore-[0-9]{8}-[0-9]{6}$`)
)

func (s *Spec) Validate() error {
	if err := validate.Name(s.Name); err != nil {
		return err
	}
	if s.Runtime != "" && s.Runtime != "none" && s.Version == "" {
		return errors.New("pick a runtime version")
	}
	if err := validate.Line(s.Version, 64); err != nil {
		return err
	}
	if strings.TrimSpace(s.Command) == "" {
		return errors.New("start command is required")
	}
	if err := validate.Line(s.Command, 1000); err != nil {
		return fmt.Errorf("command: %w", err)
	}
	if err := validate.Line(s.Build, 2000); err != nil {
		return fmt.Errorf("build: %w", err)
	}
	if s.Port != 0 {
		if err := validate.Port(s.Port); err != nil {
			return err
		}
	}
	if s.MemoryMB < 0 || s.MemoryMB > 1<<20 || s.CPUPercent < 0 || s.CPUPercent > 6400 {
		return errors.New("invalid resource limits")
	}
	for _, e := range s.Env {
		if err := validate.EnvKey(e.Key); err != nil {
			return err
		}
		if err := validate.Line(e.Value, 4096); err != nil {
			return fmt.Errorf("%s: %w", e.Key, err)
		}
	}
	if s.Repo != "" {
		if !repoRe.MatchString(s.Repo) {
			return errors.New("repository must be an https://, ssh:// or git@host:path URL")
		}
		if s.Branch == "" {
			s.Branch = "main"
		}
		if !branchRe.MatchString(s.Branch) {
			return errors.New("invalid branch")
		}
	}
	return nil
}

func UserName(app string) string { return "app-" + app }
func Unit(app string) string     { return "t11n-app-" + app + ".service" }
func Dir(app string) string      { return filepath.Join(Root, app) }

type Manager struct{ Runtimes *runtime.Registry }

// basePath is appended after the runtime's own directories.
const basePath = "/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"

// processEnv builds the environment for the service and for builds.
func (m *Manager) processEnv(ctx context.Context, s Spec) ([]string, error) {
	re, err := m.Runtimes.Env(ctx, s.Runtime, s.Version)
	if err != nil {
		return nil, err
	}
	home := Dir(s.Name)
	path := strings.Join(append(append([]string{}, re.Path...), basePath), ":")
	env := []string{"PATH=" + path, "HOME=" + home, "CARGO_HOME=" + filepath.Join(home, ".cargo"),
		"GOPATH=" + filepath.Join(home, "go"), "npm_config_update_notifier=false"}
	env = append(env, re.Vars...)
	if s.Port != 0 {
		env = append(env, "PORT="+strconv.Itoa(s.Port))
	}
	return env, nil
}

// systemdQuote quotes a value for a unit file line: escapes \ and ", and
// doubles % (specifiers) and $ (variable expansion).
func systemdQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`, `$`, `$$`)
	return `"` + r.Replace(s) + `"`
}

// assignQuote quotes an Environment= assignment: no $ expansion happens
// there, but % specifiers do.
func assignQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`, `%`, `%%`)
	return `"` + r.Replace(s) + `"`
}

// envFileQuote quotes a value for EnvironmentFile=.
func envFileQuote(s string) string {
	r := strings.NewReplacer(`\`, `\\`, `"`, `\"`)
	return `"` + r.Replace(s) + `"`
}

func (m *Manager) unitFile(s Spec, env []string) string {
	var b strings.Builder
	fmt.Fprintf(&b, "# Managed by T11N Panel. Do not edit: changes are overwritten.\n")
	fmt.Fprintf(&b, "[Unit]\nDescription=t11n app %s\nAfter=network-online.target\nWants=network-online.target\nStartLimitIntervalSec=60\nStartLimitBurst=10\n\n", s.Name)
	fmt.Fprintf(&b, "[Service]\nType=simple\nUser=%s\nGroup=%s\n", UserName(s.Name), UserName(s.Name))
	fmt.Fprintf(&b, "WorkingDirectory=%s\n", filepath.Join(Dir(s.Name), "current"))
	for _, e := range env {
		fmt.Fprintf(&b, "Environment=%s\n", assignQuote(e))
	}
	fmt.Fprintf(&b, "EnvironmentFile=-%s\n", filepath.Join(envDir, s.Name+".env"))
	fmt.Fprintf(&b, "ExecStart=/bin/bash -c %s\n", systemdQuote("exec "+s.Command))
	b.WriteString("Restart=always\nRestartSec=3\nKillMode=mixed\nTimeoutStopSec=20\n")
	if s.MemoryMB > 0 {
		fmt.Fprintf(&b, "MemoryMax=%dM\nMemorySwapMax=0\n", s.MemoryMB)
	}
	if s.CPUPercent > 0 {
		fmt.Fprintf(&b, "CPUQuota=%d%%\n", s.CPUPercent)
	}
	b.WriteString("NoNewPrivileges=yes\nProtectSystem=strict\nProtectHome=yes\nPrivateTmp=yes\nPrivateDevices=yes\n")
	b.WriteString("ProtectKernelTunables=yes\nProtectKernelModules=yes\nProtectControlGroups=yes\nRestrictSUIDSGID=yes\nLockPersonality=yes\n")
	fmt.Fprintf(&b, "ReadWritePaths=%s\n", Dir(s.Name))
	b.WriteString("StandardOutput=journal\nStandardError=journal\n")
	fmt.Fprintf(&b, "\n[Install]\nWantedBy=multi-user.target\n")
	return b.String()
}

// ensureLayout creates the user and directories; returns the user.
func ensureLayout(ctx context.Context, name string) (sysx.User, error) {
	dir := Dir(name)
	u, err := sysx.EnsureSystemUser(ctx, UserName(name), dir)
	if err != nil {
		return u, err
	}
	if err := os.MkdirAll(Root, 0o755); err != nil {
		return u, err
	}
	for _, d := range []string{dir, filepath.Join(dir, "releases"), filepath.Join(dir, "shared")} {
		if err := sysx.MkdirOwned(d, 0o750, u.UID, u.GID); err != nil {
			return u, err
		}
	}
	cur := filepath.Join(dir, "current")
	if _, err := os.Lstat(cur); errors.Is(err, os.ErrNotExist) {
		initial := filepath.Join(dir, "releases", "initial")
		if err := sysx.MkdirOwned(initial, 0o750, u.UID, u.GID); err != nil {
			return u, err
		}
		if err := switchCurrent(dir, initial, u); err != nil {
			return u, err
		}
	}
	return u, nil
}

// switchCurrent atomically repoints current -> target.
func switchCurrent(dir, target string, u sysx.User) error {
	tmp := filepath.Join(dir, ".current.tmp")
	os.Remove(tmp)
	rel, err := filepath.Rel(dir, target)
	if err != nil {
		return err
	}
	if err := os.Symlink(rel, tmp); err != nil {
		return err
	}
	os.Lchown(tmp, u.UID, u.GID)
	return os.Rename(tmp, filepath.Join(dir, "current"))
}

// Apply writes the env file and the unit, then (re)starts the service if
// it was running or start is true.
func (m *Manager) Apply(ctx context.Context, s Spec, start bool) error {
	if err := s.Validate(); err != nil {
		return err
	}
	u, err := ensureLayout(ctx, s.Name)
	if err != nil {
		return err
	}
	env, err := m.processEnv(ctx, s)
	if err != nil {
		return err
	}
	var ef strings.Builder
	for _, e := range s.Env {
		fmt.Fprintf(&ef, "%s=%s\n", e.Key, envFileQuote(e.Value))
	}
	if err := sysx.WriteFile(filepath.Join(envDir, s.Name+".env"), []byte(ef.String()), 0o640, 0, u.GID); err != nil {
		return err
	}
	unitPath := filepath.Join("/etc/systemd/system", Unit(s.Name))
	if err := sysx.WriteFile(unitPath, []byte(m.unitFile(s, env)), 0o644, -1, -1); err != nil {
		return err
	}
	if err := sysx.Systemctl(ctx, "daemon-reload"); err != nil {
		return err
	}
	if err := sysx.Systemctl(ctx, "enable", Unit(s.Name)); err != nil {
		return err
	}
	if start || isActive(ctx, s.Name) {
		return sysx.Systemctl(ctx, "restart", Unit(s.Name))
	}
	return nil
}

func isActive(ctx context.Context, name string) bool {
	return sysx.Systemctl(ctx, "is-active", "--quiet", Unit(name)) == nil
}

func (m *Manager) Control(ctx context.Context, name, action string) error {
	if err := validate.Name(name); err != nil {
		return err
	}
	switch action {
	case "start", "stop", "restart":
		return sysx.Systemctl(ctx, action, Unit(name))
	}
	return fmt.Errorf("unknown action %q", action)
}

type Status struct {
	Name     string `json:"name"`
	State    string `json:"state"` // active | inactive | failed | activating …
	Sub      string `json:"sub"`
	PID      int    `json:"pid"`
	Memory   uint64 `json:"memory"`
	CPUNanos uint64 `json:"cpu_nanos"`
	Since    string `json:"since"`
	Restarts int    `json:"restarts"`
	Current  string `json:"current"` // release name
}

// Statuses reads several units with one systemctl call.
func Statuses(ctx context.Context, names []string) (map[string]Status, error) {
	res := map[string]Status{}
	if len(names) == 0 {
		return res, nil
	}
	args := []string{"show", "-p", "Id,ActiveState,SubState,MainPID,MemoryCurrent,CPUUsageNSec,ActiveEnterTimestamp,NRestarts"}
	for _, n := range names {
		if validate.Name(n) == nil {
			args = append(args, Unit(n))
		}
	}
	out, err := sysx.Output(ctx, sysx.Opts{}, "systemctl", args...)
	if err != nil {
		return nil, err
	}
	for _, block := range strings.Split(string(out), "\n\n") {
		kv := map[string]string{}
		for _, l := range strings.Split(block, "\n") {
			if k, v, ok := strings.Cut(l, "="); ok {
				kv[k] = v
			}
		}
		id := strings.TrimSuffix(strings.TrimPrefix(kv["Id"], "t11n-app-"), ".service")
		if id == "" {
			continue
		}
		st := Status{Name: id, State: kv["ActiveState"], Sub: kv["SubState"], Since: kv["ActiveEnterTimestamp"]}
		st.PID, _ = strconv.Atoi(kv["MainPID"])
		st.Restarts, _ = strconv.Atoi(kv["NRestarts"])
		if v, err := strconv.ParseUint(kv["MemoryCurrent"], 10, 64); err == nil {
			st.Memory = v
		}
		if v, err := strconv.ParseUint(kv["CPUUsageNSec"], 10, 64); err == nil {
			st.CPUNanos = v
		}
		if t, err := os.Readlink(filepath.Join(Dir(id), "current")); err == nil {
			st.Current = filepath.Base(t)
		}
		if !sysx.IsFile(filepath.Join("/etc/systemd/system", Unit(id))) {
			st.State = "missing"
		}
		res[id] = st
	}
	return res, nil
}

// Logs returns the last n journal lines, or follows (streams) until ctx ends.
func Logs(ctx context.Context, unit string, n int, follow bool, log sysx.LogFunc) error {
	if n <= 0 || n > 5000 {
		n = 200
	}
	args := []string{"-u", unit, "-n", strconv.Itoa(n), "--no-pager", "-o", "short-iso", "--no-hostname"}
	if follow {
		args = append(args, "-f")
	}
	cmd := sysx.Opts{}
	err := sysx.Run(ctx, cmd, func(l string) {
		if !strings.HasPrefix(l, "$ journalctl") {
			log(l)
		}
	}, "journalctl", args...)
	if follow && ctx.Err() != nil {
		return nil
	}
	return err
}

type Release struct {
	Name    string    `json:"name"`
	Current bool      `json:"current"`
	Created time.Time `json:"created"`
	Commit  string    `json:"commit,omitempty"`
}

func Releases(name string) ([]Release, error) {
	if err := validate.Name(name); err != nil {
		return nil, err
	}
	dir := filepath.Join(Dir(name), "releases")
	ents, err := os.ReadDir(dir)
	if errors.Is(err, os.ErrNotExist) {
		return nil, nil
	}
	if err != nil {
		return nil, err
	}
	cur, _ := os.Readlink(filepath.Join(Dir(name), "current"))
	var rs []Release
	for _, e := range ents {
		if !e.IsDir() || !releaseRe.MatchString(e.Name()) {
			continue
		}
		info, _ := e.Info()
		r := Release{Name: e.Name(), Current: filepath.Base(cur) == e.Name()}
		if info != nil {
			r.Created = info.ModTime()
		}
		if b, err := os.ReadFile(filepath.Join(dir, e.Name(), ".t11n-commit")); err == nil {
			r.Commit = strings.TrimSpace(string(b))
		}
		rs = append(rs, r)
	}
	sort.Slice(rs, func(i, j int) bool { return rs[i].Name > rs[j].Name })
	return rs, nil
}

// Deploy clones the repo into a new release, builds it as the app user,
// switches current and restarts. On failure, current is left untouched.
func (m *Manager) Deploy(ctx context.Context, s Spec, log sysx.LogFunc) (err error) {
	if err := s.Validate(); err != nil {
		return err
	}
	if s.Repo == "" {
		return errors.New("no repository configured for this app")
	}
	if err := m.Apply(ctx, s, false); err != nil {
		return err
	}
	u, err := sysx.LookupUser(UserName(s.Name))
	if err != nil {
		return err
	}
	dir := Dir(s.Name)
	name := time.Now().Format("20060102-150405")
	rel := filepath.Join(dir, "releases", name)
	defer func() {
		if err != nil {
			os.RemoveAll(rel)
			log("✗ deploy failed, current release unchanged")
		}
	}()

	env, err := m.processEnv(ctx, s)
	if err != nil {
		return err
	}
	for _, e := range s.Env {
		env = append(env, e.Key+"="+e.Value)
	}
	gitEnv := append(append([]string{}, env...), "GIT_TERMINAL_PROMPT=0")
	key := filepath.Join(dir, ".ssh", "id_ed25519")
	if sysx.IsFile(key) {
		gitEnv = append(gitEnv, "GIT_SSH_COMMAND=ssh -i "+key+" -o IdentitiesOnly=yes -o StrictHostKeyChecking=accept-new -o UserKnownHostsFile="+filepath.Join(dir, ".ssh", "known_hosts"))
	}
	asUser := sysx.Opts{CleanEnv: true, UID: u.UID, GID: u.GID}

	if err := sysx.Ensure(ctx, log, map[string]string{"git": "git", "ssh": "openssh-client"}); err != nil {
		return err
	}
	log("▸ Cloning " + s.Repo + " (" + s.Branch + ")")
	o := asUser
	o.Env, o.Dir = gitEnv, dir
	if err := sysx.Run(ctx, o, log, "git", "clone", "--depth", "1", "--branch", s.Branch, "--single-branch", "--", s.Repo, rel); err != nil {
		return fmt.Errorf("git clone: %w", err)
	}
	o.Dir = rel
	if out, err := sysx.Output(ctx, o, "git", "rev-parse", "--short", "HEAD"); err == nil {
		commit := strings.TrimSpace(string(out))
		if msg, err := sysx.Output(ctx, o, "git", "log", "-1", "--format=%s"); err == nil {
			commit += " " + strings.TrimSpace(string(msg))
		}
		os.WriteFile(filepath.Join(rel, ".t11n-commit"), []byte(commit), 0o644)
		log("▸ Commit " + commit)
	}

	if strings.TrimSpace(s.Build) != "" {
		log("▸ Building: " + s.Build)
		bo := asUser
		bo.Env, bo.Dir = env, rel
		if err := sysx.Run(ctx, bo, log, "/bin/bash", "-c", s.Build); err != nil {
			return fmt.Errorf("build: %w", err)
		}
	}

	log("▸ Activating release " + name)
	if err := switchCurrent(dir, rel, u); err != nil {
		return err
	}
	if err := sysx.Systemctl(ctx, "restart", Unit(s.Name)); err != nil {
		return fmt.Errorf("restart: %w", err)
	}
	time.Sleep(2 * time.Second)
	if !isActive(ctx, s.Name) {
		log("! service is not active after restart; check the logs")
	} else {
		log("✓ service running")
	}
	prune(dir, log)
	return nil
}

// prune keeps the newest releases and whatever current points to.
func prune(dir string, log sysx.LogFunc) {
	rs, err := Releases(filepath.Base(dir))
	if err != nil {
		return
	}
	kept := 0
	for _, r := range rs {
		if r.Current || r.Name == "initial" {
			continue
		}
		kept++
		if kept > keepRelease {
			os.RemoveAll(filepath.Join(dir, "releases", r.Name))
			log("▸ Removed old release " + r.Name)
		}
	}
}

func (m *Manager) Rollback(ctx context.Context, name, release string) error {
	if err := validate.Name(name); err != nil {
		return err
	}
	if !releaseRe.MatchString(release) {
		return errors.New("invalid release")
	}
	u, err := sysx.LookupUser(UserName(name))
	if err != nil {
		return err
	}
	target := filepath.Join(Dir(name), "releases", release)
	if st, err := os.Stat(target); err != nil || !st.IsDir() {
		return errors.New("release not found")
	}
	if err := switchCurrent(Dir(name), target, u); err != nil {
		return err
	}
	return sysx.Systemctl(ctx, "restart", Unit(name))
}

// Delete stops and removes the service; purge also removes files and user.
func (m *Manager) Delete(ctx context.Context, name string, purge bool) error {
	if err := validate.Name(name); err != nil {
		return err
	}
	sysx.Systemctl(ctx, "disable", "--now", Unit(name))
	os.Remove(filepath.Join("/etc/systemd/system", Unit(name)))
	os.Remove(filepath.Join(envDir, name+".env"))
	sysx.Systemctl(ctx, "daemon-reload")
	sysx.Systemctl(ctx, "reset-failed", Unit(name))
	if purge {
		if err := os.RemoveAll(Dir(name)); err != nil {
			return err
		}
		return sysx.DeleteUser(ctx, UserName(name))
	}
	return nil
}

// DeployKey returns the app's public key, generating it on first use.
func (m *Manager) DeployKey(ctx context.Context, name string) (string, error) {
	if err := sysx.Ensure(ctx, nil, map[string]string{"ssh-keygen": "openssh-client"}); err != nil {
		return "", err
	}
	if err := validate.Name(name); err != nil {
		return "", err
	}
	u, err := ensureLayout(ctx, name)
	if err != nil {
		return "", err
	}
	sshDir := filepath.Join(Dir(name), ".ssh")
	key := filepath.Join(sshDir, "id_ed25519")
	if !sysx.IsFile(key) {
		if err := sysx.MkdirOwned(sshDir, 0o700, u.UID, u.GID); err != nil {
			return "", err
		}
		if _, err := sysx.Output(ctx, sysx.Opts{UID: u.UID, GID: u.GID},
			"ssh-keygen", "-q", "-t", "ed25519", "-N", "", "-C", "t11n-"+name, "-f", key); err != nil {
			return "", err
		}
	}
	b, err := os.ReadFile(key + ".pub")
	return strings.TrimSpace(string(b)), err
}

// DiskUsage returns bytes used by the app directory (best effort).
func DiskUsage(ctx context.Context, name string) int64 {
	out, err := sysx.Output(ctx, sysx.Opts{}, "du", "-sb", Dir(name))
	if err != nil {
		return 0
	}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	if sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) > 0 {
			n, _ := strconv.ParseInt(f[0], 10, 64)
			return n
		}
	}
	return 0
}

// MarshalSpec is a helper for callers storing specs.
func MarshalSpec(s Spec) string { b, _ := json.Marshal(s); return string(b) }
