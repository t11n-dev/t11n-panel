// Package ftp runs Pure-FTPd with virtual users. Each FTP account is bound
// to one website or app: it logs in as that site's/app's system user and is
// locked (chroot) into its folder, so it can never touch anything else.
package ftp

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"sync"

	"t11n/panel/internal/apps"
	"t11n/panel/internal/sites"
	"t11n/panel/internal/sysx"
)

const (
	confDir = "/etc/pure-ftpd/conf"
	pdb     = "/etc/pure-ftpd/pureftpd.pdb"
	passwd  = "/etc/pure-ftpd/pureftpd.passwd"
	certPem = "/etc/ssl/private/pure-ftpd.pem"
)

// Ports used: control 21 and the passive range.
var Ports = []string{"21", "40000:40100"}

var packages = []string{"pure-ftpd"}

type Account struct {
	Name  string `json:"name"`
	Owner string `json:"owner"` // site-<name> or app-<name>
	Dir   string `json:"dir"`
}

var (
	mu     sync.Mutex
	nameRe = regexp.MustCompile(`^[a-z][a-z0-9_.-]{2,31}$`)
	ownRe  = regexp.MustCompile(`^(site|app)-[a-z][a-z0-9-]{0,22}[a-z0-9]$`)
)

func Installed() bool { return sysx.IsFile("/usr/sbin/pure-ftpd") }

func Running(ctx context.Context) bool {
	return sysx.Systemctl(ctx, "is-active", "--quiet", "pure-ftpd") == nil
}

func Install(ctx context.Context, log sysx.LogFunc) error {
	if err := sysx.AptInstall(ctx, log, packages...); err != nil {
		return err
	}
	log("▸ Configuring Pure-FTPd (virtual users, chroot, TLS)")
	opts := map[string]string{
		"ChrootEveryone":     "yes",
		"NoAnonymous":        "yes",
		"PAMAuthentication":  "no",
		"UnixAuthentication": "no",
		"PureDB":             pdb,
		"MinUID":             "100",
		"PassivePortRange":   "40000 40100",
		"TLS":                "1",
		"NoChmod":            "no",
		"Umask":              "133 022",
		"MaxClientsPerIP":    "8",
		"DisplayDotFiles":    "yes",
	}
	if err := os.MkdirAll(confDir, 0o755); err != nil {
		return err
	}
	for k, v := range opts {
		if err := sysx.WriteFile(filepath.Join(confDir, k), []byte(v+"\n"), 0o644, -1, -1); err != nil {
			return err
		}
	}
	os.MkdirAll("/etc/pure-ftpd/auth", 0o755)
	os.Remove("/etc/pure-ftpd/auth/50puredb")
	os.Symlink("../conf/PureDB", "/etc/pure-ftpd/auth/50puredb")
	os.Remove("/etc/pure-ftpd/auth/65unix")
	os.Remove("/etc/pure-ftpd/auth/70pam")
	if !sysx.IsFile(certPem) {
		host, _ := os.Hostname()
		if err := sysx.Run(ctx, sysx.Opts{}, log, "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "3650",
			"-subj", "/CN="+host, "-keyout", certPem, "-out", certPem); err != nil {
			return err
		}
		os.Chmod(certPem, 0o600)
	}
	if !sysx.IsFile(passwd) {
		sysx.WriteFile(passwd, nil, 0o600, -1, -1)
	}
	if err := sysx.Run(ctx, sysx.Opts{}, log, "pure-pw", "mkdb", pdb, "-f", passwd); err != nil {
		return err
	}
	sysx.Systemctl(ctx, "enable", "pure-ftpd")
	return sysx.Systemctl(ctx, "restart", "pure-ftpd")
}

func Uninstall(ctx context.Context, log sysx.LogFunc) error {
	sysx.Systemctl(ctx, "disable", "--now", "pure-ftpd")
	if err := sysx.AptPurge(ctx, log, "pure-ftpd", "pure-ftpd-common"); err != nil {
		return err
	}
	os.RemoveAll("/etc/pure-ftpd")
	os.Remove(certPem)
	return nil
}

// List reads the accounts from the passwd file.
func List() ([]Account, error) {
	f, err := os.Open(passwd)
	if errors.Is(err, os.ErrNotExist) {
		return []Account{}, nil
	}
	if err != nil {
		return nil, err
	}
	defer f.Close()
	res := []Account{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		// name:hash:uid:gid:gecos:home/./:...
		p := strings.Split(sc.Text(), ":")
		if len(p) < 6 {
			continue
		}
		owner := ""
		if u, err := sysx.LookupUserByUID(p[2]); err == nil {
			owner = u
		}
		res = append(res, Account{Name: p[0], Owner: owner, Dir: strings.TrimSuffix(strings.TrimSuffix(p[5], "/./"), "/.")})
	}
	return res, sc.Err()
}

func checkPassword(pw string) error {
	if len(pw) < 8 || len(pw) > 128 || strings.ContainsAny(pw, "\n\r") {
		return errors.New("password must be 8–128 characters")
	}
	return nil
}

// ownerDir maps an owner (site-x / app-x) to the folder the account sees.
func ownerDir(owner string) (string, error) {
	if !ownRe.MatchString(owner) {
		return "", errors.New("pick a website or an app")
	}
	kind, name, _ := strings.Cut(owner, "-")
	dir := apps.Dir(name)
	if kind == "site" {
		dir = sites.Dir(name)
	}
	if fi, err := os.Stat(dir); err != nil || !fi.IsDir() {
		return "", fmt.Errorf("folder %s does not exist", dir)
	}
	return dir, nil
}

func Add(ctx context.Context, name, password, owner string) error {
	if !Installed() {
		return errors.New("the FTP server is not installed")
	}
	if !nameRe.MatchString(name) {
		return errors.New("user name: 3–32 lowercase letters, digits, . _ -")
	}
	if err := checkPassword(password); err != nil {
		return err
	}
	dir, err := ownerDir(owner)
	if err != nil {
		return err
	}
	if _, err := sysx.LookupUser(owner); err != nil {
		return fmt.Errorf("system user %s not found", owner)
	}
	mu.Lock()
	defer mu.Unlock()
	in := strings.NewReader(password + "\n" + password + "\n")
	return sysx.Run(ctx, sysx.Opts{Stdin: in}, nil, "pure-pw", "useradd", name, "-u", owner, "-g", owner, "-d", dir, "-f", passwd, "-F", pdb, "-m")
}

func SetPassword(ctx context.Context, name, password string) error {
	if !nameRe.MatchString(name) {
		return errors.New("invalid user")
	}
	if err := checkPassword(password); err != nil {
		return err
	}
	mu.Lock()
	defer mu.Unlock()
	in := strings.NewReader(password + "\n" + password + "\n")
	return sysx.Run(ctx, sysx.Opts{Stdin: in}, nil, "pure-pw", "passwd", name, "-f", passwd, "-F", pdb, "-m")
}

func Delete(ctx context.Context, name string) error {
	if !nameRe.MatchString(name) {
		return errors.New("invalid user")
	}
	mu.Lock()
	defer mu.Unlock()
	return sysx.Run(ctx, sysx.Opts{}, nil, "pure-pw", "userdel", name, "-f", passwd, "-F", pdb, "-m")
}
