// Package firewall manages ufw. Enabling always allows SSH and the panel
// port first, so the panel can never lock its owner out.
package firewall

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"regexp"
	"strconv"
	"strings"

	"t11n/panel/internal/sysx"
	"t11n/panel/internal/validate"
)

type Rule struct {
	Num    int    `json:"num"`
	To     string `json:"to"`
	Action string `json:"action"`
	From   string `json:"from"`
	V6     bool   `json:"v6"`
}

type Status struct {
	Installed bool   `json:"installed"`
	Active    bool   `json:"active"`
	Incoming  string `json:"incoming"`
	Outgoing  string `json:"outgoing"`
	Rules     []Rule `json:"rules"`
	SSHPorts  []int  `json:"ssh_ports"`
}

var (
	ruleRe   = regexp.MustCompile(`^\[\s*(\d+)\]\s+(.+?)\s{2,}((?:ALLOW|DENY|REJECT|LIMIT)(?: (?:IN|OUT|FWD))?)\s+(.+?)\s*$`)
	policyRe = regexp.MustCompile(`Default: (\w+) \(incoming\), (\w+) \(outgoing\)`)
	portRe   = regexp.MustCompile(`^[0-9]{1,5}(:[0-9]{1,5})?$`)
)

func Installed() bool { return sysx.IsFile("/usr/sbin/ufw") }

func Get(ctx context.Context) (Status, error) {
	s := Status{Installed: Installed(), SSHPorts: SSHPorts(ctx)}
	if !s.Installed {
		return s, nil
	}
	out, err := sysx.Output(ctx, sysx.Opts{}, "ufw", "status", "verbose")
	if err != nil {
		return s, err
	}
	s.Active = strings.Contains(string(out), "Status: active")
	if m := policyRe.FindStringSubmatch(string(out)); m != nil {
		s.Incoming, s.Outgoing = m[1], m[2]
	}
	if !s.Active {
		return s, nil
	}
	out, err = sysx.Output(ctx, sysx.Opts{}, "ufw", "status", "numbered")
	if err != nil {
		return s, err
	}
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	for sc.Scan() {
		m := ruleRe.FindStringSubmatch(sc.Text())
		if m == nil {
			continue
		}
		n, _ := strconv.Atoi(m[1])
		r := Rule{Num: n, To: m[2], Action: m[3], From: m[4]}
		if strings.Contains(r.To, "(v6)") {
			r.V6 = true
			r.To = strings.TrimSpace(strings.ReplaceAll(r.To, "(v6)", ""))
			r.From = strings.TrimSpace(strings.ReplaceAll(r.From, "(v6)", ""))
		}
		s.Rules = append(s.Rules, r)
	}
	return s, nil
}

// SSHPorts reads the effective sshd ports (defaults to 22).
func SSHPorts(ctx context.Context) []int {
	var ports []int
	if out, err := sysx.Output(ctx, sysx.Opts{}, "sshd", "-T"); err == nil {
		for _, l := range strings.Split(string(out), "\n") {
			if v, ok := strings.CutPrefix(l, "port "); ok {
				if p, err := strconv.Atoi(strings.TrimSpace(v)); err == nil {
					ports = append(ports, p)
				}
			}
		}
	}
	if len(ports) == 0 {
		ports = []int{22}
	}
	return ports
}

func Install(ctx context.Context, log sysx.LogFunc) error {
	return sysx.AptInstall(ctx, log, "ufw")
}

// Enable allows SSH + panel (+ extra) before turning ufw on.
func Enable(ctx context.Context, panelPort int, extra []int) error {
	if !Installed() {
		return errors.New("ufw is not installed")
	}
	ports := append(SSHPorts(ctx), panelPort)
	ports = append(ports, extra...)
	for _, p := range ports {
		if validate.Port(p) != nil {
			continue
		}
		if _, err := sysx.Output(ctx, sysx.Opts{}, "ufw", "allow", strconv.Itoa(p)+"/tcp"); err != nil {
			return err
		}
	}
	_, err := sysx.Output(ctx, sysx.Opts{}, "ufw", "--force", "enable")
	return err
}

