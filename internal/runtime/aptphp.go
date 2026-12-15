package runtime

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

// aptPHP installs side-by-side php<X.Y>-fpm packages from the Ondřej Surý
// repository (ppa:ondrej/php on Ubuntu, packages.sury.org on Debian), which
// install.sh adds. Each version ships its own FPM service and extensions.
type aptPHP struct{ shims string }

var phpVersion = regexp.MustCompile(`^[5-9]\.[0-9]$`)

// phpExtensions is the default set installed with every version.
var phpExtensions = []string{"cli", "common", "fpm", "opcache", "mysql", "pgsql", "sqlite3",
	"curl", "mbstring", "xml", "zip", "intl", "gd", "bcmath", "readline"}

var aptEnv = []string{"DEBIAN_FRONTEND=noninteractive", "LC_ALL=C"}

func newAptPHP(p Paths) *aptPHP { return &aptPHP{shims: filepath.Join(p.RuntimesDir, "php-shims")} }

func (a *aptPHP) Info(context.Context) Info {
	i := Info{Name: "php", Title: "PHP", Backend: "apt (sury)", Available: fileExists("/usr/bin/apt-get") && fileExists("/usr/bin/dpkg-query")}
	if !i.Available {
		i.Hint = "requires Debian/Ubuntu (apt-get)"
	}
	return i
}

var phpFpmPkg = regexp.MustCompile(`^php([5-9]\.[0-9])-fpm\b`)

func (a *aptPHP) ListRemote(ctx context.Context) ([]string, error) {
	out, err := output(ctx, aptEnv, "/usr/bin/apt-cache", "search", "--names-only", `^php[0-9]\.[0-9]-fpm$`)
	if err != nil {
		return nil, err
	}
	var vs []string
	for _, l := range lines(out) {
		if m := phpFpmPkg.FindStringSubmatch(l); m != nil {
			vs = append(vs, m[1])
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(vs)))
	return vs, nil
}

// installedPackages returns installed package names matching a dpkg glob.
func installedPackages(ctx context.Context, glob string) ([]string, error) {
	out, err := output(ctx, aptEnv, "/usr/bin/dpkg-query", "-W", "-f", "${Package}\t${db:Status-Abbrev}\n", glob)
	if err != nil {
		// dpkg-query exits 1 when nothing matches.
		if strings.Contains(err.Error(), "no packages found") {
			return nil, nil
		}
		return nil, err
	}
	var pkgs []string
	for _, l := range lines(out) {
		name, status, _ := strings.Cut(l, "\t")
		if strings.HasPrefix(status, "ii") {
			pkgs = append(pkgs, name)
		}
	}
	return pkgs, nil
}

func (a *aptPHP) ListInstalled(ctx context.Context) ([]Version, error) {
	pkgs, err := installedPackages(ctx, "php*-fpm")
	if err != nil {
		return nil, err
	}
	var vs []Version
	for _, p := range pkgs {
		if m := phpFpmPkg.FindStringSubmatch(p); m != nil {
			vs = append(vs, Version{Version: m[1], Path: "/usr/bin/php" + m[1]})
		}
	}
	return vs, nil
}

func (a *aptPHP) Install(ctx context.Context, v string, log LogFunc) error {
	if err := checkVersion(phpVersion, v); err != nil {
		return err
	}
	if err := run(ctx, aptEnv, log, "/usr/bin/apt-get", "update"); err != nil {
		return err
	}
	args := []string{"install", "-y", "--no-install-recommends"}
	for _, ext := range phpExtensions {
		args = append(args, "php"+v+"-"+ext)
	}
	return run(ctx, aptEnv, log, "/usr/bin/apt-get", args...)
}

func (a *aptPHP) Uninstall(ctx context.Context, v string, log LogFunc) error {
	if err := checkVersion(phpVersion, v); err != nil {
		return err
	}
	pkgs, err := installedPackages(ctx, "php"+v+"-*")
	if err != nil {
		return err
	}
	if len(pkgs) == 0 {
		return nil
	}
	return run(ctx, aptEnv, log, "/usr/bin/apt-get", append([]string{"purge", "-y"}, pkgs...)...)
}

// Env exposes "php" (and phpize/php-config when present) for the chosen
// version through a small shim directory, so composer & co pick it up.
func (a *aptPHP) Env(ctx context.Context, v string) (RunEnv, error) {
	if err := checkVersion(phpVersion, v); err != nil {
		return RunEnv{}, err
	}
	if !fileExists("/usr/bin/php" + v) {
		return RunEnv{}, fmt.Errorf("PHP %s is not installed", v)
	}
	dir := filepath.Join(a.shims, v)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return RunEnv{}, err
	}
	for _, b := range []string{"php", "phpize", "php-config"} {
		target := "/usr/bin/" + b + v
		link := filepath.Join(dir, b)
		if fileExists(target) {
			if cur, err := os.Readlink(link); err != nil || cur != target {
				os.Remove(link)
				if err := os.Symlink(target, link); err != nil {
					return RunEnv{}, err
				}
			}
		}
	}
	return RunEnv{Path: []string{dir}}, nil
}
