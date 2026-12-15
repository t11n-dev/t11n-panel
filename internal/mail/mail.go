// Package mail runs a complete mail server: Postfix (SMTP, submission on
// 587/465), Dovecot (IMAP/POP3, LMTP delivery, SASL auth) and OpenDKIM.
// Mailboxes are virtual: they live in /var/mail/vhosts/<domain>/<user> and
// are owned by the "vmail" user, never by system accounts.
//
// The agent is the source of truth: the state is kept in StateFile and
// every change re-renders the Postfix maps, the Dovecot user file and the
// OpenDKIM tables.
package mail

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"slices"
	"sort"
	"strings"
	"sync"

	"golang.org/x/crypto/bcrypt"

	"t11n/panel/internal/acme"
	"t11n/panel/internal/sysx"
	"t11n/panel/internal/validate"
)

const (
	StateFile   = "/etc/t11n/mail/state.json"
	sslDir      = "/etc/t11n/mail/ssl"
	postfixDir  = "/etc/postfix/t11n"
	usersFile   = "/etc/dovecot/t11n-users"
	dovecotConf = "/etc/dovecot/conf.d/99-t11n.conf"
	dkimDir     = "/etc/opendkim"
	vhosts      = "/var/mail/vhosts"
	selector    = "t11n"
)

var packages = []string{"postfix", "dovecot-core", "dovecot-imapd", "dovecot-pop3d", "dovecot-lmtpd", "opendkim", "opendkim-tools"}

// Ports opened in the firewall: SMTP, submission, SMTPS, IMAP(S), POP3(S).
var Ports = []int{25, 465, 587, 143, 993, 110, 995}

type Mailbox struct {
	Address string `json:"address"`
	QuotaMB int    `json:"quota_mb"`
	Hash    string `json:"hash,omitempty"`
}

type Alias struct {
	Source string `json:"source"`
	Dest   string `json:"dest"` // comma-separated addresses
}

type State struct {
	Hostname  string    `json:"hostname"`
	Domains   []string  `json:"domains"`
	Mailboxes []Mailbox `json:"mailboxes"`
	Aliases   []Alias   `json:"aliases"`
	Relay     Relay     `json:"relay"`
}

// Relay sends outgoing mail through another SMTP server: most VPS providers
// block outgoing port 25.
type Relay struct {
	Host     string `json:"host"`
	Port     int    `json:"port"`
	User     string `json:"user"`
	Password string `json:"password,omitempty"`
}

// Status is what the UI shows.
type Status struct {
	Installed bool          `json:"installed"`
	Running   bool          `json:"running"`
	Hostname  string        `json:"hostname"`
	CertFrom  string        `json:"cert_from"` // "self-signed" or the site name
	Domains   []DomainInfo  `json:"domains"`
	Mailboxes []MailboxInfo `json:"mailboxes"`
	Aliases   []Alias       `json:"aliases"`
	Relay     Relay         `json:"relay"` // without the password
}

type DomainInfo struct {
	Name    string      `json:"name"`
	Records []DNSRecord `json:"records"`
}

type DNSRecord struct {
	Type  string `json:"type"`
	Name  string `json:"name"`
	Value string `json:"value"`
	Note  string `json:"note,omitempty"`
}

type MailboxInfo struct {
	Address string `json:"address"`
	QuotaMB int    `json:"quota_mb"`
	Used    int64  `json:"used"`
}

var mu sync.Mutex

func Installed() bool { return sysx.IsFile("/usr/sbin/postfix") && sysx.IsFile("/usr/sbin/dovecot") }

func load() State {
	var s State
	if b, err := os.ReadFile(StateFile); err == nil {
		json.Unmarshal(b, &s)
	}
	return s
}

func save(s State) error {
	b, _ := json.MarshalIndent(s, "", "  ")
	os.MkdirAll(filepath.Dir(StateFile), 0o700)
	return sysx.WriteFile(StateFile, b, 0o600, -1, -1)
}

var localRe = regexp.MustCompile(`^[a-z0-9]([a-z0-9._+-]{0,62}[a-z0-9])?$`)

