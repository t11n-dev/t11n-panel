// Package runtime installs and lists language runtimes. It runs inside the
// root agent only. Every backend installs under cfg.RuntimesDir and never
// changes the system PATH, so the OS's own python/php stay untouched.
package runtime

import (
	"context"
	"fmt"
	"regexp"
	"sync"
)

type Info struct {
	Name      string `json:"name"`
	Title     string `json:"title"`
	Backend   string `json:"backend"`
	Available bool   `json:"available"`      // backend installed and usable
	Setup     bool   `json:"setup"`          // backend can be installed on demand
	Hint      string `json:"hint,omitempty"` // why it is unavailable
}

type Version struct {
	Version string `json:"version"`
	Path    string `json:"path,omitempty"`
}

// LogFunc receives one line of installer output.
type LogFunc func(line string)

type Provider interface {
	Info(ctx context.Context) Info
	ListRemote(ctx context.Context) ([]string, error)
	ListInstalled(ctx context.Context) ([]Version, error)
	Install(ctx context.Context, version string, log LogFunc) error
	Uninstall(ctx context.Context, version string, log LogFunc) error
	// Env returns the PATH entries and variables that select this version
	// for an app or a build.
	Env(ctx context.Context, version string) (RunEnv, error)
}

// RunEnv selects a runtime version for a process.
type RunEnv struct {
	Path []string `json:"path"`
	Vars []string `json:"vars,omitempty"`
}

// Env resolves a runtime version. name "" or "none" means no runtime.
func (r *Registry) Env(ctx context.Context, name, version string) (RunEnv, error) {
	if name == "" || name == "none" {
		return RunEnv{}, nil
	}
	p, err := r.Get(name)
	if err != nil {
		return RunEnv{}, err
	}
	return p.Env(ctx, version)
}

// Names lists provider names in display order.
func (r *Registry) Names() []string { return append([]string(nil), r.order...) }

// Registry holds providers in display order. Install/Uninstall on the same
// provider are serialized (apt and rustup take global locks).
type Registry struct {
	order     []string
	providers map[string]Provider
	locks     map[string]*sync.Mutex
}

type Paths struct {
	ToolsDir    string
	RuntimesDir string
}

func NewRegistry(p Paths) *Registry {
	r := &Registry{providers: map[string]Provider{}, locks: map[string]*sync.Mutex{}}
	r.add("node", newMise(p, "node", "Node.js"))
	r.add("python", newUV(p))
	r.add("go", newMise(p, "go", "Go"))
	r.add("rust", newRustup(p))
	r.add("php", newAptPHP(p))
	r.add("bun", newMise(p, "bun", "Bun"))
	r.add("deno", newMise(p, "deno", "Deno"))
	return r
}

func (r *Registry) add(name string, p Provider) {
	r.order = append(r.order, name)
	r.providers[name] = p
	r.locks[name] = &sync.Mutex{}
}

func (r *Registry) Get(name string) (Provider, error) {
	p, ok := r.providers[name]
	if !ok {
		return nil, fmt.Errorf("unknown runtime %q", name)
	}
	return p, nil
}

// Lock serializes mutating operations per provider.
func (r *Registry) Lock(name string) func() {
	m := r.locks[name]
	m.Lock()
	return m.Unlock
}

func (r *Registry) Infos(ctx context.Context) []Info {
	out := make([]Info, 0, len(r.order))
	for _, n := range r.order {
		i := r.providers[n].Info(ctx)
		i.Setup = !i.Available && fileExists("/usr/bin/apt-get")
		out = append(out, i)
	}
	return out
}

// genericVersion: must not start with '-' so it can never be read as a flag.
var genericVersion = regexp.MustCompile(`^[0-9A-Za-z][0-9A-Za-z.+_-]{0,63}$`)

func checkVersion(re *regexp.Regexp, v string) error {
	if !re.MatchString(v) {
		return fmt.Errorf("invalid version %q", v)
	}
	return nil
}
