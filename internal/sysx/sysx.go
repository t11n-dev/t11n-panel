// Package sysx runs commands (always argv, never a shell string chosen by
// the caller), resolves users and writes files atomically. Used by the agent.
package sysx

import (
	"bufio"
	"bytes"
	"context"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
	"sync"
	"syscall"
)

type Opts struct {
	Env      []string // added to the environment
	CleanEnv bool     // do not inherit the agent's environment
	Dir      string
	UID, GID int // run as this user when UID > 0
	Stdin    io.Reader
}

// LogFunc receives one line of output.
type LogFunc func(string)

func command(ctx context.Context, o Opts, name string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, name, args...)
	if o.CleanEnv {
		cmd.Env = append([]string{"LANG=C.UTF-8"}, o.Env...)
	} else {
		cmd.Env = append(os.Environ(), o.Env...)
	}
	cmd.Dir = o.Dir
	cmd.Stdin = o.Stdin
	cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
	if o.UID > 0 {
		cmd.SysProcAttr.Credential = &syscall.Credential{Uid: uint32(o.UID), Gid: uint32(o.GID), Groups: []uint32{}}
	}
	// Kill the whole process group on cancel (builds spawn children).
	cmd.Cancel = func() error { return syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL) }
	return cmd
}

// Run streams combined stdout/stderr line by line to log.
func Run(ctx context.Context, o Opts, log LogFunc, name string, args ...string) error {
	cmd := command(ctx, o, name, args...)
	pr, pw := io.Pipe()
	cmd.Stdout, cmd.Stderr = pw, pw
	if log != nil {
		log("$ " + name + " " + strings.Join(args, " "))
	}
	if err := cmd.Start(); err != nil {
		pw.Close()
		return err
	}
	done := make(chan struct{})
	go func() {
		defer close(done)
		sc := bufio.NewScanner(pr)
		sc.Buffer(make([]byte, 64*1024), 1024*1024)
		for sc.Scan() {
			if log != nil {
				log(sc.Text())
			}
		}
		io.Copy(io.Discard, pr)
	}()
	err := cmd.Wait()
	pw.Close()
	<-done
	return err
}

// Output returns stdout; stderr is folded into the error.
func Output(ctx context.Context, o Opts, name string, args ...string) ([]byte, error) {
	cmd := command(ctx, o, name, args...)
	var stderr bytes.Buffer
	cmd.Stderr = &stderr
	out, err := cmd.Output()
	if err != nil {
		msg := strings.TrimSpace(stderr.String())
		if msg == "" {
			msg = strings.TrimSpace(string(out))
		}
		return out, fmt.Errorf("%s: %w: %s", filepath.Base(name), err, msg)
	}
	return out, nil
}

// Combined returns stdout+stderr together (for tools like nginx -t).
func Combined(ctx context.Context, o Opts, name string, args ...string) ([]byte, error) {
	cmd := command(ctx, o, name, args...)
	return cmd.CombinedOutput()
}

func Exists(p string) bool {
	_, err := os.Stat(p)
	return err == nil
}

func IsFile(p string) bool {
	st, err := os.Stat(p)
	return err == nil && !st.IsDir()
}

type User struct {
	Name     string
	UID, GID int
	Home     string
}

func LookupUser(name string) (User, error) {
	u, err := user.Lookup(name)
	if err != nil {
		return User{}, err
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	return User{Name: u.Username, UID: uid, GID: gid, Home: u.HomeDir}, nil
}

// EnsureSystemUser creates a locked system user with the given home if missing.
func EnsureSystemUser(ctx context.Context, name, home string) (User, error) {
	if u, err := LookupUser(name); err == nil {
		return u, nil
	}
	if _, err := Output(ctx, Opts{}, "useradd", "--system", "--user-group", "--home-dir", home,
		"--no-create-home", "--shell", "/usr/sbin/nologin", name); err != nil {
		return User{}, err
	}
	return LookupUser(name)
}

func DeleteUser(ctx context.Context, name string) error {
	if _, err := LookupUser(name); err != nil {
		return nil
	}
	_, err := Output(ctx, Opts{}, "userdel", name)
	return err
}

// WriteFile writes atomically (temp file + rename) and sets owner/mode.
// uid/gid < 0 keep root.
func WriteFile(path string, data []byte, perm os.FileMode, uid, gid int) error {
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return err
	}
	f, err := os.CreateTemp(dir, ".t11n-*")
	if err != nil {
		return err
	}
	tmp := f.Name()
	defer os.Remove(tmp)
	if _, err := f.Write(data); err != nil {
		f.Close()
		return err
	}
	if err := f.Close(); err != nil {
		return err
	}
	if err := os.Chmod(tmp, perm); err != nil {
		return err
	}
	if uid >= 0 {
		if err := os.Chown(tmp, uid, gid); err != nil {
			return err
		}
	}
	return os.Rename(tmp, path)
}

