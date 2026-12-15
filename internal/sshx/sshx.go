// Package sshx manages remote access to the server: Linux login users
// (SSH/SFTP), their authorized keys, and the OpenSSH server settings.
// Settings go into a drop-in file that is validated with `sshd -t` before
// the daemon is reloaded, so a bad value can never lock the owner out.
package sshx

import (
	"bufio"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"strconv"
	"strings"

	"t11n/panel/internal/sysx"
)

// sshd keeps the FIRST value it reads, so this must sort before files such
// as 50-cloud-init.conf.
const (
	dropIn   = "/etc/ssh/sshd_config.d/00-t11n.conf"
	mainConf = "/etc/ssh/sshd_config"
)

type Config struct {
	Installed       bool   `json:"installed"`
	Running         bool   `json:"running"`
	Port            int    `json:"port"`
	PasswordAuth    bool   `json:"password_auth"`
	PermitRootLogin string `json:"permit_root_login"` // yes | prohibit-password | no
	PubkeyAuth      bool   `json:"pubkey_auth"`
}

type User struct {
	Name        string `json:"name"`
	UID         int    `json:"uid"`
	Home        string `json:"home"`
	Shell       string `json:"shell"`
	Sudo        bool   `json:"sudo"`
	Keys        int    `json:"keys"`
	Locked      bool   `json:"locked"`
	HasPassword bool   `json:"has_password"`
}

type Key struct {
	Type    string `json:"type"`
	Comment string `json:"comment"`
	Line    string `json:"line"`
	FP      string `json:"fingerprint"`
}

var portRe = regexp.MustCompile(`(?mi)^[ \t]*Port[ \t]+\d+`)

var nameRe = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,30}$`)

// reserved names the panel uses itself or that belong to the system.
func reserved(n string) bool {
	return strings.HasPrefix(n, "app-") || strings.HasPrefix(n, "site-") ||
		slices.Contains([]string{"root", "t11n", "vmail", "www-data", "nobody", "daemon", "bin", "sys", "sync", "postfix", "dovecot", "mysql", "postgres", "redis"}, n)
}

func service() string {
	if sysx.IsFile("/lib/systemd/system/ssh.service") || sysx.IsFile("/usr/lib/systemd/system/ssh.service") {
		return "ssh"
	}
	return "sshd"
}

// Get reads the effective sshd settings (`sshd -T`).
func Get(ctx context.Context) Config {
	c := Config{Installed: sysx.IsFile("/usr/sbin/sshd"), Port: 22}
	if !c.Installed {
		return c
	}
	c.Running = sysx.Systemctl(ctx, "is-active", "--quiet", service()) == nil
	out, err := sysx.Output(ctx, sysx.Opts{}, "sshd", "-T")
	if err != nil {
		return c
	}
	for _, l := range strings.Split(string(out), "\n") {
		k, v, _ := strings.Cut(strings.TrimSpace(l), " ")
		switch k {
		case "port":
			if p, err := strconv.Atoi(v); err == nil && c.Port == 22 {
				c.Port = p
			}
		case "passwordauthentication":
			c.PasswordAuth = v == "yes"
		case "permitrootlogin":
			c.PermitRootLogin = v
			if v == "without-password" {
				c.PermitRootLogin = "prohibit-password"
			}
		case "pubkeyauthentication":
			c.PubkeyAuth = v == "yes"
		}
	}
	return c
}

func Install(ctx context.Context, log sysx.LogFunc) error {
	if err := sysx.AptInstall(ctx, log, "openssh-server"); err != nil {
		return err
	}
	return sysx.Systemctl(ctx, "enable", "--now", service())
}

// Save writes the drop-in, tests it, and reloads sshd; it restores the old
// file if the test fails. It refuses settings that nobody with admin rights
// could log in with.
func Save(ctx context.Context, c Config) error {
	if c.Port < 1 || c.Port > 65535 {
		return errors.New("invalid port")
	}
	if !slices.Contains([]string{"yes", "prohibit-password", "no"}, c.PermitRootLogin) {
		return errors.New("invalid root login setting")
	}
	if !adminCanLogin(ctx, c) {
		return errors.New("with these settings no administrator could log in: first add an SSH key to root or to a user with sudo")
	}
	yn := map[bool]string{true: "yes", false: "no"}
	conf := fmt.Sprintf(`# Managed by T11N Panel. Do not edit: changes are overwritten.
