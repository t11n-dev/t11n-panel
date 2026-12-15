// Package sites manages nginx virtual hosts: reverse proxy (to an app or
// any local URL), static files, or PHP via a per-site PHP-FPM pool running
// as the site's own user. TLS via Let's Encrypt (package acme).
package sites

import (
	"bytes"
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strings"
	"text/template"

	"t11n/panel/internal/acme"
	"t11n/panel/internal/sysx"
	"t11n/panel/internal/validate"
)

const (
	Root       = "/srv/sites"
	confDir    = "/etc/nginx/conf.d"
	commonConf = "/etc/nginx/conf.d/t11n-00-common.conf"
)

type Spec struct {
	Name       string   `json:"name"`
	Domains    []string `json:"domains"`
	Type       string   `json:"type"`     // proxy | static | php
	Upstream   string   `json:"upstream"` // proxy: http://127.0.0.1:3000
	Root       string   `json:"root"`     // static/php: sub-path of the site dir
	PHPVersion string   `json:"php_version"`
	SSL        bool     `json:"ssl"`
	ForceHTTPS bool     `json:"force_https"`
	MaxBodyMB  int      `json:"max_body_mb"`
	Email      string   `json:"email,omitempty"` // ACME account (from settings)
}

// upstreamRe forbids whitespace, ; { } and quotes: nothing that could
// close the directive and inject nginx config.
var (
	upstreamRe = regexp.MustCompile(`^https?://[A-Za-z0-9.\-\[\]:]+(/[A-Za-z0-9._~/%-]*)?$`)
	phpRe      = regexp.MustCompile(`^[5-9]\.[0-9]$`)
)

func (s *Spec) Validate() error {
	if err := validate.Name(s.Name); err != nil {
		return err
	}
	if len(s.Domains) == 0 || len(s.Domains) > 20 {
		return errors.New("add 1 to 20 domains")
	}
	for i, d := range s.Domains {
		d = strings.ToLower(strings.TrimSpace(d))
		if err := validate.Domain(d); err != nil {
			return err
		}
		if s.SSL && strings.HasPrefix(d, "*.") {
			return errors.New("wildcard domains need DNS validation, which is not supported yet")
		}
		s.Domains[i] = d
	}
	switch s.Type {
	case "proxy":
		if !upstreamRe.MatchString(s.Upstream) {
			return errors.New("upstream must look like http://127.0.0.1:3000")
		}
	case "static", "php":
		if err := validate.RelPath(s.Root); err != nil {
			return err
		}
		if s.Type == "php" && !phpRe.MatchString(s.PHPVersion) {
			return errors.New("pick a PHP version")
		}
	default:
		return errors.New("type must be proxy, static or php")
	}
	if s.MaxBodyMB <= 0 {
		s.MaxBodyMB = 64
	}
	if s.MaxBodyMB > 10240 {
		return errors.New("max body too large")
	}
	if s.Email != "" {
		if err := validate.Email(s.Email); err != nil {
			return err
		}
	}
	return nil
}

func UserName(site string) string { return "site-" + site }
func Dir(site string) string      { return filepath.Join(Root, site) }
func confPath(site string) string { return filepath.Join(confDir, "t11n-"+site+".conf") }
func poolPath(v, site string) string {
	return filepath.Join("/etc/php", v, "fpm", "pool.d", "t11n-"+site+".conf")
}

const common = `# Managed by T11N Panel.
map $http_upgrade $t11n_connection_upgrade {
    default upgrade;
    ''      close;
}
server_tokens off;
`