// MkdirOwned creates dir (and parents) and chowns the leaf.
func MkdirOwned(path string, perm os.FileMode, uid, gid int) error {
	if err := os.MkdirAll(path, perm); err != nil {
		return err
	}
	if err := os.Chmod(path, perm); err != nil {
		return err
	}
	return os.Chown(path, uid, gid)
}

// ChownR chowns a tree (no symlink following).
func ChownR(root string, uid, gid int) error {
	return filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			return err
		}
		return os.Lchown(p, uid, gid)
	})
}

func Systemctl(ctx context.Context, args ...string) error {
	_, err := Output(ctx, Opts{}, "systemctl", args...)
	return err
}

// aptEnv keeps apt quiet and non-interactive; needrestart must not restart
// unrelated services in the middle of a task.
var aptEnv = []string{"DEBIAN_FRONTEND=noninteractive", "NEEDRESTART_SUSPEND=1"}

// Apt runs apt-get, waiting for other apt runs (unattended-upgrades) to end
// and keeping locally changed config files.
func Apt(ctx context.Context, log LogFunc, args ...string) error {
	base := []string{"-o", "DPkg::Lock::Timeout=300", "-o", "Dpkg::Options::=--force-confdef", "-o", "Dpkg::Options::=--force-confold"}
	return Run(ctx, Opts{Env: aptEnv}, log, "apt-get", append(base, args...)...)
}

// InstalledPackages returns every installed package.
func InstalledPackages(ctx context.Context) map[string]bool {
	out, _ := Output(ctx, Opts{}, "dpkg-query", "-W", "-f", "${db:Status-Abbrev} ${Package}\n")
	m := map[string]bool{}
	for _, l := range strings.Split(string(out), "\n") {
		if f := strings.Fields(l); len(f) == 2 && strings.HasPrefix(f[0], "i") {
			m[f[1]] = true
		}
	}
	return m
}

// TrackNew records every package (dependencies included) that was not there
// in before, so uninstalling removes exactly what the panel added.
func TrackNew(ctx context.Context, before map[string]bool) {
	if len(before) == 0 {
		return
	}
	var fresh []string
	for p := range InstalledPackages(ctx) {
		if !before[p] {
			fresh = append(fresh, p)
		}
	}
	slices.Sort(fresh)
	Track(Installed{Packages: fresh})
}

// aptMu serializes apt runs so that package tracking cannot mix two of them.
var aptMu sync.Mutex

// AptInstall installs packages non-interactively, streaming output.
func AptInstall(ctx context.Context, log LogFunc, pkgs ...string) error {
	aptMu.Lock()
	defer aptMu.Unlock()
	if len(MissingPackages(ctx, pkgs...)) == 0 {
		return nil
	}
	if err := Apt(ctx, log, "update"); err != nil {
		return err
	}
	before := InstalledPackages(ctx)
	defer TrackNew(ctx, before) // also after a partial failure
	return Apt(ctx, log, append([]string{"install", "-y", "--no-install-recommends"}, pkgs...)...)
}

// AptPurge removes packages (and their configuration).
func AptPurge(ctx context.Context, log LogFunc, pkgs ...string) error {
	return aptDelete(ctx, log, "purge", pkgs)
}

// AptRemove uninstalls packages but keeps their configuration and data:
// purging a database package can delete its data directory.
func AptRemove(ctx context.Context, log LogFunc, pkgs ...string) error {
	return aptDelete(ctx, log, "remove", pkgs)
}

