package sysx

import (
	"encoding/json"
	"os"
	"slices"
	"sync"
)

// TrackFile lists what the panel installed on top of the base system:
// packages that were not present before, apt repositories, and paths it
// created. deploy/uninstall.sh reads it to remove exactly those things.
const TrackFile = "/etc/t11n/installed.json"

type Installed struct {
	Packages []string `json:"packages"`
	Repos    []string `json:"repos"`    // files under /etc/apt
	Paths    []string `json:"paths"`    // files and directories
	Services []string `json:"services"` // systemd units the panel wrote
}

var trackMu sync.Mutex

func readTrack() Installed {
	var t Installed
	if b, err := os.ReadFile(TrackFile); err == nil {
		json.Unmarshal(b, &t)
	}
	return t
}

func readTrackLocked() Installed {
	trackMu.Lock()
	defer trackMu.Unlock()
	return readTrack()
}

func writeTrack(t Installed) {
	b, _ := json.MarshalIndent(t, "", "  ")
	WriteFile(TrackFile, append(b, '\n'), 0o600, -1, -1)
}

func merge(a, b []string) []string {
	for _, x := range b {
		if x != "" && !slices.Contains(a, x) {
			a = append(a, x)
		}
	}
	return a
}

func without(a, b []string) []string {
	return slices.DeleteFunc(a, func(x string) bool { return slices.Contains(b, x) })
}

// Track records newly installed things.
func Track(add Installed) {
	trackMu.Lock()
	defer trackMu.Unlock()
	t := readTrack()
	t.Packages = merge(t.Packages, add.Packages)
	t.Repos = merge(t.Repos, add.Repos)
	t.Paths = merge(t.Paths, add.Paths)
	t.Services = merge(t.Services, add.Services)
	writeTrack(t)
}

// Untrack forgets things that were removed again.
func Untrack(rm Installed) {
	trackMu.Lock()
	defer trackMu.Unlock()
	t := readTrack()
	t.Packages = without(t.Packages, rm.Packages)
	t.Repos = without(t.Repos, rm.Repos)
	t.Paths = without(t.Paths, rm.Paths)
	t.Services = without(t.Services, rm.Services)
	writeTrack(t)
}
