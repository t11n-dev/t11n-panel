// Package docker drives the docker CLI (no SDK: smaller binary, and the CLI
// is the stable interface). Containers, images and compose projects.
package docker

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"t11n/panel/internal/sysx"
	"t11n/panel/internal/validate"
)

const ComposeRoot = "/srv/compose"

var (
	idRe    = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9_.-]{0,127}$`)
	imageRe = regexp.MustCompile(`^[a-z0-9][a-z0-9._/:@-]{0,254}$`)
	pathRe  = regexp.MustCompile(`^/[A-Za-z0-9._/@-]{0,250}$`)
)

func Installed() bool { return sysx.HasCommand("docker") }

type Status struct {
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Version   string `json:"version"`
	Compose   string `json:"compose"`
}

func GetStatus(ctx context.Context) Status {
	s := Status{Installed: Installed()}
	if !s.Installed {
		return s
	}
	s.Running = sysx.Systemctl(ctx, "is-active", "--quiet", "docker") == nil
	if b, err := sysx.Output(ctx, sysx.Opts{}, "docker", "version", "--format", "{{.Server.Version}}"); err == nil {
		s.Version = strings.TrimSpace(string(b))
	}
	if b, err := sysx.Output(ctx, sysx.Opts{}, "docker", "compose", "version", "--short"); err == nil {
		s.Compose = strings.TrimSpace(string(b))
	}
	return s
}

var dockerPkgs = []string{"docker-ce", "docker-ce-cli", "containerd.io", "docker-buildx-plugin", "docker-compose-plugin", "docker-ce-rootless-extras"}

// Install uses Docker's official convenience script (docker-ce + compose plugin).
func Install(ctx context.Context, log sysx.LogFunc) error {
	before := sysx.InstalledPackages(ctx)
	if err := sysx.RunScript(ctx, log, "https://get.docker.com", nil); err != nil {
		return err
	}
	sysx.TrackNew(ctx, before)
	sysx.Track(sysx.Installed{Repos: []string{"/etc/apt/sources.list.d/docker.list", "/etc/apt/sources.list.d/docker.sources", "/etc/apt/keyrings/docker.asc", "/etc/apt/keyrings/docker.gpg"}})
	return sysx.Systemctl(ctx, "enable", "--now", "docker")
}

// Uninstall removes Docker Engine. Images, containers and volumes in
// /var/lib/docker are deleted too.
func Uninstall(ctx context.Context, log sysx.LogFunc) error {
	sysx.Systemctl(ctx, "disable", "--now", "docker", "docker.socket", "containerd")
	if err := sysx.AptPurge(ctx, log, dockerPkgs...); err != nil {
		return err
	}
	for _, p := range []string{"/var/lib/docker", "/var/lib/containerd", "/etc/apt/sources.list.d/docker.list", "/etc/apt/sources.list.d/docker.sources", "/etc/apt/keyrings/docker.asc", "/etc/apt/keyrings/docker.gpg"} {
		os.RemoveAll(p)
	}
	return nil
}

func jsonLines[T any](out []byte) []T {
	var res []T
	sc := bufio.NewScanner(strings.NewReader(string(out)))
	sc.Buffer(make([]byte, 64*1024), 4<<20)
	for sc.Scan() {
		var v T
		if json.Unmarshal(sc.Bytes(), &v) == nil {
			res = append(res, v)
		}
	}
	return res
}

type Container struct {
	ID      string `json:"ID"`
	Names   string `json:"Names"`
	Image   string `json:"Image"`
	State   string `json:"State"`
	Status  string `json:"Status"`
	Ports   string `json:"Ports"`
	Created string `json:"CreatedAt"`
	Labels  string `json:"Labels"`
	CPU     string `json:"cpu,omitempty"`
	Mem     string `json:"mem,omitempty"`
	Compose string `json:"compose,omitempty"`
}

func Containers(ctx context.Context) ([]Container, error) {
	out, err := sysx.Output(ctx, sysx.Opts{}, "docker", "ps", "-a", "--no-trunc", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	cs := jsonLines[Container](out)
	type stat struct{ ID, CPUPerc, MemUsage string }
	if sout, err := sysx.Output(ctx, sysx.Opts{}, "docker", "stats", "--no-stream", "--no-trunc", "--format", "{{json .}}"); err == nil {
		byID := map[string]stat{}
		for _, s := range jsonLines[stat](sout) {
			byID[s.ID] = s
		}
		for i := range cs {
			if s, ok := byID[cs[i].ID]; ok {
				cs[i].CPU, cs[i].Mem = s.CPUPerc, s.MemUsage
			}
		}
	}
	for i := range cs {
		for _, l := range strings.Split(cs[i].Labels, ",") {
			if v, ok := strings.CutPrefix(l, "com.docker.compose.project="); ok {
				cs[i].Compose = v
			}
		}
		cs[i].Labels = ""
		cs[i].ID = cs[i].ID[:min(12, len(cs[i].ID))]
	}
	return cs, nil
}

func ContainerAction(ctx context.Context, id, action string) error {
	if !idRe.MatchString(id) {
		return errors.New("invalid container")
	}
	switch action {
	case "start", "stop", "restart", "pause", "unpause":
		_, err := sysx.Output(ctx, sysx.Opts{}, "docker", action, id)
		return err
	case "remove":
		_, err := sysx.Output(ctx, sysx.Opts{}, "docker", "rm", "-f", id)
		return err
	}
	return fmt.Errorf("unknown action %q", action)
}

func Logs(ctx context.Context, id string, n int, follow bool, log sysx.LogFunc) error {
	if !idRe.MatchString(id) {
		return errors.New("invalid container")
	}
	if n <= 0 || n > 5000 {
		n = 300
	}
	args := []string{"logs", "--tail", strconv.Itoa(n), "--timestamps"}
	if follow {
		args = append(args, "-f")
	}
	args = append(args, id)
	err := sysx.Run(ctx, sysx.Opts{}, func(l string) {
		if !strings.HasPrefix(l, "$ docker") {
			log(l)
		}
	}, "docker", args...)
	if follow && ctx.Err() != nil {
		return nil
	}
	return err
}

type PortMap struct {
	Host      int    `json:"host"`
	Container int    `json:"container"`
	Proto     string `json:"proto"`
	Public    bool   `json:"public"` // false = bind 127.0.0.1 only
}

type Volume struct {
	Host      string `json:"host"`
	Container string `json:"container"`
}

type RunSpec struct {
	Name    string    `json:"name"`
	Image   string    `json:"image"`
	Ports   []PortMap `json:"ports"`
	Env     []string  `json:"env"` // KEY=value
	Volumes []Volume  `json:"volumes"`
	Restart string    `json:"restart"` // no | always | unless-stopped | on-failure
	MemMB   int       `json:"memory_mb"`
}

func Run(ctx context.Context, s RunSpec, log sysx.LogFunc) error {
	if err := validate.Name(s.Name); err != nil {
		return err
	}
	if !imageRe.MatchString(s.Image) {
		return errors.New("invalid image")
	}
	args := []string{"run", "-d", "--name", s.Name}
	switch s.Restart {
	case "", "unless-stopped":
		args = append(args, "--restart", "unless-stopped")
	case "no", "always", "on-failure":
		args = append(args, "--restart", s.Restart)
	default:
		return errors.New("invalid restart policy")
	}
	for _, p := range s.Ports {
		if validate.Port(p.Host) != nil || validate.Port(p.Container) != nil {
			return errors.New("invalid port")
		}
		proto := "tcp"
		if p.Proto == "udp" {
			proto = "udp"
		}
		bind := "127.0.0.1:"
		if p.Public {
			bind = ""
		}
		args = append(args, "-p", fmt.Sprintf("%s%d:%d/%s", bind, p.Host, p.Container, proto))
	}
	for _, e := range s.Env {
		k, _, ok := strings.Cut(e, "=")
		if !ok || validate.EnvKey(k) != nil || validate.Line(e, 4096) != nil {
			return fmt.Errorf("invalid env %q", k)
		}
		args = append(args, "-e", e)
	}
	for _, v := range s.Volumes {
		if !pathRe.MatchString(v.Host) || !pathRe.MatchString(v.Container) {
			return errors.New("volumes need absolute paths")
		}
		args = append(args, "-v", v.Host+":"+v.Container)
	}
	if s.MemMB > 0 {
		args = append(args, "--memory", strconv.Itoa(s.MemMB)+"m")
	}
	args = append(args, "--", s.Image)
	if err := sysx.Run(ctx, sysx.Opts{}, log, "docker", "pull", s.Image); err != nil {
		return err
	}
	return sysx.Run(ctx, sysx.Opts{}, log, "docker", args...)
}

type Image struct {
	ID         string `json:"ID"`
	Repository string `json:"Repository"`
	Tag        string `json:"Tag"`
	Size       string `json:"Size"`
	Created    string `json:"CreatedSince"`
}

func Images(ctx context.Context) ([]Image, error) {
	out, err := sysx.Output(ctx, sysx.Opts{}, "docker", "images", "--format", "{{json .}}")
	if err != nil {
		return nil, err
	}
	return jsonLines[Image](out), nil
}

func Pull(ctx context.Context, image string, log sysx.LogFunc) error {
	if !imageRe.MatchString(image) {
		return errors.New("invalid image")
	}
	return sysx.Run(ctx, sysx.Opts{}, log, "docker", "pull", image)
}

func RemoveImage(ctx context.Context, id string) error {
	if !imageRe.MatchString(id) && !idRe.MatchString(id) {
		return errors.New("invalid image")
	}
	_, err := sysx.Output(ctx, sysx.Opts{}, "docker", "rmi", id)
	return err
}

func Prune(ctx context.Context, log sysx.LogFunc) error {
	return sysx.Run(ctx, sysx.Opts{}, log, "docker", "system", "prune", "-f")
}

// --- compose ------------------------------------------------------------

type Project struct {
	Name     string `json:"name"`
	Running  int    `json:"running"`
	Services int    `json:"services"`
	Status   string `json:"status"`
}

func composeFile(name string) string { return filepath.Join(ComposeRoot, name, "compose.yaml") }

func Projects(ctx context.Context) ([]Project, error) {
	ents, err := os.ReadDir(ComposeRoot)
	if err != nil && !os.IsNotExist(err) {
		return nil, err
	}
	type psRow struct {
		Service string `json:"Service"`
		State   string `json:"State"`
	}
	var res []Project
	for _, e := range ents {
		if !e.IsDir() || validate.Name(e.Name()) != nil || !sysx.IsFile(composeFile(e.Name())) {
			continue
		}
		p := Project{Name: e.Name(), Status: "stopped"}
		if out, err := sysx.Output(ctx, sysx.Opts{Dir: filepath.Join(ComposeRoot, e.Name())},
			"docker", "compose", "-p", e.Name(), "ps", "-a", "--format", "json"); err == nil {
			rs := jsonLines[psRow](out)
			if len(rs) == 0 { // older compose prints a JSON array
				json.Unmarshal(out, &rs)
			}
			p.Services = len(rs)
			for _, r := range rs {
				if r.State == "running" {
					p.Running++
				}
			}
			if p.Running > 0 {
				p.Status = "running"
				if p.Running < p.Services {
					p.Status = "partial"
				}
			}
		}
		res = append(res, p)
	}
	return res, nil
}

func ReadProject(name string) (string, error) {
	if err := validate.Name(name); err != nil {
		return "", err
	}
	b, err := os.ReadFile(composeFile(name))
	return string(b), err
}

func SaveProject(ctx context.Context, name, content string) error {
	if err := validate.Name(name); err != nil {
		return err
	}
	if len(content) > 512*1024 {
		return errors.New("compose file too large")
	}
	if err := sysx.WriteFile(composeFile(name), []byte(content), 0o640, -1, -1); err != nil {
		return err
	}
	if Installed() {
		if out, err := sysx.Combined(ctx, sysx.Opts{Dir: filepath.Dir(composeFile(name))},
			"docker", "compose", "-p", name, "config", "-q"); err != nil {
			return fmt.Errorf("saved, but compose reports: %s", strings.TrimSpace(string(out)))
		}
	}
	return nil
}

func ProjectAction(ctx context.Context, name, action string, log sysx.LogFunc) error {
	if err := validate.Name(name); err != nil {
		return err
	}
	o := sysx.Opts{Dir: filepath.Join(ComposeRoot, name)}
	base := []string{"compose", "-p", name}
	switch action {
	case "up":
		return sysx.Run(ctx, o, log, "docker", append(base, "up", "-d", "--remove-orphans")...)
	case "down":
		return sysx.Run(ctx, o, log, "docker", append(base, "down")...)
	case "restart":
		return sysx.Run(ctx, o, log, "docker", append(base, "restart")...)
	case "pull":
		if err := sysx.Run(ctx, o, log, "docker", append(base, "pull")...); err != nil {
			return err
		}
		return sysx.Run(ctx, o, log, "docker", append(base, "up", "-d", "--remove-orphans")...)
	}
	return fmt.Errorf("unknown action %q", action)
}

func ProjectLogs(ctx context.Context, name string, n int, log sysx.LogFunc) error {
	if err := validate.Name(name); err != nil {
		return err
	}
	return sysx.Run(ctx, sysx.Opts{Dir: filepath.Join(ComposeRoot, name)}, func(l string) {
		if !strings.HasPrefix(l, "$ docker") {
			log(l)
		}
	}, "docker", "compose", "-p", name, "logs", "--no-color", "--tail", strconv.Itoa(max(50, min(n, 3000))))
}

func DeleteProject(ctx context.Context, name string, log sysx.LogFunc) error {
	if err := validate.Name(name); err != nil {
		return err
	}
	if Installed() {
		sysx.Run(ctx, sysx.Opts{Dir: filepath.Join(ComposeRoot, name)}, log, "docker", "compose", "-p", name, "down", "--remove-orphans")
	}
	return os.RemoveAll(filepath.Join(ComposeRoot, name))
}