Port %d
PasswordAuthentication %s
KbdInteractiveAuthentication no
PermitRootLogin %s
PubkeyAuthentication yes
`, c.Port, yn[c.PasswordAuth], c.PermitRootLogin)
	os.MkdirAll(filepath.Dir(dropIn), 0o755)
	// The main config must include the drop-in dir (Debian 12+/Ubuntu 22.04+ do).
	main, err := os.ReadFile(mainConf)
	if err != nil {
		return err
	}
	if !strings.Contains(string(main), "sshd_config.d") {
		return errors.New("/etc/ssh/sshd_config does not include sshd_config.d: this OpenSSH is too old to manage here")
	}
	old, oldErr := os.ReadFile(dropIn)
	if err := sysx.WriteFile(dropIn, []byte(conf), 0o644, -1, -1); err != nil {
		return err
	}
	// "Port" adds up instead of overriding: comment it out in the main file
	// (the marker lets the uninstaller restore it).
	newMain := portRe.ReplaceAllString(string(main), "#t11n# $0")
	if newMain != string(main) {
		if err := sysx.WriteFile(mainConf, []byte(newMain), 0o644, -1, -1); err != nil {
			return err
		}
	}
	if out, err := sysx.Combined(ctx, sysx.Opts{}, "sshd", "-t"); err != nil {
		sysx.WriteFile(mainConf, main, 0o644, -1, -1)
		if oldErr == nil {
			sysx.WriteFile(dropIn, old, 0o644, -1, -1)
		} else {
			os.Remove(dropIn)
		}
		return fmt.Errorf("sshd config test failed: %s", strings.TrimSpace(string(out)))
	}
	// Ubuntu 22.10+ uses socket activation: the port lives in ssh.socket.
	if sysx.Systemctl(ctx, "is-active", "--quiet", "ssh.socket") == nil {
		sysx.Systemctl(ctx, "daemon-reload")
		sysx.Systemctl(ctx, "restart", "ssh.socket")
	}
	return sysx.Systemctl(ctx, "reload-or-restart", service())
}

// --- users -----------------------------------------------------------------

// Users lists human login accounts (uid ≥ 1000 with a real shell) and root.
func Users(ctx context.Context) ([]User, error) {
	f, err := os.Open("/etc/passwd")
	if err != nil {
		return nil, err
	}
	defer f.Close()
	sudoers := groupMembers("sudo")
	sh := shadowInfo()
	res := []User{}
	sc := bufio.NewScanner(f)
	for sc.Scan() {
		p := strings.Split(sc.Text(), ":")
		if len(p) < 7 {
			continue
		}
		uid, _ := strconv.Atoi(p[2])
		shell := p[6]
		if uid != 0 && (uid < 1000 || uid >= 60000) {
			continue
		}
		if strings.HasSuffix(shell, "nologin") || strings.HasSuffix(shell, "false") {
			continue
		}
		u := User{Name: p[0], UID: uid, Home: p[5], Shell: shell, Sudo: uid == 0 || slices.Contains(sudoers, p[0]), Locked: sh[p[0]].expired, HasPassword: sh[p[0]].password}
		u.Keys = len(readKeys(u.Home))
		res = append(res, u)
	}
	return res, sc.Err()
}

func groupMembers(g string) []string {
	b, _ := os.ReadFile("/etc/group")
	for _, l := range strings.Split(string(b), "\n") {
		p := strings.Split(l, ":")
		if len(p) == 4 && p[0] == g && p[3] != "" {
			return strings.Split(p[3], ",")
		}
	}
	return nil
}

type shadow struct{ password, expired bool }

// shadowInfo tells who has a usable password and who is disabled.
func shadowInfo() map[string]shadow {
	m := map[string]shadow{}
	b, _ := os.ReadFile("/etc/shadow")
	for _, l := range strings.Split(string(b), "\n") {
		p := strings.Split(l, ":")
		if len(p) < 8 {
			continue
		}
		m[p[0]] = shadow{password: strings.HasPrefix(p[1], "$"), expired: p[7] == "1"}
	}
	return m
}

// adminCanLogin reports whether root or a sudo user could still log in with c.
func adminCanLogin(ctx context.Context, c Config) bool {
	us, _ := Users(ctx)
	return canLoginWithout(us, c, "")
}

func canLoginWithout(us []User, c Config, skip string) bool {
	for _, u := range us {
		if u.Locked || !u.Sudo || u.Name == skip {
			continue
		}
		password := c.PasswordAuth && u.HasPassword
		if u.UID == 0 {
			if c.PermitRootLogin == "no" {
				continue
			}
			password = password && c.PermitRootLogin == "yes"
		}
		if password || u.Keys > 0 {
			return true
		}
	}
	return false
}

type CreateReq struct {
	Name     string `json:"name"`
	Password string `json:"password"`
	Sudo     bool   `json:"sudo"`
	Key      string `json:"key"`
}

func checkPassword(pw string) error {
	if len(pw) < 8 || len(pw) > 128 || strings.ContainsAny(pw, ":\n\r") {
		return errors.New("password must be 8–128 characters")
	}
	return nil
}

func checkUser(name string) (sysx.User, error) {
	if !nameRe.MatchString(name) {
		return sysx.User{}, errors.New("invalid user")
	}
	u, err := sysx.LookupUser(name)
	if err != nil {
		return u, errors.New("unknown user")
	}
	if u.UID != 0 && u.UID < 1000 {
		return u, errors.New("system accounts cannot be managed here")
	}
	return u, nil
}

func Create(ctx context.Context, r CreateReq) error {
	if !nameRe.MatchString(r.Name) || reserved(r.Name) {
		return errors.New("user name: lowercase letters, digits, _ and - (and not a reserved name)")
	}
	if _, err := sysx.LookupUser(r.Name); err == nil {
		return errors.New("user already exists")
	}
	if r.Password == "" && r.Key == "" {
		return errors.New("set a password or an SSH key")
	}
	if r.Password != "" {
		if err := checkPassword(r.Password); err != nil {
			return err
		}
	}
	var key Key
	if r.Key != "" {
		var err error
		if key, err = parseKey(ctx, r.Key); err != nil {
			return err
		}
	}
	if _, err := sysx.Output(ctx, sysx.Opts{}, "useradd", "--create-home", "--shell", "/bin/bash", "--user-group", r.Name); err != nil {
		return err
	}
	if r.Password != "" {
		if err := setPassword(ctx, r.Name, r.Password); err != nil {
			return err
		}
	}
	if r.Sudo {
		if err := setSudo(ctx, r.Name, true); err != nil {
			return err
		}
	}
	if r.Key != "" {
		u, _ := sysx.LookupUser(r.Name)
		return writeKeys(u, []Key{key})
	}
	return nil
}

func setPassword(ctx context.Context, name, pw string) error {
	return sysx.Run(ctx, sysx.Opts{Stdin: strings.NewReader(name + ":" + pw + "\n")}, nil, "chpasswd")
}

func setSudo(ctx context.Context, name string, on bool) error {
	if on {
		if err := sysx.Ensure(ctx, nil, map[string]string{"sudo": "sudo"}); err != nil {
			return err
		}
		_, err := sysx.Output(ctx, sysx.Opts{}, "usermod", "-aG", "sudo", name)
		return err
	}
	if !slices.Contains(groupMembers("sudo"), name) {
		return nil
	}
	_, err := sysx.Output(ctx, sysx.Opts{}, "gpasswd", "-d", name, "sudo")
	return err
}

// lastAdmin refuses changes that would leave nobody able to administer the
// server over SSH.
func lastAdmin(ctx context.Context, without string) error {
	c := Get(ctx)
	us, _ := Users(ctx)
	if i := slices.IndexFunc(us, func(u User) bool { return u.Name == without }); i < 0 || !us[i].Sudo {
		return nil
	}
	if !canLoginWithout(us, c, without) {
		return errors.New("this is the only administrator who can log in over SSH")
	}
	return nil
}

type UpdateReq struct {
	Password string `json:"password"`
	Sudo     *bool  `json:"sudo"`
	Locked   *bool  `json:"locked"`
}

func Update(ctx context.Context, name string, r UpdateReq) error {
	u, err := checkUser(name)
	if err != nil {
		return err
	}
	if r.Password != "" {
		if err := checkPassword(r.Password); err != nil {
			return err
		}
		if err := setPassword(ctx, name, r.Password); err != nil {
			return err
		}
	}
	if r.Sudo != nil && u.UID != 0 {
		if !*r.Sudo {
			if err := lastAdmin(ctx, name); err != nil {
				return err
			}
		}
		if err := setSudo(ctx, name, *r.Sudo); err != nil {
			return err
		}
	}
	if r.Locked != nil && u.UID != 0 {
		// Account expiry also blocks key logins; locking the password does not.
		date := ""
		if *r.Locked {
			if err := lastAdmin(ctx, name); err != nil {
				return err
			}
			date = "1"
		}
		if _, err := sysx.Output(ctx, sysx.Opts{}, "usermod", "--expiredate", date, name); err != nil {
			return err
		}
		if *r.Locked {
			endSessions(ctx, name)
		}
	}
	return nil
}

// endSessions logs the user out everywhere.
func endSessions(ctx context.Context, name string) {
	sysx.Output(ctx, sysx.Opts{}, "loginctl", "terminate-user", name)
	sysx.Output(ctx, sysx.Opts{}, "pkill", "-KILL", "-u", name)
}

func Delete(ctx context.Context, name string, removeHome bool) error {
	u, err := checkUser(name)
	if err != nil {
		return err
	}
	if u.UID == 0 {
		return errors.New("root cannot be deleted")
	}
	if err := lastAdmin(ctx, name); err != nil {
		return err
	}
	args := []string{name}
	if removeHome {
		args = []string{"--remove", name}
	}
	endSessions(ctx, name)
	_, err = sysx.Output(ctx, sysx.Opts{}, "userdel", args...)
	return err
}

// --- keys ------------------------------------------------------------------

var keyTypes = []string{"ssh-ed25519", "ssh-rsa", "ecdsa-sha2-nistp256", "ecdsa-sha2-nistp384", "ecdsa-sha2-nistp521", "sk-ssh-ed25519@openssh.com", "sk-ecdsa-sha2-nistp256@openssh.com"}

func parseKey(ctx context.Context, line string) (Key, error) {
	line = strings.TrimSpace(line)
	f := strings.Fields(line)
	if len(f) < 2 || !slices.Contains(keyTypes, f[0]) || strings.ContainsAny(line, "\n\r") {
		return Key{}, errors.New("paste a public key (ssh-ed25519 AAAA… comment)")
	}
	k := Key{Type: f[0], Line: f[0] + " " + f[1]}
	if len(f) > 2 {
		k.Comment = strings.Join(f[2:], " ")
		k.Line += " " + k.Comment
	}
	out, err := sysx.Output(ctx, sysx.Opts{Stdin: strings.NewReader(k.Line + "\n")}, "ssh-keygen", "-l", "-f", "-")
	if err != nil {
		return Key{}, errors.New("this is not a valid public key")
	}
	if p := strings.Fields(string(out)); len(p) > 1 {
		k.FP = p[1]
	}
	return k, nil
}

func keyFile(home string) string { return filepath.Join(home, ".ssh", "authorized_keys") }

func readKeys(home string) []Key {
	b, err := os.ReadFile(keyFile(home))
	if err != nil {
		return nil
	}
	var res []Key
	for _, l := range strings.Split(string(b), "\n") {
		l = strings.TrimSpace(l)
		if l == "" || strings.HasPrefix(l, "#") {
			continue
		}
		f := strings.Fields(l)
		k := Key{Line: l}
		for i, x := range f {
			if slices.Contains(keyTypes, x) {
				k.Type = x
				if len(f) > i+2 {
					k.Comment = strings.Join(f[i+2:], " ")
				}
				break
			}
		}
		res = append(res, k)
	}
	return res
}

func writeKeys(u sysx.User, keys []Key) error {
	dir := filepath.Join(u.Home, ".ssh")
	// The user controls their home: never follow a planted symlink as root.
	if fi, err := os.Lstat(dir); err == nil && !fi.IsDir() {
		return fmt.Errorf("%s is not a directory", dir)
	}
	if err := sysx.MkdirOwned(dir, 0o700, u.UID, u.GID); err != nil {
		return err
	}
	var b strings.Builder
	for _, k := range keys {
		b.WriteString(k.Line + "\n")
	}
	return sysx.WriteFile(keyFile(u.Home), []byte(b.String()), 0o600, u.UID, u.GID)
}

func Keys(ctx context.Context, name string) ([]Key, error) {
	u, err := checkUser(name)
	if err != nil {
		return nil, err
	}
	keys := readKeys(u.Home)
	for i := range keys {
		if out, err := sysx.Output(ctx, sysx.Opts{Stdin: strings.NewReader(keys[i].Line + "\n")}, "ssh-keygen", "-l", "-f", "-"); err == nil {
			if p := strings.Fields(string(out)); len(p) > 1 {
				keys[i].FP = p[1]
			}
		}
	}
	if keys == nil {
		keys = []Key{}
	}
	return keys, nil
}

func AddKey(ctx context.Context, name, line string) error {
	u, err := checkUser(name)
	if err != nil {
		return err
	}
	k, err := parseKey(ctx, line)
	if err != nil {
		return err
	}
	keys := readKeys(u.Home)
	for _, x := range keys {
		if strings.Contains(x.Line, strings.Fields(k.Line)[1]) {
			return errors.New("this key is already added")
		}
	}
	return writeKeys(u, append(keys, k))
}

func DeleteKey(ctx context.Context, name string, index int) error {
	u, err := checkUser(name)
	if err != nil {
		return err
	}
	keys := readKeys(u.Home)
	if index < 0 || index >= len(keys) {
		return errors.New("unknown key")
	}
	if len(keys) == 1 {
		us, _ := Users(ctx)
		c := Get(ctx)
		for i := range us {
			if us[i].Name == name {
				us[i].Keys = 0
			}
		}
		if !canLoginWithout(us, c, "") {
			return errors.New("this is the only key an administrator can log in with")
		}
	}
	return writeKeys(u, slices.Delete(keys, index, index+1))
}