var tmpl = template.Must(template.New("site").Parse(`# Managed by T11N Panel. Do not edit: changes are overwritten.
{{- define "body"}}
    client_max_body_size {{.MaxBodyMB}}m;
    access_log /var/log/nginx/t11n-{{.Name}}.access.log;
    error_log  /var/log/nginx/t11n-{{.Name}}.error.log warn;
    {{- if eq .Type "proxy"}}
    location / {
        proxy_pass {{.Upstream}};
        proxy_http_version 1.1;
        proxy_set_header Host $host;
        proxy_set_header X-Real-IP $remote_addr;
        proxy_set_header X-Forwarded-For $proxy_add_x_forwarded_for;
        proxy_set_header X-Forwarded-Proto $scheme;
        proxy_set_header Upgrade $http_upgrade;
        proxy_set_header Connection $t11n_connection_upgrade;
        proxy_read_timeout 300s;
        proxy_buffering on;
    }
    {{- else}}
    root {{.DocRoot}};
    index {{if eq .Type "php"}}index.php {{end}}index.html index.htm;
    location ~ /\.(?!well-known) { deny all; }
    location ~* \.(?:css|js|mjs|woff2?|ttf|svg|png|jpe?g|gif|webp|avif|ico)$ {
        expires 30d;
        access_log off;
        try_files $uri =404;
    }
    {{- if eq .Type "php"}}
    location / { try_files $uri $uri/ /index.php?$query_string; }
    location ~ \.php$ {
        include snippets/fastcgi-php.conf;
        fastcgi_pass unix:/run/php/t11n-{{.Name}}.sock;
    }
    {{- else}}
    location / { try_files $uri $uri/ =404; }
    {{- end}}
    {{- end}}
    gzip on;
    gzip_types text/plain text/css application/json application/javascript text/xml application/xml image/svg+xml;
{{- end}}
server {
    listen 80;
    listen [::]:80;
    server_name {{.ServerNames}};
    location ^~ /.well-known/acme-challenge/ {
        root /var/lib/t11n-acme;
        default_type text/plain;
    }
    {{- if and .HasCert .ForceHTTPS}}
    location / { return 301 https://$host$request_uri; }
    {{- else}}{{template "body" .}}{{end}}
}
{{- if .HasCert}}
server {
    listen 443 ssl http2;
    listen [::]:443 ssl http2;
    server_name {{.ServerNames}};
    ssl_certificate     {{.CertDir}}/fullchain.pem;
    ssl_certificate_key {{.CertDir}}/privkey.pem;
    ssl_protocols TLSv1.2 TLSv1.3;
    ssl_session_cache shared:t11n_ssl:10m;
    ssl_session_timeout 1d;
    {{- if .ForceHTTPS}}
    add_header Strict-Transport-Security "max-age=31536000" always;
    {{- end}}
    location ^~ /.well-known/acme-challenge/ {
        root /var/lib/t11n-acme;
        default_type text/plain;
    }{{template "body" .}}
}
{{- end}}
`))

type view struct {
	Spec
	ServerNames string
	DocRoot     string
	HasCert     bool
	CertDir     string
}

func render(s Spec, hasCert bool) ([]byte, error) {
	v := view{Spec: s, ServerNames: strings.Join(s.Domains, " "), HasCert: hasCert, CertDir: acme.CertDir(s.Name)}
	v.DocRoot = filepath.Join(Dir(s.Name), s.Root)
	var b bytes.Buffer
	err := tmpl.Execute(&b, v)
	return b.Bytes(), err
}

const poolTmpl = `; Managed by T11N Panel.
[t11n-%[1]s]
user = %[2]s
group = %[2]s
listen = /run/php/t11n-%[1]s.sock
listen.owner = www-data
listen.group = www-data
listen.mode = 0660
pm = ondemand
pm.max_children = 8
pm.process_idle_timeout = 20s
pm.max_requests = 500
php_admin_value[open_basedir] = %[3]s/:/tmp/:/usr/share/php/
php_admin_value[upload_max_filesize] = %[4]dM
php_admin_value[post_max_size] = %[4]dM
php_admin_flag[expose_php] = off
`

func NginxInstalled() bool { return sysx.IsFile("/usr/sbin/nginx") }

func InstallNginx(ctx context.Context, log sysx.LogFunc) error {
	if err := sysx.AptInstall(ctx, log, "nginx"); err != nil {
		return err
	}
	return sysx.Systemctl(ctx, "enable", "--now", "nginx")
}

func Reload(ctx context.Context) error {
	if out, err := sysx.Combined(ctx, sysx.Opts{}, "nginx", "-t"); err != nil {
		return fmt.Errorf("nginx config test failed: %s", strings.TrimSpace(string(out)))
	}
	return sysx.Systemctl(ctx, "reload", "nginx")
}

// writeConf writes the vhost, tests nginx, and restores the old file on failure.
func writeConf(ctx context.Context, s Spec, hasCert bool) error {
	conf, err := render(s, hasCert)
	if err != nil {
		return err
	}
	path := confPath(s.Name)
	old, oldErr := os.ReadFile(path)
	if err := sysx.WriteFile(path, conf, 0o644, -1, -1); err != nil {
		return err
	}
	if err := Reload(ctx); err != nil {
		if oldErr == nil {
			sysx.WriteFile(path, old, 0o644, -1, -1)
		} else {
			os.Remove(path)
		}
		Reload(ctx)
		return err
	}
	return nil
}

const defaultPage = `<!doctype html><html lang="en"><head><meta charset="utf-8"><meta name="viewport" content="width=device-width,initial-scale=1"><title>%[1]s</title>
<style>body{margin:0;min-height:100vh;display:grid;place-items:center;font-family:system-ui,-apple-system,Segoe UI,Roboto,sans-serif;background:#0b0d12;color:#e6e8ee}
main{text-align:center;padding:2rem}h1{font-size:1.75rem;margin:.75rem 0 .25rem}p{color:#8b93a7;margin:0}
.mark{width:56px;height:56px;border-radius:14px;margin:0 auto;background:linear-gradient(135deg,#6366f1,#22d3ee);display:grid;place-items:center;font-weight:700;font-size:26px;color:#fff}</style></head>
<body><main><div class="mark">t</div><h1>%[1]s is live</h1><p>Upload your files to %[2]s</p></main></body></html>
`