func Disable(ctx context.Context) error {
	_, err := sysx.Output(ctx, sysx.Opts{}, "ufw", "disable")
	return err
}

type AddReq struct {
	Action string `json:"action"` // allow | deny | limit
	Port   string `json:"port"`   // "80" or "6000:6010"
	Proto  string `json:"proto"`  // tcp | udp | any
	From   string `json:"from"`   // "" = anywhere
	Note   string `json:"note"`
}

func Add(ctx context.Context, r AddReq) error {
	switch r.Action {
	case "allow", "deny", "limit", "reject":
	default:
		return errors.New("invalid action")
	}
	if !portRe.MatchString(r.Port) {
		return errors.New("port must be a number or a range like 6000:6010")
	}
	for _, p := range strings.Split(r.Port, ":") {
		n, _ := strconv.Atoi(p)
		if validate.Port(n) != nil {
			return errors.New("invalid port")
		}
	}
	switch r.Proto {
	case "tcp", "udp":
	case "any", "":
		if strings.Contains(r.Port, ":") {
			return errors.New("a port range needs tcp or udp")
		}
		r.Proto = ""
	default:
		return errors.New("invalid protocol")
	}
	args := []string{r.Action}
	if r.From != "" {
		if err := validate.IPOrCIDR(r.From); err != nil {
			return err
		}
		args = append(args, "from", r.From, "to", "any", "port", r.Port)
		if r.Proto != "" {
			args = append(args, "proto", r.Proto)
		}
	} else if r.Proto != "" {
		args = append(args, r.Port+"/"+r.Proto)
	} else {
		args = append(args, r.Port)
	}
	if r.Note != "" {
		if err := validate.Line(r.Note, 60); err != nil || strings.ContainsAny(r.Note, `'"\`) {
			return errors.New("invalid note")
		}
		args = append(args, "comment", r.Note)
	}
	_, err := sysx.Output(ctx, sysx.Opts{}, "ufw", args...)
	return err
}

// Delete removes rule n, refusing rules that keep SSH or the panel reachable.
func Delete(ctx context.Context, n int, panelPort int) error {
	st, err := Get(ctx)
	if err != nil {
		return err
	}
	for _, r := range st.Rules {
		if r.Num != n {
			continue
		}
		port := strings.Split(r.To, "/")[0]
		for _, p := range append(st.SSHPorts, panelPort) {
			if port == strconv.Itoa(p) && strings.HasPrefix(r.Action, "ALLOW") && strings.HasPrefix(r.From, "Anywhere") {
				return fmt.Errorf("rule %d keeps SSH/panel reachable and cannot be deleted here", n)
			}
		}
		_, err := sysx.Output(ctx, sysx.Opts{}, "ufw", "--force", "delete", strconv.Itoa(n))
		return err
	}
	return errors.New("rule not found")
}

// Open allows ports ("80", "40000:40100") if ufw is active; otherwise nothing.
func Open(ctx context.Context, ports ...string) {
	if !Installed() {
		return
	}
	if out, _ := sysx.Output(ctx, sysx.Opts{}, "ufw", "status"); !strings.Contains(string(out), "Status: active") {
		return
	}
	for _, p := range ports {
		sysx.Output(ctx, sysx.Opts{}, "ufw", "allow", p+"/tcp")
	}
}

// Close removes allow rules added by Open.
func Close(ctx context.Context, ports ...string) {
	if !Installed() {
		return
	}
	for _, p := range ports {
		sysx.Output(ctx, sysx.Opts{}, "ufw", "delete", "allow", p+"/tcp")
	}
}

// Uninstall turns ufw off and removes it.
func Uninstall(ctx context.Context, log sysx.LogFunc) error {
	sysx.Output(ctx, sysx.Opts{}, "ufw", "--force", "disable")
	return sysx.AptPurge(ctx, log, "ufw")
}