func splitAddr(a string) (local, domain string, err error) {
	a = strings.ToLower(strings.TrimSpace(a))
	i := strings.LastIndex(a, "@")
	if i <= 0 {
		return "", "", fmt.Errorf("invalid address %q", a)
	}
	local, domain = a[:i], a[i+1:]
	if !localRe.MatchString(local) || validate.Domain(domain) != nil {
		return "", "", fmt.Errorf("invalid address %q", a)
	}
	return local, domain, nil
}

// --- install ---------------------------------------------------------------

// Install installs and configures the whole stack for hostname (e.g. mail.example.com).
func Install(ctx context.Context, hostname, serverIP string, log sysx.LogFunc) error {
	hostname = strings.ToLower(strings.TrimSpace(hostname))
	if err := validate.Domain(hostname); err != nil {
		return errors.New("enter the mail host name, e.g. mail.example.com")
	}
	// Dovecot 2.4 uses an incompatible configuration format. Check before
	// installing anything.
	if err := sysx.Apt(ctx, log, "update"); err != nil {
		return err
	}
	out, _ := sysx.Output(ctx, sysx.Opts{}, "apt-cache", "policy", "dovecot-core")
	if m := regexp.MustCompile(`Candidate: (?:\d+:)?(\S+)`).FindStringSubmatch(string(out)); m == nil || !strings.HasPrefix(m[1], "2.3") {
		return errors.New("the mail server needs Dovecot 2.3: use Ubuntu 22.04/24.04 or Debian 12")
	}
	// Preseed postfix so apt does not ask questions.
	sel := fmt.Sprintf("postfix postfix/main_mailer_type select Internet Site\npostfix postfix/mailname string %s\n", hostname)
	if err := sysx.Run(ctx, sysx.Opts{Stdin: strings.NewReader(sel)}, log, "debconf-set-selections"); err != nil {
		return err
	}
	if err := sysx.AptInstall(ctx, log, packages...); err != nil {
		return err
	}
	if _, err := sysx.EnsureSystemUser(ctx, "vmail", vhosts); err != nil {
		return err
	}
	mu.Lock()
	s := load()
	s.Hostname = hostname
	if err := save(s); err != nil {
		mu.Unlock()
		return err
	}
	mu.Unlock()
	log("▸ Configuring Postfix, Dovecot and OpenDKIM")
	if err := configure(ctx, log); err != nil {
		return err
	}
	for _, svc := range []string{"opendkim", "dovecot", "postfix"} {
		sysx.Systemctl(ctx, "enable", svc)
		if err := sysx.Systemctl(ctx, "restart", svc); err != nil {
			return fmt.Errorf("%s failed to start: %w", svc, err)
		}
	}
	log("✓ Mail server is ready on " + hostname)
	return nil
}

// Uninstall removes the packages, the configuration and every mailbox.
func Uninstall(ctx context.Context, log sysx.LogFunc) error {
	for _, svc := range []string{"postfix", "dovecot", "opendkim"} {
		sysx.Systemctl(ctx, "disable", "--now", svc)
	}
	if err := sysx.AptPurge(ctx, log, append(packages, "dovecot-core", "postfix")...); err != nil {
		return err
	}
	for _, p := range []string{filepath.Dir(StateFile), postfixDir, usersFile, dovecotConf, dkimDir, vhosts, "/etc/postfix", "/etc/dovecot"} {
		os.RemoveAll(p)
	}
	sysx.DeleteUser(ctx, "vmail")
	return nil
}

// cert returns the certificate to use: a Let's Encrypt certificate of a
// site that serves the mail host name, else a self-signed one.
func cert(ctx context.Context, hostname string) (certFile, keyFile, from string) {
	ents, _ := os.ReadDir(acme.CertRoot)
	for _, e := range ents {
		if m, err := acme.ReadMeta(e.Name()); err == nil && slices.Contains(m.Domains, hostname) {
			d := acme.CertDir(e.Name())
			return d + "/fullchain.pem", d + "/privkey.pem", e.Name()
		}
	}
	c, k := sslDir+"/mail.crt", sslDir+"/mail.key"
	if !sysx.IsFile(c) {
		os.MkdirAll(sslDir, 0o755)
		sysx.Run(ctx, sysx.Opts{}, nil, "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "3650",
			"-subj", "/CN="+hostname, "-addext", "subjectAltName=DNS:"+hostname, "-keyout", k, "-out", c)
		os.Chmod(k, 0o600)
	}
	return c, k, "self-signed"
}

