// Package services lists and controls systemd services, and kills processes.
package services

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"sort"
	"strings"
	"syscall"

	"t11n/panel/internal/apps"
	"t11n/panel/internal/sysx"
)

type Service struct {
	Name        string `json:"name"`
	Description string `json:"description"`
	Load        string `json:"load"`
	Active      string `json:"active"`
	Sub         string `json:"sub"`
	Enabled     string `json:"enabled"`
}

var unitRe = regexp.MustCompile(`^[A-Za-z0-9@._:-]{1,200}\.service$`)

func List(ctx context.Context) ([]Service, error) {
	out, err := sysx.Output(ctx, sysx.Opts{}, "systemctl", "list-units", "--type=service", "--all", "--no-legend", "--plain", "--no-pager")
	if err != nil {
		return nil, err
	}
	enabled := map[string]string{}
	if eo, err := sysx.Output(ctx, sysx.Opts{}, "systemctl", "list-unit-files", "--type=service", "--no-legend", "--plain", "--no-pager"); err == nil {
		for _, l := range strings.Split(string(eo), "\n") {
			f := strings.Fields(l)
			if len(f) >= 2 {
				enabled[f[0]] = f[1]
			}
		}
	}
	var res []Service
	for _, l := range strings.Split(string(out), "\n") {
		f := strings.Fields(l)
		if len(f) < 4 || !strings.HasSuffix(f[0], ".service") {
			continue
		}
		s := Service{Name: f[0], Load: f[1], Active: f[2], Sub: f[3], Enabled: enabled[f[0]]}
		if len(f) > 4 {
			s.Description = strings.Join(f[4:], " ")
		}
		if s.Load == "not-found" {
			continue
		}
		res = append(res, s)
	}
	sort.Slice(res, func(i, j int) bool { return res[i].Name < res[j].Name })
	return res, nil
}

func Action(ctx context.Context, name, action string) error {
	if !unitRe.MatchString(name) {
		return errors.New("invalid service")
	}
	switch action {
	case "start", "stop", "restart", "reload", "enable", "disable":
	default:
		return fmt.Errorf("unknown action %q", action)
	}
	if (name == "t11n-agent.service" || name == "t11n-panel.service" || name == "ssh.service" || name == "sshd.service") &&
		(action == "stop" || action == "disable") {
		return fmt.Errorf("%s cannot be stopped from the panel", name)
	}
	if action == "enable" || action == "disable" {
		return sysx.Systemctl(ctx, action, "--now", name)
	}
	return sysx.Systemctl(ctx, action, name)
}

func Logs(ctx context.Context, name string, n int) ([]string, error) {
	if !unitRe.MatchString(name) {
		return nil, errors.New("invalid service")
	}
	var lines []string
	err := apps.Logs(ctx, name, n, false, func(l string) { lines = append(lines, l) })
	return lines, err
}

// Kill signals a process. PID 1 and the panel's own processes are refused.
func Kill(pid int, sig string) error {
	if pid <= 1 || pid == os.Getpid() || pid == os.Getppid() {
		return errors.New("refusing to signal this process")
	}
	s := syscall.SIGTERM
	if sig == "KILL" {
		s = syscall.SIGKILL
	}
	if comm, err := os.ReadFile(fmt.Sprintf("/proc/%d/comm", pid)); err == nil && strings.TrimSpace(string(comm)) == "t11n" {
		return errors.New("refusing to signal the panel")
	}
	return syscall.Kill(pid, s)
}
