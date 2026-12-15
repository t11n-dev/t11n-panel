// Package selfupdate replaces /usr/local/bin/t11n with a GitHub release
// after verifying its SHA-256, then restarts both services.
package selfupdate

import (
	"archive/tar"
	"bufio"
	"compress/gzip"
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"time"

	"t11n/panel/internal/sysx"
)

const (
	Repo   = "t11n-dev/t11n-panel"
	binary = "/usr/local/bin/t11n"
)

type Release struct {
	Tag       string    `json:"tag"`
	Name      string    `json:"name"`
	Notes     string    `json:"notes"`
	Published time.Time `json:"published"`
	URL       string    `json:"url"`
}

type ghRelease struct {
	TagName     string    `json:"tag_name"`
	Name        string    `json:"name"`
	Body        string    `json:"body"`
	PublishedAt time.Time `json:"published_at"`
	HTMLURL     string    `json:"html_url"`
	Assets      []struct {
		Name string `json:"name"`
		URL  string `json:"browser_download_url"`
	} `json:"assets"`
}

var httpClient = &http.Client{Timeout: 5 * time.Minute}

func get(ctx context.Context, url string) (*http.Response, error) {
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, url, nil)
	if err != nil {
		return nil, err
	}
	req.Header.Set("User-Agent", "t11n-panel")
	req.Header.Set("Accept", "application/vnd.github+json")
	res, err := httpClient.Do(req)
	if err != nil {
		return nil, err
	}
	if res.StatusCode != http.StatusOK {
		res.Body.Close()
		return nil, fmt.Errorf("GET %s: %s", url, res.Status)
	}
	return res, nil
}

func latest(ctx context.Context) (ghRelease, error) {
	var r ghRelease
	res, err := get(ctx, "https://api.github.com/repos/"+Repo+"/releases/latest")
	if err != nil {
		return r, err
	}
	defer res.Body.Close()
	return r, json.NewDecoder(io.LimitReader(res.Body, 4<<20)).Decode(&r)
}

func Latest(ctx context.Context) (Release, error) {
	r, err := latest(ctx)
	return Release{Tag: r.TagName, Name: r.Name, Notes: r.Body, Published: r.PublishedAt, URL: r.HTMLURL}, err
}

// Update installs the latest release. It returns before the restart, which
// systemd performs a few seconds later.
func Update(ctx context.Context, current string, log sysx.LogFunc) error {
	r, err := latest(ctx)
	if err != nil {
		return err
	}
	if r.TagName == current {
		log("Already on " + current)
		return nil
	}
	asset := fmt.Sprintf("t11n-linux-%s.tar.gz", runtime.GOARCH)
	var tarURL, sumsURL string
	for _, a := range r.Assets {
		switch a.Name {
		case asset:
			tarURL = a.URL
		case "SHA256SUMS":
			sumsURL = a.URL
		}
	}
	if tarURL == "" || sumsURL == "" {
		return fmt.Errorf("release %s has no %s", r.TagName, asset)
	}

	log("▸ Downloading " + r.TagName + " (" + asset + ")")
	want, err := expectedSum(ctx, sumsURL, asset)
	if err != nil {
		return err
	}
	res, err := get(ctx, tarURL)
	if err != nil {
		return err
	}
	defer res.Body.Close()
	tmp, err := os.CreateTemp(filepath.Dir(binary), ".t11n-download-*")
	if err != nil {
		return err
	}
	defer os.Remove(tmp.Name())
	h := sha256.New()
	if _, err := io.Copy(io.MultiWriter(tmp, h), io.LimitReader(res.Body, 200<<20)); err != nil {
		tmp.Close()
		return err
	}
	tmp.Close()
	if got := hex.EncodeToString(h.Sum(nil)); got != want {
		return fmt.Errorf("checksum mismatch: got %s want %s", got, want)
	}
	log("✓ Checksum verified")

	newBin := binary + ".new"
	if err := extract(tmp.Name(), newBin); err != nil {
		return err
	}
	if out, err := sysx.Output(ctx, sysx.Opts{}, newBin, "version"); err != nil {
		os.Remove(newBin)
		return fmt.Errorf("new binary does not run: %w", err)
	} else {
		log("▸ New binary reports " + strings.TrimSpace(string(out)))
	}
	os.Rename(binary, binary+".old")
	if err := os.Rename(newBin, binary); err != nil {
		os.Rename(binary+".old", binary)
		return err
	}
	log("▸ Restarting t11n in 3 seconds")
	// A transient unit outlives the agent restart it triggers.
	unit := fmt.Sprintf("t11n-restart-%d", time.Now().Unix())
	if _, err := sysx.Output(ctx, sysx.Opts{}, "systemd-run", "--unit", unit, "--on-active=3", "--timer-property=AccuracySec=100ms",
		"/bin/systemctl", "restart", "t11n-agent.service", "t11n-panel.service"); err != nil {
		return err
	}
	log("✓ Updated to " + r.TagName)
	return nil
}

func expectedSum(ctx context.Context, url, asset string) (string, error) {
	res, err := get(ctx, url)
	if err != nil {
		return "", err
	}
	defer res.Body.Close()
	sc := bufio.NewScanner(io.LimitReader(res.Body, 1<<20))
	for sc.Scan() {
		f := strings.Fields(sc.Text())
		if len(f) == 2 && strings.TrimPrefix(f[1], "*") == asset {
			return f[0], nil
		}
	}
	return "", errors.New("checksum not found")
}

func extract(tgz, dest string) error {
	f, err := os.Open(tgz)
	if err != nil {
		return err
	}
	defer f.Close()
	gz, err := gzip.NewReader(f)
	if err != nil {
		return err
	}
	tr := tar.NewReader(gz)
	for {
		h, err := tr.Next()
		if err == io.EOF {
			return errors.New("t11n binary not found in archive")
		}
		if err != nil {
			return err
		}
		if filepath.Base(h.Name) != "t11n" || h.Typeflag != tar.TypeReg {
			continue
		}
		out, err := os.OpenFile(dest, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o755)
		if err != nil {
			return err
		}
		if _, err := io.Copy(out, io.LimitReader(tr, 200<<20)); err != nil {
			out.Close()
			return err
		}
		return out.Close()
	}
}