func configure(ctx context.Context, log sysx.LogFunc) error {
	s := load()
	certFile, keyFile, _ := cert(ctx, s.Hostname)
	vm, err := sysx.LookupUser("vmail")
	if err != nil {
		return err
	}
	if err := sysx.MkdirOwned(vhosts, 0o770, vm.UID, vm.GID); err != nil {
		return err
	}
	if err := os.MkdirAll(postfixDir, 0o755); err != nil {
		return err
	}

	relayHost, relayAuth := "", "no"
	if s.Relay.Host != "" {
		relayHost = fmt.Sprintf("[%s]:%d", s.Relay.Host, s.Relay.Port)
	}
	relayMap := postfixDir + "/relay"
	cred := ""
	if s.Relay.User != "" && relayHost != "" {
		relayAuth = "yes"
		cred = relayHost + " " + s.Relay.User + ":" + s.Relay.Password + "\n"
	}
	if err := sysx.WriteFile(relayMap, []byte(cred), 0o600, -1, -1); err != nil {
		return err
	}
	if err := sysx.Run(ctx, sysx.Opts{}, nil, "postmap", relayMap); err != nil {
		return err
	}
	wrapper, smtpTLS := "no", "may"
	if relayHost != "" {
		smtpTLS = "encrypt"
		if s.Relay.Port == 465 {
			wrapper = "yes"
		}
	}

	// Postfix main.cf
	settings := []string{
		"myhostname=" + s.Hostname,
		"mydestination=localhost",
		"inet_interfaces=all",
		"inet_protocols=all",
		"smtpd_banner=$myhostname ESMTP",
		"virtual_mailbox_domains=hash:" + postfixDir + "/domains",
		"virtual_mailbox_maps=hash:" + postfixDir + "/mailboxes",
		"virtual_alias_maps=hash:" + postfixDir + "/aliases",
		"virtual_transport=lmtp:unix:private/dovecot-lmtp",
		"smtpd_sasl_type=dovecot",
		"smtpd_sasl_path=private/auth",
		"smtpd_sasl_auth_enable=yes",
		"smtpd_tls_cert_file=" + certFile,
		"smtpd_tls_key_file=" + keyFile,
		"smtpd_tls_security_level=may",
		"smtpd_tls_auth_only=yes",
		"smtp_tls_security_level=" + smtpTLS,
		"smtp_tls_wrappermode=" + wrapper,
		"smtp_tls_CApath=/etc/ssl/certs",
		"relayhost=" + relayHost,
		"smtp_sasl_auth_enable=" + relayAuth,
		"smtp_sasl_password_maps=hash:" + relayMap,
		"smtp_sasl_security_options=noanonymous",
		"smtpd_relay_restrictions=permit_mynetworks,permit_sasl_authenticated,defer_unauth_destination",
		"smtpd_recipient_restrictions=permit_mynetworks,permit_sasl_authenticated,reject_unauth_destination",
		"message_size_limit=52428800",
		"milter_default_action=accept",
		"milter_protocol=6",
		"smtpd_milters=inet:127.0.0.1:8891",
		"non_smtpd_milters=inet:127.0.0.1:8891",
	}
	if err := sysx.Run(ctx, sysx.Opts{}, log, "postconf", append([]string{"-e"}, settings...)...); err != nil {
		return err
	}
	// master.cf: submission (587, STARTTLS) and smtps (465, implicit TLS), auth required.
	for _, svc := range []string{"submission", "smtps"} {
		sysx.Run(ctx, sysx.Opts{}, nil, "postconf", "-M", svc+"/inet="+svc+" inet n - y - - smtpd")
		opts := []string{
			svc + "/inet/syslog_name=postfix/" + svc,
			svc + "/inet/smtpd_sasl_auth_enable=yes",
			svc + "/inet/smtpd_relay_restrictions=permit_sasl_authenticated,reject",
			svc + "/inet/smtpd_recipient_restrictions=permit_sasl_authenticated,reject",
		}
		if svc == "smtps" {
			opts = append(opts, svc+"/inet/smtpd_tls_wrappermode=yes")
		} else {
			opts = append(opts, svc+"/inet/smtpd_tls_security_level=encrypt")
		}
		if err := sysx.Run(ctx, sysx.Opts{}, nil, "postconf", append([]string{"-P"}, opts...)...); err != nil {
			return err
		}
	}

	// Dovecot: virtual users from a passwd-file, LMTP + auth sockets for Postfix.
	conf := fmt.Sprintf(`# Managed by T11N Panel. Do not edit: changes are overwritten.
protocols = imap pop3 lmtp
mail_location = maildir:%[1]s/%%d/%%n
first_valid_uid = %[2]d
mail_privileged_group = mail
auth_mechanisms = plain login
disable_plaintext_auth = yes
passdb {
  driver = passwd-file
  args = scheme=BLF-CRYPT username_format=%%u %[3]s
}
userdb {
  driver = passwd-file
  args = username_format=%%u %[3]s
  default_fields = uid=vmail gid=vmail home=%[1]s/%%d/%%n
}
service lmtp {
  unix_listener /var/spool/postfix/private/dovecot-lmtp {
    mode = 0600
    user = postfix
    group = postfix
  }
}
service auth {
  unix_listener /var/spool/postfix/private/auth {
    mode = 0660
    user = postfix
    group = postfix
  }
}
ssl = required
ssl_cert = <%[4]s
ssl_key = <%[5]s
ssl_min_protocol = TLSv1.2
mail_plugins = $mail_plugins quota
protocol imap {
  mail_plugins = $mail_plugins imap_quota
}
plugin {
  quota = maildir:User quota
}
`, vhosts, vm.UID, usersFile, certFile, keyFile)
	if err := sysx.WriteFile(dovecotConf, []byte(conf), 0o644, -1, -1); err != nil {
		return err
	}
	// Only virtual users may log in (no system accounts over IMAP).
	authConf := "/etc/dovecot/conf.d/10-auth.conf"
	if b, err := os.ReadFile(authConf); err == nil {
		fixed := strings.ReplaceAll(string(b), "\n!include auth-system.conf.ext", "\n#!include auth-system.conf.ext")
		sysx.WriteFile(authConf, []byte(fixed), 0o644, -1, -1)
	}

	// OpenDKIM
	odUser, err := sysx.LookupUser("opendkim")
	if err != nil {
		return err
	}
	for _, d := range []string{dkimDir, filepath.Join(dkimDir, "keys")} {
		if err := sysx.MkdirOwned(d, 0o750, 0, odUser.GID); err != nil {
			return err
		}
	}
	dk := `# Managed by T11N Panel.
Syslog yes
UMask 007
Socket inet:8891@127.0.0.1
PidFile /run/opendkim/opendkim.pid
UserID opendkim
Canonicalization relaxed/simple
Mode sv
OversignHeaders From
KeyTable refile:/etc/opendkim/key.table
SigningTable refile:/etc/opendkim/signing.table
ExternalIgnoreList /etc/opendkim/trusted.hosts
InternalHosts /etc/opendkim/trusted.hosts
`
	if err := sysx.WriteFile("/etc/opendkim.conf", []byte(dk), 0o644, -1, -1); err != nil {
		return err
	}
	sysx.WriteFile(filepath.Join(dkimDir, "trusted.hosts"), []byte("127.0.0.1\n::1\nlocalhost\n"), 0o644, -1, -1)
	// Debian's default file points the socket elsewhere; ours wins via opendkim.conf.
	sysx.WriteFile("/etc/default/opendkim", []byte("RUNDIR=/run/opendkim\nUSER=opendkim\nGROUP=opendkim\nPIDFILE=$RUNDIR/$NAME.pid\nEXTRAAFTER=\n"), 0o644, -1, -1)
	return render(ctx)
}