func aptDelete(ctx context.Context, log LogFunc, verb string, pkgs []string) error {
	aptMu.Lock()
	defer aptMu.Unlock()
	have := InstalledPackages(ctx)
	var present []string
	for _, p := range pkgs {
		if have[p] && !slices.Contains(present, p) {
			present = append(present, p)
		}
	}
	if len(present) > 0 {
		if err := Apt(ctx, log, append([]string{verb, "-y"}, present...)...); err != nil {
			return err
		}
	}
	// Dependencies nobody needs any more — but only those the panel added.
	if deps := orphans(ctx); len(deps) > 0 {
		Apt(ctx, log, append([]string{verb, "-y"}, deps...)...)
	}
	if verb == "purge" {
		// After "remove" they stay tracked: the uninstaller purges the leftovers.
		now := InstalledPackages(ctx)
		var gone []string
		for _, p := range readTrackLocked().Packages {
			if !now[p] {
				gone = append(gone, p)
			}
		}
		Untrack(Installed{Packages: gone})
	}
	return nil
}

// orphans lists tracked packages that apt considers no longer needed.
func orphans(ctx context.Context) []string {
	out, err := Output(ctx, Opts{Env: aptEnv}, "apt-get", "-s", "autoremove")
	if err != nil {
		return nil
	}
	tracked := readTrackLocked().Packages
	var res []string
	for _, l := range strings.Split(string(out), "\n") {
		if f := strings.Fields(l); len(f) >= 2 && f[0] == "Remv" && slices.Contains(tracked, f[1]) {
			res = append(res, f[1])
		}
	}
	return res
}

// MissingPackages returns the packages of pkgs that are not installed.
func MissingPackages(ctx context.Context, pkgs ...string) []string {
	var miss []string
	for _, p := range pkgs {
		out, err := Output(ctx, Opts{}, "dpkg-query", "-W", "-f", "${db:Status-Abbrev}", p)
		if err != nil || !strings.HasPrefix(string(out), "ii") {
			miss = append(miss, p)
		}
	}
	return miss
}

// Ensure installs the package providing each missing command (cmd → package).
func Ensure(ctx context.Context, log LogFunc, need map[string]string) error {
	var pkgs []string
	for cmd, pkg := range need {
		if !HasCommand(cmd) {
			pkgs = append(pkgs, pkg)
		}
	}
	if len(pkgs) == 0 {
		return nil
	}
	if log != nil {
		log("▸ Installing " + strings.Join(pkgs, ", "))
	}
	return AptInstall(ctx, log, pkgs...)
}

// HasCommand reports whether an executable is on the agent's PATH.
func HasCommand(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

var ErrNotInstalled = errors.New("not installed")

// Download fetches url into a new temporary file (max 512 MiB) and returns its path.
func Download(ctx context.Context, url string) (string, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return "", err
	}
	req.Header.Set("User-Agent", "t11n-panel")
	resp, err := http.DefaultClient.Do(req)
	if err != nil {
		return "", err
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusOK {
		return "", fmt.Errorf("download %s: %s", url, resp.Status)
	}
	f, err := os.CreateTemp("", "t11n-dl-*")
	if err != nil {
		return "", err
	}
	defer f.Close()
	if _, err := io.Copy(f, io.LimitReader(resp.Body, 512<<20)); err != nil {
		os.Remove(f.Name())
		return "", err
	}
	return f.Name(), nil
}

// RunScript downloads an installer script over HTTPS and runs it with sh.
func RunScript(ctx context.Context, log LogFunc, url string, env []string, args ...string) error {
	path, err := Download(ctx, url)
	if err != nil {
		return err
	}
	defer os.Remove(path)
	return Run(ctx, Opts{Env: env}, log, "sh", append([]string{path}, args...)...)
}

// DirSizeQuick sums file sizes under dir (no cross-device check; small trees).
func DirSizeQuick(dir string) (int64, error) {
	var n int64
	err := filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if !d.IsDir() {
			if fi, e := d.Info(); e == nil {
				n += fi.Size()
			}
		}
		return nil
	})
	return n, err
}

// LookupUserByUID returns the user name for a numeric uid string.
func LookupUserByUID(uid string) (string, error) {
	u, err := user.LookupId(uid)
	if err != nil {
		return "", err
	}
	return u.Username, nil
}
