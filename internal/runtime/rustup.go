package runtime

import (
	"context"
	"path/filepath"
	"regexp"
	"strings"
)

// rustup is the official Rust toolchain manager.
type rustup struct {
	bin string
	env []string
}

var rustVersion = regexp.MustCompile(`^(stable|beta|nightly|1\.[0-9]{1,3}(\.[0-9]{1,3})?)(-[0-9]{4}-[0-9]{2}-[0-9]{2})?$`)

func newRustup(p Paths) *rustup {
	cargo := filepath.Join(p.RuntimesDir, "rust", "cargo")
	return &rustup{
		bin: filepath.Join(cargo, "bin", "rustup"),
		env: []string{
			"RUSTUP_HOME=" + filepath.Join(p.RuntimesDir, "rust", "rustup"),
			"CARGO_HOME=" + cargo,
		},
	}
}

func (r *rustup) Info(context.Context) Info {
	i := Info{Name: "rust", Title: "Rust", Backend: "rustup", Available: fileExists(r.bin)}
	if !i.Available {
		i.Hint = "rustup not found at " + r.bin
	}
	return i
}

// ListRemote: rustup has no "list available" command; channels plus any
// 1.x version (typed by the user) are accepted.
func (r *rustup) ListRemote(context.Context) ([]string, error) {
	return []string{"stable", "beta", "nightly"}, nil
}

func (r *rustup) ListInstalled(ctx context.Context) ([]Version, error) {
	out, err := output(ctx, r.env, r.bin, "toolchain", "list")
	if err != nil {
		return nil, err
	}
	var vs []Version
	for _, l := range lines(out) {
		if strings.HasPrefix(l, "no installed toolchains") {
			continue
		}
		name, _, _ := strings.Cut(l, " ") // "stable-x86_64-unknown-linux-gnu (default)"
		vs = append(vs, Version{Version: name})
	}
	return vs, nil
}

func (r *rustup) Install(ctx context.Context, v string, log LogFunc) error {
	if err := checkVersion(rustVersion, v); err != nil {
		return err
	}
	return run(ctx, r.env, log, r.bin, "toolchain", "install", v, "--profile", "minimal")
}

func (r *rustup) Uninstall(ctx context.Context, v string, log LogFunc) error {
	// Installed names carry a target triple: "stable-x86_64-unknown-linux-gnu".
	if !genericVersion.MatchString(v) {
		return checkVersion(rustVersion, v)
	}
	return run(ctx, r.env, log, r.bin, "toolchain", "uninstall", v)
}