// render writes all maps from the state and reloads the services.
func render(ctx context.Context) error {
	s := load()
	var domains, boxes, aliases, users, keyTable, signTable strings.Builder
	for _, d := range s.Domains {
		fmt.Fprintf(&domains, "%s OK\n", d)
		if err := ensureDKIM(ctx, d); err != nil {
			return err
		}
		fmt.Fprintf(&keyTable, "%s._domainkey.%s %s:%s:%s\n", selector, d, d, selector, filepath.Join(dkimDir, "keys", d, selector+".private"))
		fmt.Fprintf(&signTable, "*@%s %s._domainkey.%s\n", d, selector, d)
	}
	for _, b := range s.Mailboxes {
		local, dom, _ := splitAddr(b.Address)
		fmt.Fprintf(&boxes, "%s %s/%s/\n", b.Address, dom, local)
		extra := ""
		if b.QuotaMB > 0 {
			extra = fmt.Sprintf("userdb_quota_rule=*:storage=%dM", b.QuotaMB)
		}
		fmt.Fprintf(&users, "%s:{BLF-CRYPT}%s::::::%s\n", b.Address, b.Hash, extra)
	}
	for _, a := range s.Aliases {
		fmt.Fprintf(&aliases, "%s %s\n", a.Source, a.Dest)
	}
	files := map[string]string{
		postfixDir + "/domains":   domains.String(),
		postfixDir + "/mailboxes": boxes.String(),
		postfixDir + "/aliases":   aliases.String(),
	}
	for path, content := range files {
		if err := sysx.WriteFile(path, []byte(content), 0o644, -1, -1); err != nil {
			return err
		}
		if err := sysx.Run(ctx, sysx.Opts{}, nil, "postmap", path); err != nil {
			return err
		}
	}
	dg, _ := sysx.LookupUser("dovecot")
	if err := sysx.WriteFile(usersFile, []byte(users.String()), 0o640, 0, dg.GID); err != nil {
		return err
	}
	od, _ := sysx.LookupUser("opendkim")
	sysx.WriteFile(filepath.Join(dkimDir, "key.table"), []byte(keyTable.String()), 0o640, 0, od.GID)
	sysx.WriteFile(filepath.Join(dkimDir, "signing.table"), []byte(signTable.String()), 0o640, 0, od.GID)
	sysx.Systemctl(ctx, "reload-or-restart", "opendkim")
	sysx.Systemctl(ctx, "reload", "dovecot")
	return sysx.Systemctl(ctx, "reload", "postfix")
}

