package sites

import (
	"context"
	"fmt"
	"os"
	"path/filepath"

	"t11n/panel/internal/sysx"
)

// Tool is a PHP web tool (phpMyAdmin, …) served on its own HTTPS port with a
// self-signed certificate, on whichever web server is installed.
type Tool struct {
	Name       string // config/pool name, e.g. "phpmyadmin"
	Port       int
	DocRoot    string
	PHPVersion string
	User       string // system user running the PHP pool
}

const toolSSL = "/etc/t11n/ssl"

func toolConf(w Server, name string) string {
	if w == Apache {
		return filepath.Join(apacheAvail, "t11n-tool-"+name+".conf")
	}
	return filepath.Join(nginxConfDir, "t11n-tool-"+name+".conf")
}

func toolCert(ctx context.Context) (string, string, error) {
	c, k := toolSSL+"/tools.crt", toolSSL+"/tools.key"
	if sysx.IsFile(c) {
		return c, k, nil
	}
	if err := os.MkdirAll(toolSSL, 0o755); err != nil {
		return "", "", err
	}
	host, _ := os.Hostname()
	err := sysx.Run(ctx, sysx.Opts{}, nil, "openssl", "req", "-x509", "-newkey", "rsa:2048", "-nodes", "-days", "3650",
		"-subj", "/CN="+host, "-keyout", k, "-out", c)
	os.Chmod(k, 0o600)
	return c, k, err
}

// ApplyTool writes the PHP-FPM pool and the vhost for a tool.
func ApplyTool(ctx context.Context, t Tool) error {
	w := Active()
	if w == None {
		return fmt.Errorf("install nginx or Apache first")
	}
	u, err := sysx.LookupUser(t.User)
	if err != nil {
		return err
	}
	pool := fmt.Sprintf(poolTmpl, "tool-"+t.Name, u.Name, t.DocRoot, 256) +
		"php_admin_value[open_basedir] = " + t.DocRoot + "/:/tmp/:/usr/share/php/:/var/lib/t11n-tools/\n"
	pp := poolPath(t.PHPVersion, "tool-"+t.Name)
	if err := sysx.WriteFile(pp, []byte(pool), 0o644, -1, -1); err != nil {
		return err
	}
	svc := "php" + t.PHPVersion + "-fpm"
	sock := "/run/php/t11n-tool-" + t.Name + ".sock"
	if err := reloadFPM(ctx, svc, sock); err != nil {
		return err
	}
	cert, key, err := toolCert(ctx)
	if err != nil {
		return err
	}
	var conf string
	if w == Apache {
		conf = fmt.Sprintf(`# Managed by T11N Panel.
Listen %[1]d
<VirtualHost *:%[1]d>
    SSLEngine on
    SSLCertificateFile %[2]s
    SSLCertificateKeyFile %[3]s
    DocumentRoot %[4]s
    DirectoryIndex index.php
    <Directory %[4]s>
        Options -Indexes
        AllowOverride None
        Require all granted
    </Directory>
    <DirectoryMatch "%[4]s/(libraries|setup|templates|tmp|vendor)">
        Require all denied
    </DirectoryMatch>
    <FilesMatch \.php$>
        SetHandler "proxy:unix:%[5]s|fcgi://localhost"
    </FilesMatch>
    LimitRequestBody 268435456
</VirtualHost>
`, t.Port, cert, key, t.DocRoot, sock)
	} else {
		conf = fmt.Sprintf(`# Managed by T11N Panel.
server {
    listen %[1]d ssl;
    listen [::]:%[1]d ssl;
    ssl_certificate     %[2]s;
    ssl_certificate_key %[3]s;
    root %[4]s;
    index index.php;
    client_max_body_size 256m;
    location ~ ^/(libraries|setup|templates|tmp|vendor)/ { deny all; }
    location ~ /\. { deny all; }
    location / { try_files $uri $uri/ =404; }
    location ~ \.php$ {
        try_files $uri =404;
        include fastcgi_params;
        fastcgi_param SCRIPT_FILENAME $document_root$fastcgi_script_name;
        fastcgi_param HTTPS on;
        fastcgi_pass unix:%[5]s;
    }
}
`, t.Port, cert, key, t.DocRoot, sock)
	}
	path := toolConf(w, t.Name)
	if err := sysx.WriteFile(path, []byte(conf), 0o644, -1, -1); err != nil {
		return err
	}
	if w == Apache {
		link := filepath.Join(apacheEnabled, "t11n-tool-"+t.Name+".conf")
		if _, err := os.Lstat(link); err != nil {
			os.Symlink("../sites-available/t11n-tool-"+t.Name+".conf", link)
		}
	}
	if err := Reload(ctx); err != nil {
		RemoveTool(ctx, t.Name)
		return err
	}
	return nil
}

// RemoveTool deletes the vhost and pool of a tool.
func RemoveTool(ctx context.Context, name string) {
	for _, w := range []Server{Nginx, Apache} {
		os.Remove(toolConf(w, name))
	}
	os.Remove(filepath.Join(apacheEnabled, "t11n-tool-"+name+".conf"))
	removePools(ctx, "tool-"+name, "")
	Reload(ctx)
}
