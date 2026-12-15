package runtime

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
)

// mise installs prebuilt binaries for node, go, bun, deno, java, …
// It is NOT used for PHP: mise compiles PHP from source (slow, fragile).
type mise struct {
	tool, title string
	bin         string
	home        string
	env         []string
}

func newMise(p Paths, tool, title string) *mise {
	home := filepath.Join(p.RuntimesDir, "mise")
	return &mise{
		tool: tool, title: title, home: home,
		bin: filepath.Join(p.ToolsDir, "mise"),
		env: []string{
			"MISE_DATA_DIR=" + home,
			"MISE_CACHE_DIR=" + filepath.Join(home, "cache"),
			"MISE_CONFIG_DIR=" + filepath.Join(home, "config"),
			"MISE_STATE_DIR=" + filepath.Join(home, "state"),
			"MISE_YES=1",
			"MISE_COLOR=0",
		},
	}
}

func (m *mise) Info(context.Context) Info {
	i := Info{Name: m.tool, Title: m.title, Backend: "mise", Available: fileExists(m.bin)}
	if !i.Available {
		i.Hint = "mise not found at " + m.bin
	}
	return i
}

func (m *mise) ListRemote(ctx context.Context) ([]string, error) {
	out, err := output(ctx, m.env, m.bin, "ls-remote", m.tool)
	if err != nil {
		return nil, err
	}
	// Stable releases only (no alpha/rc/nightly); a pre-release can still be typed by hand.
	var vs []string
	for _, v := range lines(out) {
		if stableVersion.MatchString(v) {
			vs = append(vs, v)
		}
	}
	return limit(reverse(vs), 300), nil
}

var stableVersion = regexp.MustCompile(`^[0-9]+(\.[0-9]+)*$`)

func (m *mise) ListInstalled(ctx context.Context) ([]Version, error) {
	out, err := output(ctx, m.env, m.bin, "ls", "--installed", "--json", m.tool)
	if err != nil {
		return nil, err
	}
	var raw []struct {
		Version     string `json:"version"`
		InstallPath string `json:"install_path"`
	}
	if err := json.Unmarshal(out, &raw); err != nil {
		return nil, err
	}
	vs := make([]Version, 0, len(raw))
	for _, r := range raw {
		vs = append(vs, Version{Version: r.Version, Path: r.InstallPath})
	}
	return vs, nil
}

func (m *mise) Install(ctx context.Context, v string, log LogFunc) error {
	if err := checkVersion(genericVersion, v); err != nil {
		return err
	}
	return run(ctx, m.env, log, m.bin, "install", m.tool+"@"+v)
}

func (m *mise) Uninstall(ctx context.Context, v string, log LogFunc) error {
	if err := checkVersion(genericVersion, v); err != nil {
		return err
	}
	return run(ctx, m.env, log, m.bin, "uninstall", m.tool+"@"+v)
}

func (m *mise) Env(ctx context.Context, v string) (RunEnv, error) {
	if err := checkVersion(genericVersion, v); err != nil {
		return RunEnv{}, err
	}
	dir := filepath.Join(m.home, "installs", m.tool, v)
	if _, err := os.Stat(dir); err != nil {
		return RunEnv{}, fmt.Errorf("%s %s is not installed", m.title, v)
	}
	if st, err := os.Stat(filepath.Join(dir, "bin")); err == nil && st.IsDir() {
		return RunEnv{Path: []string{filepath.Join(dir, "bin")}}, nil
	}
	return RunEnv{Path: []string{dir}}, nil
}