func ensureDKIM(ctx context.Context, domain string) error {
	dir := filepath.Join(dkimDir, "keys", domain)
	if sysx.IsFile(filepath.Join(dir, selector+".private")) {
		return nil
	}
	if err := os.MkdirAll(dir, 0o750); err != nil {
		return err
	}
	if err := sysx.Run(ctx, sysx.Opts{}, nil, "opendkim-genkey", "-b", "2048", "-d", domain, "-D", dir, "-s", selector); err != nil {
		return err
	}
	od, err := sysx.LookupUser("opendkim")
	if err == nil {
		sysx.ChownR(dir, od.UID, od.GID)
	}
	return nil
}

// dkimRecord reads the public key published as TXT record.
func dkimRecord(domain string) string {
	b, err := os.ReadFile(filepath.Join(dkimDir, "keys", domain, selector+".txt"))
	if err != nil {
		return ""
	}
	var parts []string
	for _, m := range regexp.MustCompile(`"([^"]*)"`).FindAllStringSubmatch(string(b), -1) {
		parts = append(parts, m[1])
	}
	return strings.Join(parts, "")
}

// Reload re-reads certificates (after a renewal or a new site for the host name).
func Reload(ctx context.Context) error {
	if !Installed() {
		return nil
	}
	mu.Lock()
	defer mu.Unlock()
	if err := configure(ctx, nil); err != nil {
		return err
	}
	sysx.Systemctl(ctx, "restart", "dovecot")
	return sysx.Systemctl(ctx, "restart", "postfix")
}

// UseCertOf switches to a Let's Encrypt certificate once a website serves the
// mail host name.
func UseCertOf(ctx context.Context, domains []string) error {
	if !Installed() || !slices.Contains(domains, load().Hostname) {
		return nil
	}
	return Reload(ctx)
}

// --- status ---------------------------------------------------------------

