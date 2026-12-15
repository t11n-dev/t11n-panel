package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

// uv installs prebuilt CPython (python-build-standalone) in seconds.
type uv struct {
	bin      string
	toolsDir string
	env      []string
}

var pythonVersion = regexp.MustCompile(`^3\.[0-9]{1,2}(\.[0-9]{1,2})?$`)

func newUV(p Paths) *uv {
	return &uv{
		bin: filepath.Join(p.ToolsDir, "uv"), toolsDir: p.ToolsDir,
		env: []string{
			"UV_PYTHON_INSTALL_DIR=" + filepath.Join(p.RuntimesDir, "python"),
			"UV_CACHE_DIR=" + filepath.Join(p.RuntimesDir, "uv-cache"),
			"UV_PYTHON_PREFERENCE=only-managed",
			"NO_COLOR=1",
		},
	}
}

func (u *uv) Info(context.Context) Info {
	i := Info{Name: "python", Title: "Python", Backend: "uv", Available: fileExists(u.bin)}
	if !i.Available {
		i.Hint = "uv not found at " + u.bin
	}
	return i
}

type uvEntry struct {
	Version        string  `json:"version"`
	Path           *string `json:"path"`
	Implementation string  `json:"implementation"`
	Variant        string  `json:"variant"`
}

func (u *uv) list(ctx context.Context, args ...string) ([]uvEntry, error) {
	args = append([]string{"python", "list", "--output-format", "json"}, args...)
	out, err := output(ctx, u.env, u.bin, args...)
	if err != nil {
		return nil, err
	}
	var es []uvEntry
	return es, json.Unmarshal(out, &es)
}

func (u *uv) ListRemote(ctx context.Context) ([]string, error) {
	es, err := u.list(ctx, "--all-versions", "--only-downloads")
	if err != nil {
		return nil, err
	}
	seen := map[string]bool{}
	var vs []string
	for _, e := range es {
		if e.Implementation != "cpython" || (e.Variant != "" && e.Variant != "default") || seen[e.Version] || !pythonVersion.MatchString(e.Version) {
			continue
		}
		seen[e.Version] = true
		vs = append(vs, e.Version)
	}
	return limit(vs, 300), nil
}

func (u *uv) ListInstalled(ctx context.Context) ([]Version, error) {
	es, err := u.list(ctx, "--only-installed")
	if err != nil {
		return nil, err
	}
	var vs []Version
	for _, e := range es {
		v := Version{Version: e.Version}
		if e.Path != nil {
			v.Path = *e.Path
		}
		vs = append(vs, v)
	}
	return vs, nil
}

func (u *uv) Install(ctx context.Context, v string, log LogFunc) error {
	if err := checkVersion(pythonVersion, v); err != nil {
		return err
	}
	return run(ctx, u.env, log, u.bin, "python", "install", v)
}

func (u *uv) Uninstall(ctx context.Context, v string, log LogFunc) error {
	if err := checkVersion(pythonVersion, v); err != nil {
		return err
	}
	return run(ctx, u.env, log, u.bin, "python", "uninstall", v)
}

func (u *uv) Env(ctx context.Context, v string) (RunEnv, error) {
	vs, err := u.ListInstalled(ctx)
	if err != nil {
		return RunEnv{}, err
	}
	for _, iv := range vs {
		if iv.Path != "" && (iv.Version == v || strings.HasPrefix(iv.Version, v+".")) {
			return RunEnv{Path: []string{filepath.Dir(iv.Path), u.toolsDir}}, nil
		}
	}
	return RunEnv{}, fmt.Errorf("Python %s is not installed", v)
}
