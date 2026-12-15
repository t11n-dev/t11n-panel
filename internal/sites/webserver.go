package sites

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"text/template"

	"t11n/panel/internal/sysx"
)

// Server is the web server serving the sites. Only one may be installed:
// both want ports 80 and 443.
type Server string

const (
	None   Server = ""
	Nginx  Server = "nginx"
	Apache Server = "apache"
)

const (
	nginxConfDir   = "/etc/nginx/conf.d"
	nginxCommon    = "/etc/nginx/conf.d/t11n-00-common.conf"
	apacheAvail    = "/etc/apache2/sites-available"
	apacheEnabled  = "/etc/apache2/sites-enabled"
	apacheCommon   = "/etc/apache2/conf-available/t11n.conf"
	apacheCommonOn = "/etc/apache2/conf-enabled/t11n.conf"
)

// Active returns the installed web server.
func Active() Server {
	switch {
	case sysx.IsFile("/usr/sbin/nginx"):
		return Nginx
	case sysx.IsFile("/usr/sbin/apache2"):
		return Apache
	}
	return None
}

func service(w Server) string {
	if w == Apache {
		return "apache2"
	}
	return "nginx"
}

// Status reports what is installed and whether it runs.
func Status(ctx context.Context) (Server, bool) {
	w := Active()
	if w == None {
		return None, false
	}
	return w, sysx.Systemctl(ctx, "is-active", "--quiet", service(w)) == nil
}

func confPath(w Server, site string) string {
	if w == Apache {
		return filepath.Join(apacheAvail, "t11n-"+site+".conf")
	}
	return filepath.Join(nginxConfDir, "t11n-"+site+".conf")
}

func removeConf(w Server, site string) {
	os.Remove(confPath(w, site))
	if w == Apache {
		os.Remove(filepath.Join(apacheEnabled, "t11n-"+site+".conf"))
	}
}

// LogFile is the access or error log of a site.
func LogFile(site, kind string) string {
	if Active() == Apache {
		return "/var/log/apache2/t11n-" + site + "." + kind + ".log"
	}
	return "/var/log/nginx/t11n-" + site + "." + kind + ".log"
}

// Install installs nginx or Apache. The other must not be installed.
func Install(ctx context.Context, w Server, log sysx.LogFunc) error {
	if cur := Active(); cur != None && cur != w {
		return fmt.Errorf("%s is already installed: remove it first (only one web server can use ports 80/443)", cur)
	}
	switch w {
	case Nginx:
		if err := sysx.AptInstall(ctx, log, "nginx"); err != nil {
			return err
		}
		os.Remove("/etc/nginx/sites-enabled/default")
	case Apache:
		if err := sysx.AptInstall(ctx, log, "apache2"); err != nil {
			return err
		}
		mods := []string{"proxy", "proxy_http", "proxy_wstunnel", "proxy_fcgi", "ssl", "headers", "rewrite", "expires", "setenvif", "http2"}
		if err := sysx.Run(ctx, sysx.Opts{}, log, "a2enmod", append([]string{"-q"}, mods...)...); err != nil {
			return err
		}
		sysx.Run(ctx, sysx.Opts{}, log, "a2dissite", "-q", "000-default")
	default:
		return errors.New("unknown web server")
	}
	if err := writeCommon(ctx, w); err != nil {
		return err
	}
	if err := sysx.Systemctl(ctx, "enable", "--now", service(w)); err != nil {
		return err
	}
	return Reload(ctx)
}

// Uninstall removes the web server package. Site configs stay in the panel
// and are written again for whichever server is installed next.
func Uninstall(ctx context.Context, w Server, log sysx.LogFunc) error {
	sysx.Systemctl(ctx, "disable", "--now", service(w))
	dir := nginxConfDir
	if w == Apache {
		dir = apacheAvail
	}
	if m, _ := filepath.Glob(filepath.Join(dir, "t11n-*.conf")); len(m) > 0 {
		for _, f := range m {
			os.Remove(f)
			os.Remove(filepath.Join(apacheEnabled, filepath.Base(f)))
		}
	}
	if w == Apache {
		return sysx.AptPurge(ctx, log, "apache2", "apache2-bin", "apache2-data", "apache2-utils")
	}
	return sysx.AptPurge(ctx, log, "nginx", "nginx-common", "nginx-core")
}

const nginxCommonConf = `# Managed by T11N Panel.
map $http_upgrade $t11n_connection_upgrade {
    default upgrade;
    ''      close;
}
server_tokens off;
`

const apacheCommonConf = `# Managed by T11N Panel.
ServerTokens Prod
ServerSignature Off
Alias /.well-known/acme-challenge/ /var/lib/t11n-acme/.well-known/acme-challenge/
<Directory /var/lib/t11n-acme/>
    Options None
    AllowOverride None
    Require all granted
</Directory>
`

func writeCommon(ctx context.Context, w Server) error {
	if w == Apache {
		if err := sysx.WriteFile(apacheCommon, []byte(apacheCommonConf), 0o644, -1, -1); err != nil {
			return err
		}
		os.Remove(apacheCommonOn)
		return os.Symlink("../conf-available/t11n.conf", apacheCommonOn)
	}
	return sysx.WriteFile(nginxCommon, []byte(nginxCommonConf), 0o644, -1, -1)
}