func Get(ctx context.Context, serverIP string) Status {
	st := Status{Installed: Installed()}
	if !st.Installed {
		return st
	}
	mu.Lock()
	s := load()
	mu.Unlock()
	st.Hostname = s.Hostname
	_, _, st.CertFrom = cert(ctx, s.Hostname)
	st.Running = sysx.Systemctl(ctx, "is-active", "--quiet", "postfix") == nil && sysx.Systemctl(ctx, "is-active", "--quiet", "dovecot") == nil
	ip := serverIP
	if ip == "" {
		ip = "SERVER_IP"
	}
	for _, d := range s.Domains {
		recs := []DNSRecord{
			{Type: "MX", Name: d, Value: "10 " + s.Hostname, Note: "mx"},
			{Type: "TXT", Name: d, Value: "v=spf1 mx a ~all", Note: "spf"},
			{Type: "TXT", Name: selector + "._domainkey." + d, Value: dkimRecord(d), Note: "dkim"},
			{Type: "TXT", Name: "_dmarc." + d, Value: "v=DMARC1; p=quarantine; rua=mailto:postmaster@" + d, Note: "dmarc"},
		}
		st.Domains = append(st.Domains, DomainInfo{Name: d, Records: recs})
	}
	if len(s.Domains) > 0 {
		host := DNSRecord{Type: "A", Name: s.Hostname, Value: ip, Note: "host"}
		st.Domains[0].Records = append([]DNSRecord{host}, st.Domains[0].Records...)
	}
	st.Mailboxes = []MailboxInfo{}
	if st.Domains == nil {
		st.Domains = []DomainInfo{}
	}
	for _, b := range s.Mailboxes {
		local, dom, _ := splitAddr(b.Address)
		used, _ := sysx.DirSizeQuick(filepath.Join(vhosts, dom, local))
		st.Mailboxes = append(st.Mailboxes, MailboxInfo{Address: b.Address, QuotaMB: b.QuotaMB, Used: used})
	}
	st.Relay = s.Relay
	st.Relay.Password = ""
	st.Aliases = s.Aliases
	if st.Aliases == nil {
		st.Aliases = []Alias{}
	}
	return st
}

// --- changes ---------------------------------------------------------------

func change(ctx context.Context, fn func(*State) error) error {
	if !Installed() {
		return errors.New("the mail server is not installed")
	}
	mu.Lock()
	defer mu.Unlock()
	s := load()
	if err := fn(&s); err != nil {
		return err
	}
	sort.Strings(s.Domains)
	sort.Slice(s.Mailboxes, func(i, j int) bool { return s.Mailboxes[i].Address < s.Mailboxes[j].Address })
	if err := save(s); err != nil {
		return err
	}
	return render(ctx)
}

// SetRelay routes outgoing mail through another SMTP server ("" = direct).
func SetRelay(ctx context.Context, r Relay) error {
	r.Host = strings.ToLower(strings.TrimSpace(r.Host))
	if r.Host != "" {
		if validate.Domain(r.Host) != nil {
			return errors.New("invalid relay host")
		}
		if validate.Port(r.Port) != nil {
			return errors.New("invalid relay port")
		}
		if strings.ContainsAny(r.User, ": \t\r\n") || strings.ContainsAny(r.Password, "\r\n") {
			return errors.New("invalid relay login")
		}
	} else {
		r = Relay{}
	}
	if !Installed() {
		return errors.New("the mail server is not installed")
	}
	mu.Lock()
	defer mu.Unlock()
	s := load()
	if r.Password == "" && r.User != "" && r.User == s.Relay.User && r.Host == s.Relay.Host {
		r.Password = s.Relay.Password
	}
	s.Relay = r
	if err := save(s); err != nil {
		return err
	}
	if err := configure(ctx, nil); err != nil {
		return err
	}
	return sysx.Systemctl(ctx, "reload", "postfix")
}

func AddDomain(ctx context.Context, d string) error {
	d = strings.ToLower(strings.TrimSpace(d))
	if err := validate.Domain(d); err != nil || strings.HasPrefix(d, "*.") {
		return fmt.Errorf("invalid domain %q", d)
	}
	return change(ctx, func(s *State) error {
		if slices.Contains(s.Domains, d) {
			return errors.New("domain already added")
		}
		s.Domains = append(s.Domains, d)
		return nil
	})
}

func DeleteDomain(ctx context.Context, d string) error {
	return change(ctx, func(s *State) error {
		if !slices.Contains(s.Domains, d) {
			return errors.New("unknown domain")
		}
		s.Domains = slices.DeleteFunc(s.Domains, func(x string) bool { return x == d })
		s.Mailboxes = slices.DeleteFunc(s.Mailboxes, func(b Mailbox) bool { return strings.HasSuffix(b.Address, "@"+d) })
		s.Aliases = slices.DeleteFunc(s.Aliases, func(a Alias) bool { return strings.HasSuffix(a.Source, "@"+d) })
		os.RemoveAll(filepath.Join(vhosts, d))
		os.RemoveAll(filepath.Join(dkimDir, "keys", d))
		return nil
	})
}

