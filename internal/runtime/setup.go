package runtime

import (
	"context"
	"errors"
	"os"
	"path/filepath"

	"t11n/panel/internal/sysx"
)

// Setup installs the version manager behind a runtime the first time it is
// used, so a fresh server starts with nothing but the panel.
func (r *Registry) Setup(ctx context.Context, name string, log LogFunc) error {
	p, err := r.Get(name)
	if err != nil {
		return err
	}
	if p.Info(ctx).Available {
		return nil
	}
	l := sysx.LogFunc(log)
	switch b := p.(type) {
	case *mise:
		log("▸ Installing mise (runtime manager)")
		if err := os.MkdirAll(filepath.Dir(b.bin), 0o755); err != nil {
			return err
		}
		return sysx.RunScript(ctx, l, "https://mise.run", []string{"MISE_INSTALL_PATH=" + b.bin})
	case *uv:
		log("▸ Installing uv (Python manager)")
		if err := os.MkdirAll(b.toolsDir, 0o755); err != nil {
			return err
		}
		return sysx.RunScript(ctx, l, "https://astral.sh/uv/install.sh", []string{"UV_INSTALL_DIR=" + b.toolsDir, "UV_NO_MODIFY_PATH=1"})
	case *rustup:
		log("▸ Installing a C toolchain (needed to build Rust crates)")
		if err := sysx.Ensure(ctx, l, map[string]string{"cc": "build-essential", "pkg-config": "pkg-config"}); err != nil {
			return err
		}
		log("▸ Installing rustup")
		return sysx.RunScript(ctx, l, "https://sh.rustup.rs", b.env, "-y", "--no-modify-path", "--default-toolchain", "none")
	case *aptPHP:
		return b.addRepo(ctx, l)
	}
	return errors.New("this runtime cannot be set up automatically")
}

const suryList = "/etc/apt/sources.list.d/t11n-sury-php.list"

func phpRepoPresent() bool {
	for _, g := range []string{"/etc/apt/sources.list.d/*ondrej*", "/etc/apt/sources.list.d/*sury*"} {
		if m, _ := filepath.Glob(g); len(m) > 0 {
			return true
		}
	}
	return false
}

// addRepo adds Ondřej Surý's PHP repository (all PHP versions side by side).
func (a *aptPHP) addRepo(ctx context.Context, log sysx.LogFunc) error {
	if phpRepoPresent() {
		return nil
	}
	log("▸ Adding the PHP repository (Ondřej Surý)")
	osr, _ := os.ReadFile("/etc/os-release")
	id, codename := osField(string(osr), "ID"), osField(string(osr), "VERSION_CODENAME")
	if id == "ubuntu" {
		before := listSources()
		if err := sysx.Ensure(ctx, log, map[string]string{"add-apt-repository": "software-properties-common"}); err != nil {
			return err
		}
		if err := sysx.Run(ctx, sysx.Opts{Env: []string{"DEBIAN_FRONTEND=noninteractive"}}, log, "add-apt-repository", "-y", "-n", "ppa:ondrej/php"); err != nil {
			return err
		}
		sysx.Track(sysx.Installed{Repos: newSources(before)})
	} else {
		deb, err := sysx.Download(ctx, "https://packages.sury.org/debsuryorg-archive-keyring.deb")
		if err != nil {
			return err
		}
		defer os.Remove(deb)
		if err := sysx.Run(ctx, sysx.Opts{}, log, "dpkg", "-i", deb); err != nil {
			return err
		}
		line := "deb [signed-by=/usr/share/keyrings/debsuryorg-archive-keyring.gpg] https://packages.sury.org/php/ " + codename + " main\n"
		if err := sysx.WriteFile(suryList, []byte(line), 0o644, -1, -1); err != nil {
			return err
		}
		sysx.Track(sysx.Installed{Repos: []string{suryList}, Packages: []string{"debsuryorg-archive-keyring"}})
	}
	return sysx.Apt(ctx, log, "update")
}

func osField(s, key string) string {
	for _, l := range lines([]byte(s)) {
		if len(l) > len(key)+1 && l[:len(key)+1] == key+"=" {
			v := l[len(key)+1:]
			if len(v) >= 2 && v[0] == '"' {
				v = v[1 : len(v)-1]
			}
			return v
		}
	}
	return ""
}

func listSources() map[string]bool {
	m := map[string]bool{}
	ents, _ := os.ReadDir("/etc/apt/sources.list.d")
	for _, e := range ents {
		m[e.Name()] = true
	}
	return m
}

func newSources(before map[string]bool) []string {
	var res []string
	ents, _ := os.ReadDir("/etc/apt/sources.list.d")
	for _, e := range ents {
		if !before[e.Name()] {
			res = append(res, filepath.Join("/etc/apt/sources.list.d", e.Name()))
		}
	}
	return res
}