// Reload tests the configuration and reloads the active web server.
func Reload(ctx context.Context) error {
	w := Active()
	var out []byte
	var err error
	switch w {
	case None:
		return nil
	case Apache:
		out, err = sysx.Combined(ctx, sysx.Opts{}, "apache2ctl", "configtest")
	default:
		out, err = sysx.Combined(ctx, sysx.Opts{}, "nginx", "-t")
	}
	if err != nil {
		return fmt.Errorf("%s config test failed: %s", w, strings.TrimSpace(string(out)))
	}
	return sysx.Systemctl(ctx, "reload", service(w))
}

// writeConf writes the vhost, tests the server, and restores the old file on failure.
func writeConf(ctx context.Context, w Server, s Spec, hasCert bool) error {
	conf, err := render(w, s, hasCert)
	if err != nil {
		return err
	}
	path := confPath(w, s.Name)
	old, oldErr := os.ReadFile(path)
	if err := sysx.WriteFile(path, conf, 0o644, -1, -1); err != nil {
		return err
	}
	if w == Apache {
		link := filepath.Join(apacheEnabled, "t11n-"+s.Name+".conf")
		if _, err := os.Lstat(link); err != nil {
			os.Symlink("../sites-available/t11n-"+s.Name+".conf", link)
		}
	}
	if err := Reload(ctx); err != nil {
		if oldErr == nil {
			sysx.WriteFile(path, old, 0o644, -1, -1)
		} else {
			removeConf(w, s.Name)
		}
		Reload(ctx)
		return err
	}
	return nil
}

var apacheTmpl = template.Must(template.New("apache").Parse(`# Managed by T11N Panel. Do not edit: changes are overwritten.
{{- define "body"}}
    LimitRequestBody {{.BodyBytes}}
    ErrorLog ${APACHE_LOG_DIR}/t11n-{{.Name}}.error.log
    CustomLog ${APACHE_LOG_DIR}/t11n-{{.Name}}.access.log combined
    {{- if eq .Type "proxy"}}
    ProxyPreserveHost On
    ProxyTimeout 300
    ProxyPass /.well-known/acme-challenge/ !
    RewriteEngine On
    RewriteCond %{HTTP:Upgrade} =websocket [NC]
    RewriteRule ^/?(.*) {{.WSUpstream}}/$1 [P,L]
    ProxyPass / {{.UpstreamSlash}}
    ProxyPassReverse / {{.UpstreamSlash}}
    {{- else}}
    DocumentRoot {{.DocRoot}}
    DirectoryIndex {{if eq .Type "php"}}index.php {{end}}index.html index.htm
    <Directory {{.DocRoot}}>
        Options -Indexes +FollowSymLinks
        AllowOverride All
        Require all granted
    </Directory>
    <DirectoryMatch "/\.(?!well-known)">
        Require all denied
    </DirectoryMatch>
    {{- if eq .Type "php"}}
    <FilesMatch \.php$>
        SetHandler "proxy:unix:/run/php/t11n-{{.Name}}.sock|fcgi://localhost"
    </FilesMatch>
    {{- end}}
    <IfModule mod_expires.c>
        ExpiresActive On
        ExpiresByType text/css "access plus 30 days"
        ExpiresByType application/javascript "access plus 30 days"
        ExpiresByType image/webp "access plus 30 days"
        ExpiresByType image/png "access plus 30 days"
        ExpiresByType image/jpeg "access plus 30 days"
        ExpiresByType image/svg+xml "access plus 30 days"
    </IfModule>
    {{- end}}
{{- end}}
<VirtualHost *:80>
    ServerName {{index .Domains 0}}
    {{- if .Aliases}}
    ServerAlias {{.Aliases}}
    {{- end}}
    {{- if and .HasCert .ForceHTTPS}}
    RewriteEngine On
    RewriteCond %{REQUEST_URI} !^/\.well-known/acme-challenge/
    RewriteRule ^ https://%{HTTP_HOST}%{REQUEST_URI} [R=301,L]
    {{- else}}
    {{- if eq .Type "proxy"}}
    RequestHeader set X-Forwarded-Proto "http"
    {{- end}}{{template "body" .}}{{end}}
</VirtualHost>
{{- if .HasCert}}
<VirtualHost *:443>
    ServerName {{index .Domains 0}}
    {{- if .Aliases}}
    ServerAlias {{.Aliases}}
    {{- end}}
    Protocols h2 http/1.1
    SSLEngine on
    SSLCertificateFile {{.CertDir}}/fullchain.pem
    SSLCertificateKeyFile {{.CertDir}}/privkey.pem
    SSLProtocol -all +TLSv1.2 +TLSv1.3
    {{- if .ForceHTTPS}}
    Header always set Strict-Transport-Security "max-age=31536000"
    {{- end}}
    {{- if eq .Type "proxy"}}
    RequestHeader set X-Forwarded-Proto "https"
    {{- end}}{{template "body" .}}
</VirtualHost>
{{- end}}
`))
