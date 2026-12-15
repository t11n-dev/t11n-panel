// Package pma installs phpMyAdmin from the official release (checksum
// verified) and serves it on its own HTTPS port through the installed web
// server, with a dedicated PHP-FPM pool running as the "pma" user.
package pma

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"errors"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"t11n/panel/internal/auth"
	"t11n/panel/internal/sites"
	"t11n/panel/internal/sysx"
)

const (
	Dir     = "/opt/t11n/phpmyadmin"
	tmpDir  = "/var/lib/t11n-tools/phpmyadmin"
	Port    = 8090
	userPMA = "t11n-pma"
	release = "https://files.phpmyadmin.net/phpMyAdmin/%[1]s/phpMyAdmin-%[1]s-all-languages.tar.gz"
	latest  = "https://www.phpmyadmin.net/home_page/version.txt"
)

type Status struct {
	Installed bool   `json:"installed"`
	Version   string `json:"version"`
	Port      int    `json:"port"`
}

func Installed() bool { return sysx.IsFile(filepath.Join(Dir, "index.php")) }

func Get() Status {
	st := Status{Installed: Installed(), Port: Port}
	if m, _ := filepath.Glob(filepath.Join(Dir, "RELEASE-DATE-*")); len(m) > 0 {
		st.Version = strings.TrimPrefix(filepath.Base(m[0]), "RELEASE-DATE-")
	}
	return st
}

func readURL(ctx context.Context, url string) (string, error) {
	p, err := sysx.Download(ctx, url)
	if err != nil {
		return "", err
	}
	defer os.Remove(p)
	b, err := os.ReadFile(p)
	return string(b), err
}

// Install downloads phpMyAdmin and serves it with the given PHP version.
func Install(ctx context.Context, phpVersion string, log sysx.LogFunc) error {
	if sites.Active() == sites.None {
		return errors.New("install a web server (nginx or Apache) first")
	}
	if !sysx.IsFile("/usr/bin/mariadb") && !sysx.IsFile("/usr/bin/mysql") {
		return errors.New("install MariaDB first")
	}
	v, err := readURL(ctx, latest)
	if err != nil {
		return fmt.Errorf("cannot read the latest phpMyAdmin version: %w", err)
	}
	v = strings.TrimSpace(strings.SplitN(v, "\n", 2)[0])
	if v == "" || strings.ContainsAny(v, "/ \t") {
		return errors.New("unexpected phpMyAdmin version")
	}
	url := fmt.Sprintf(release, v)
	log("▸ Downloading phpMyAdmin " + v)
	tgz, err := sysx.Download(ctx, url)
	if err != nil {
		return err
	}
	defer os.Remove(tgz)
	sum, err := readURL(ctx, url+".sha256")
	if err != nil {
		return err
	}
	f, err := os.Open(tgz)
	if err != nil {
		return err
	}
	h := sha256.New()
	io.Copy(h, f)
	f.Close()
	if want := strings.Fields(sum); len(want) == 0 || want[0] != hex.EncodeToString(h.Sum(nil)) {
		return errors.New("checksum mismatch: download corrupted")
	}
	log("✓ Checksum verified")

	u, err := sysx.EnsureSystemUser(ctx, userPMA, Dir)
	if err != nil {
		return err
	}
	stage := Dir + ".new"
	os.RemoveAll(stage)
	if err := os.MkdirAll(stage, 0o755); err != nil {
		return err
	}
	if err := sysx.Run(ctx, sysx.Opts{}, log, "tar", "-xzf", tgz, "-C", stage, "--strip-components=1", "--no-same-owner"); err != nil {
		return err
	}
	cfg := fmt.Sprintf(`<?php
// Managed by T11N Panel.
$cfg['blowfish_secret'] = '%s';
$cfg['Servers'][1]['auth_type'] = 'cookie';
$cfg['Servers'][1]['host'] = 'localhost';
$cfg['Servers'][1]['AllowNoPassword'] = false;
$cfg['Servers'][1]['AllowRoot'] = false;
$cfg['TempDir'] = '%s';
$cfg['LoginCookieValidity'] = 3600;
$cfg['VersionCheck'] = false;
`, auth.RandomToken(16), tmpDir)
	if err := sysx.WriteFile(filepath.Join(stage, "config.inc.php"), []byte(cfg), 0o640, 0, u.GID); err != nil {
		return err
	}
	os.RemoveAll(filepath.Join(stage, "setup"))
	os.RemoveAll(Dir + ".old")
	os.Rename(Dir, Dir+".old")
	if err := os.Rename(stage, Dir); err != nil {
		return err
	}
	os.RemoveAll(Dir + ".old")
	if err := sysx.MkdirOwned(tmpDir, 0o700, u.UID, u.GID); err != nil {
		return err
	}
	log("▸ Configuring the web server (port " + fmt.Sprint(Port) + ")")
	if err := sites.ApplyTool(ctx, sites.Tool{Name: "phpmyadmin", Port: Port, DocRoot: Dir, PHPVersion: phpVersion, User: userPMA}); err != nil {
		return err
	}
	log(fmt.Sprintf("✓ phpMyAdmin is ready on https://<server>:%d (log in with a database user)", Port))
	return nil
}

func Uninstall(ctx context.Context) error {
	sites.RemoveTool(ctx, "phpmyadmin")
	os.RemoveAll(Dir)
	os.RemoveAll(filepath.Dir(tmpDir))
	return sysx.DeleteUser(ctx, userPMA)
}

// Reapply serves phpMyAdmin through the web server installed now (after
// switching between nginx and Apache).
func Reapply(ctx context.Context) error {
	if !Installed() {
		return nil
	}
	m, _ := filepath.Glob("/etc/php/*/fpm/pool.d/t11n-tool-phpmyadmin.conf")
	if len(m) == 0 {
		return errors.New("phpMyAdmin has no PHP pool: reinstall it")
	}
	v := strings.Split(m[0], string(filepath.Separator))[3]
	return sites.ApplyTool(ctx, sites.Tool{Name: "phpmyadmin", Port: Port, DocRoot: Dir, PHPVersion: v, User: userPMA})
}