func hash(pw string) (string, error) {
	if len(pw) < 8 || len(pw) > 128 || strings.ContainsAny(pw, ":\n\r") {
		return "", errors.New("password must be 8–128 characters (no ':')")
	}
	h, err := bcrypt.GenerateFromPassword([]byte(pw), 10)
	if err != nil {
		return "", err
	}
	// Dovecot writes $2y$; Go writes $2a$: same algorithm.
	return "$2y$" + strings.TrimPrefix(string(h), "$2a$"), nil
}

func AddMailbox(ctx context.Context, addr, password string, quotaMB int) error {
	local, dom, err := splitAddr(addr)
	if err != nil {
		return err
	}
	addr = local + "@" + dom
	h, err := hash(password)
	if err != nil {
		return err
	}
	return change(ctx, func(s *State) error {
		if !slices.Contains(s.Domains, dom) {
			return fmt.Errorf("add the domain %s first", dom)
		}
		if slices.ContainsFunc(s.Mailboxes, func(b Mailbox) bool { return b.Address == addr }) ||
			slices.ContainsFunc(s.Aliases, func(a Alias) bool { return a.Source == addr }) {
			return errors.New("address already exists")
		}
		s.Mailboxes = append(s.Mailboxes, Mailbox{Address: addr, QuotaMB: max(quotaMB, 0), Hash: h})
		return nil
	})
}

func UpdateMailbox(ctx context.Context, addr, password string, quotaMB int) error {
	var h string
	if password != "" {
		var err error
		if h, err = hash(password); err != nil {
			return err
		}
	}
	return change(ctx, func(s *State) error {
		for i := range s.Mailboxes {
			if s.Mailboxes[i].Address == addr {
				if h != "" {
					s.Mailboxes[i].Hash = h
				}
				if quotaMB >= 0 {
					s.Mailboxes[i].QuotaMB = quotaMB
				}
				return nil
			}
		}
		return errors.New("unknown mailbox")
	})
}

func DeleteMailbox(ctx context.Context, addr string) error {
	local, dom, err := splitAddr(addr)
	if err != nil {
		return err
	}
	return change(ctx, func(s *State) error {
		n := len(s.Mailboxes)
		s.Mailboxes = slices.DeleteFunc(s.Mailboxes, func(b Mailbox) bool { return b.Address == addr })
		if len(s.Mailboxes) == n {
			return errors.New("unknown mailbox")
		}
		os.RemoveAll(filepath.Join(vhosts, dom, local))
		return nil
	})
}

func AddAlias(ctx context.Context, source, dest string) error {
	src := strings.ToLower(strings.TrimSpace(source))
	catchAll := strings.HasPrefix(src, "@")
	if catchAll {
		if validate.Domain(src[1:]) != nil {
			return errors.New("invalid catch-all")
		}
	} else if _, _, err := splitAddr(src); err != nil {
		return err
	}
	var dests []string
	for _, d := range strings.FieldsFunc(dest, func(r rune) bool { return r == ',' || r == ' ' || r == '\n' }) {
		l, dm, err := splitAddr(d)
		if err != nil {
			return err
		}
		dests = append(dests, l+"@"+dm)
	}
	if len(dests) == 0 {
		return errors.New("add at least one destination")
	}
	dom := src[strings.LastIndex(src, "@")+1:]
	return change(ctx, func(s *State) error {
		if !slices.Contains(s.Domains, dom) {
			return fmt.Errorf("add the domain %s first", dom)
		}
		if slices.ContainsFunc(s.Mailboxes, func(b Mailbox) bool { return b.Address == src }) {
			return errors.New("a mailbox with this address exists")
		}
		s.Aliases = slices.DeleteFunc(s.Aliases, func(a Alias) bool { return a.Source == src })
		s.Aliases = append(s.Aliases, Alias{Source: src, Dest: strings.Join(dests, ",")})
		return nil
	})
}

func DeleteAlias(ctx context.Context, source string) error {
	return change(ctx, func(s *State) error {
		s.Aliases = slices.DeleteFunc(s.Aliases, func(a Alias) bool { return a.Source == source })
		return nil
	})
}