// Apply creates/updates the site. If SSL is requested and no certificate
// exists yet, it is obtained after the plain-HTTP vhost is live.
func Apply(ctx context.Context, s Spec, log sysx.LogFunc) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if !NginxInstalled() {
		return errors.New("nginx is not installed")
	}
	if err := sysx.WriteFile(commonConf, []byte(common), 0o644, -1, -1); err != nil {
		return err
	}
	if err := os.MkdirAll(filepath.Join(acme.Webroot, ".well-known", "acme-challenge"), 0o755); err != nil {
		return err
	}
	if s.Type != "proxy" {
		dir := Dir(s.Name)
		u, err := sysx.EnsureSystemUser(ctx, UserName(s.Name), dir)
		if err != nil {
			return err
		}
		os.MkdirAll(Root, 0o755)
		if err := sysx.MkdirOwned(dir, 0o755, u.UID, u.GID); err != nil {
			return err
		}
		doc := filepath.Join(dir, s.Root)
		if err := sysx.MkdirOwned(doc, 0o755, u.UID, u.GID); err != nil {
			return err
		}
		if ents, _ := os.ReadDir(doc); len(ents) == 0 {
			page := fmt.Sprintf(defaultPage, s.Domains[0], doc)
			sysx.WriteFile(filepath.Join(doc, "index.html"), []byte(page), 0o644, u.UID, u.GID)
		}
		if err := applyPool(ctx, s, u); err != nil {
			return err
		}
	} else {
		removePools(ctx, s.Name, "")
	}

	hasCert := s.SSL && acme.HasCert(s.Name, s.Domains)
	log("▸ Writing nginx config")
	if err := writeConf(ctx, s, hasCert); err != nil {
		return err
	}
	if s.SSL && !hasCert {
		if err := acme.Obtain(ctx, s.Name, s.Email, s.Domains, log); err != nil {
			return err
		}
		log("▸ Enabling HTTPS")
		if err := writeConf(ctx, s, true); err != nil {
			return err
		}
	}
	log("✓ Site " + s.Name + " is live")
	return nil
}

func applyPool(ctx context.Context, s Spec, u sysx.User) error {
	if s.Type != "php" {
		removePools(ctx, s.Name, "")
		return nil
	}
	if !sysx.IsFile("/usr/sbin/php-fpm" + s.PHPVersion) {
		return fmt.Errorf("PHP %s is not installed (Runtimes → PHP)", s.PHPVersion)
	}
	removePools(ctx, s.Name, s.PHPVersion)
	pool := fmt.Sprintf(poolTmpl, s.Name, u.Name, Dir(s.Name), s.MaxBodyMB)
	if err := sysx.WriteFile(poolPath(s.PHPVersion, s.Name), []byte(pool), 0o644, -1, -1); err != nil {
		return err
	}
	svc := "php" + s.PHPVersion + "-fpm"
	if out, err := sysx.Combined(ctx, sysx.Opts{}, "/usr/sbin/php-fpm"+s.PHPVersion, "-t"); err != nil {
		os.Remove(poolPath(s.PHPVersion, s.Name))
		return fmt.Errorf("php-fpm config test failed: %s", strings.TrimSpace(string(out)))
	}
	sysx.Systemctl(ctx, "enable", svc)
	return sysx.Systemctl(ctx, "reload-or-restart", svc)
}

// removePools deletes the site's pool from every PHP version except keep.
func removePools(ctx context.Context, site, keep string) {
	matches, _ := filepath.Glob(filepath.Join("/etc/php", "*", "fpm", "pool.d", "t11n-"+site+".conf"))
	for _, m := range matches {
		v := strings.Split(m, string(filepath.Separator))[3]
		if v == keep {
			continue
		}
		os.Remove(m)
		sysx.Systemctl(ctx, "reload-or-restart", "php"+v+"-fpm")
	}
}

// IssueCert forces a new certificate (e.g. after DNS was fixed).
func IssueCert(ctx context.Context, s Spec, log sysx.LogFunc) error {
	if err := s.Validate(); err != nil {
		return err
	}
	if err := acme.Obtain(ctx, s.Name, s.Email, s.Domains, log); err != nil {
		return err
	}
	s.SSL = true
	return writeConf(ctx, s, true)
}

func Delete(ctx context.Context, name string, purge bool) error {
	if err := validate.Name(name); err != nil {
		return err
	}
	os.Remove(confPath(name))
	removePools(ctx, name, "")
	if NginxInstalled() {
		Reload(ctx)
	}
	acme.Remove(name)
	if purge {
		if err := os.RemoveAll(Dir(name)); err != nil {
			return err
		}
		return sysx.DeleteUser(ctx, UserName(name))
	}
	return nil
}

type CertInfo struct {
	Site     string `json:"site"`
	NotAfter string `json:"not_after"`
}

func Certs() map[string]acme.Meta {
	res := map[string]acme.Meta{}
	ents, _ := os.ReadDir(acme.CertRoot)
	for _, e := range ents {
		if m, err := acme.ReadMeta(e.Name()); err == nil {
			res[e.Name()] = m
		}
	}
	return res
}
