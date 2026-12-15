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
	"os"
	"os/exec"
	"os/user"
	"path/filepath"
	"strconv"
	"strings"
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

// AptInstall installs packages non-interactively, streaming output.
func AptInstall(ctx context.Context, log LogFunc, pkgs ...string) error {
	env := Opts{Env: []string{"DEBIAN_FRONTEND=noninteractive"}}
	if err := Run(ctx, env, log, "apt-get", "update"); err != nil {
		return err
	}
	return Run(ctx, env, log, "apt-get", append([]string{"install", "-y", "--no-install-recommends"}, pkgs...)...)
}

// HasCommand reports whether an executable is on the agent's PATH.
func HasCommand(name string) bool {
	_, err := exec.LookPath(name)
	return err == nil
}

var ErrNotInstalled = errors.New("not installed")
