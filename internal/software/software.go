// Package software is the App Store: everything the panel can install on
// demand. A fresh server has only the panel; the user picks a web server
// (nginx OR Apache), databases, mail, FTP, phpMyAdmin, … Every package the
// panel installs is recorded (sysx.Track) so the uninstaller removes it.
package software

import (
	"context"
	"errors"
	"slices"
	"strconv"
	"strings"

	"t11n/panel/internal/dbs"
	"t11n/panel/internal/docker"
	"t11n/panel/internal/firewall"
	"t11n/panel/internal/ftp"
	"t11n/panel/internal/mail"
	"t11n/panel/internal/pma"
	"t11n/panel/internal/sites"
	"t11n/panel/internal/sshx"
	"t11n/panel/internal/sysx"
)

type Item struct {
	ID        string   `json:"id"`
	Title     string   `json:"title"`
	Category  string   `json:"category"` // web | database | mail | tools | security
	Installed bool     `json:"installed"`
	Running   bool     `json:"running"`
	Version   string   `json:"version,omitempty"`
	Service   string   `json:"service,omitempty"`
	Requires  []string `json:"requires,omitempty"`  // ids that must be installed first
	Conflicts []string `json:"conflicts,omitempty"` // ids that cannot be installed together
	Ports     []string `json:"ports,omitempty"`     // opened in the firewall
	Page      string   `json:"page,omitempty"`      // panel page that manages it
	Removable bool     `json:"removable"`
}

func active(ctx context.Context, svc string) bool {
	return sysx.Systemctl(ctx, "is-active", "--quiet", svc) == nil
}

func pkgVersion(ctx context.Context, pkg string) string {
	out, err := sysx.Output(ctx, sysx.Opts{}, "dpkg-query", "-W", "-f", "${Version}", pkg)
	if err != nil {
		return ""
	}
	v := strings.TrimSpace(string(out))
	if i := strings.IndexAny(v, "-+~"); i > 0 {
		v = v[:i]
	}
	if i := strings.Index(v, ":"); i >= 0 {
		v = v[i+1:]
	}
	return v
}

// List returns the catalog with live state.
func List(ctx context.Context) []Item {
	web, webUp := sites.Status(ctx)
	items := []Item{
		{ID: "nginx", Title: "Nginx", Category: "web", Installed: web == sites.Nginx, Running: web == sites.Nginx && webUp, Service: "nginx", Conflicts: []string{"apache"}, Ports: []string{"80", "443"}, Page: "/sites"},
		{ID: "apache", Title: "Apache", Category: "web", Installed: web == sites.Apache, Running: web == sites.Apache && webUp, Service: "apache2", Conflicts: []string{"nginx"}, Ports: []string{"80", "443"}, Page: "/sites"},
	}
	for _, e := range dbs.Engines(ctx) {
		svc := map[string]string{"mariadb": "mariadb", "postgresql": "postgresql", "redis": "redis-server"}[e.Name]
		items = append(items, Item{ID: e.Name, Title: e.Title, Category: "database", Installed: e.Installed, Running: e.Running, Service: svc, Page: "/databases"})
	}
	ps := pma.Get()
	items = append(items, Item{ID: "phpmyadmin", Title: "phpMyAdmin", Category: "database", Installed: ps.Installed, Running: ps.Installed && webUp, Version: ps.Version,
		Requires: []string{"web", "mariadb"}, Ports: []string{strconv.Itoa(pma.Port)}, Page: "/databases"})
	ds := docker.GetStatus(ctx)
	items = append(items, Item{ID: "docker", Title: "Docker", Category: "tools", Installed: ds.Installed, Running: ds.Running, Version: ds.Version, Service: "docker", Page: "/docker"})
	mi := mail.Installed()
	items = append(items, Item{ID: "mail", Title: "Mail server", Category: "mail", Installed: mi, Running: mi && active(ctx, "postfix") && active(ctx, "dovecot"), Version: pkgVersion(ctx, "postfix"), Service: "postfix",
		Ports: []string{"25", "465", "587", "143", "993", "110", "995"}, Page: "/mail"})
	fi := ftp.Installed()
	items = append(items, Item{ID: "ftp", Title: "FTP server", Category: "tools", Installed: fi, Running: fi && ftp.Running(ctx), Version: pkgVersion(ctx, "pure-ftpd"), Service: "pure-ftpd", Ports: ftp.Ports, Page: "/users?tab=ftp"})
	sc := sshx.Get(ctx)
	items = append(items, Item{ID: "ssh", Title: "OpenSSH server", Category: "security", Installed: sc.Installed, Running: sc.Running, Version: pkgVersion(ctx, "openssh-server"), Page: "/users?tab=ssh"})
	items = append(items, Item{ID: "ufw", Title: "UFW firewall", Category: "security", Installed: firewall.Installed(), Running: firewall.Installed() && active(ctx, "ufw"), Version: pkgVersion(ctx, "ufw"), Page: "/firewall"})
	f2b := sysx.IsFile("/usr/bin/fail2ban-client")
	items = append(items, Item{ID: "fail2ban", Title: "Fail2ban", Category: "security", Installed: f2b, Running: f2b && active(ctx, "fail2ban"), Version: pkgVersion(ctx, "fail2ban"), Service: "fail2ban"})
	git := sysx.IsFile("/usr/bin/git")
	items = append(items, Item{ID: "buildtools", Title: "Git & build tools", Category: "tools", Installed: git && sysx.IsFile("/usr/bin/make"), Version: pkgVersion(ctx, "git")})
	for i := range items {
		it := &items[i]
		if it.Version == "" && it.Installed {
			switch it.ID {
			case "nginx", "apache", "mariadb", "postgresql", "redis":
				it.Version = pkgVersion(ctx, map[string]string{"nginx": "nginx", "apache": "apache2", "mariadb": "mariadb-server", "postgresql": "postgresql", "redis": "redis-server"}[it.ID])
			}
		}
		it.Removable = it.ID != "ssh" // removing sshd could lock the owner out
	}
	return items
}

func find(items []Item, id string) (Item, bool) {
	i := slices.IndexFunc(items, func(x Item) bool { return x.ID == id })
	if i < 0 {
		return Item{}, false
	}
	return items[i], true
}

// Params carries the extra input some items need.
type Params struct {
	ID         string `json:"id"`
	Hostname   string `json:"hostname,omitempty"`    // mail
	PHPVersion string `json:"php_version,omitempty"` // phpmyadmin
	Purge      bool   `json:"purge,omitempty"`       // also delete data
	ServerIP   string `json:"server_ip,omitempty"`
}

// PHPInstaller lets the agent provide PHP (runtime registry) to phpMyAdmin.
type PHPInstaller func(ctx context.Context, log sysx.LogFunc) (string, error)

// Install installs one item and opens its ports if the firewall is on.
func Install(ctx context.Context, p Params, php PHPInstaller, log sysx.LogFunc) error {
	items := List(ctx)
	it, ok := find(items, p.ID)
	if !ok {
		return errors.New("unknown item")
	}
	for _, c := range it.Conflicts {
		if o, _ := find(items, c); o.Installed {
			return errors.New(o.Title + " is installed: remove it first (only one web server can use ports 80/443)")
		}
	}
	var err error
	switch p.ID {
	case "nginx":
		err = sites.Install(ctx, sites.Nginx, log)
	case "apache":
		err = sites.Install(ctx, sites.Apache, log)
	case "mariadb", "postgresql", "redis":
		err = dbs.Install(ctx, p.ID, log)
	case "phpmyadmin":
		if sites.Active() == sites.None {
			return errors.New("install a web server (Nginx or Apache) first")
		}
		if !dbInstalled(items, "mariadb") {
			log("▸ phpMyAdmin needs MariaDB: installing it")
			if err := dbs.Install(ctx, "mariadb", log); err != nil {
				return err
			}
		}
		v := p.PHPVersion
		if v == "" {
			if v, err = php(ctx, log); err != nil {
				return err
			}
		}
		err = pma.Install(ctx, v, log)
	case "docker":
		err = docker.Install(ctx, log)
	case "mail":
		err = mail.Install(ctx, p.Hostname, p.ServerIP, log)
	case "ftp":
		err = ftp.Install(ctx, log)
	case "ssh":
		err = sshx.Install(ctx, log)
	case "ufw":
		err = firewall.Install(ctx, log)
	case "fail2ban":
		if err = sysx.AptInstall(ctx, log, "fail2ban"); err == nil {
			conf := "# Managed by T11N Panel.\n[sshd]\nenabled = true\nbackend = systemd\nmaxretry = 5\nbantime = 1h\n"
			sysx.WriteFile("/etc/fail2ban/jail.d/t11n.local", []byte(conf), 0o644, -1, -1)
			sysx.Systemctl(ctx, "enable", "fail2ban")
			err = sysx.Systemctl(ctx, "restart", "fail2ban")
		}
	case "buildtools":
		err = sysx.AptInstall(ctx, log, "git", "build-essential", "pkg-config", "unzip", "zip")
	}
	if err != nil {
		return err
	}
	if len(it.Ports) > 0 {
		firewall.Open(ctx, it.Ports...)
	}
	if p.ID == "nginx" || p.ID == "apache" {
		if pma.Installed() {
			log("▸ Moving phpMyAdmin to the new web server")
			if err := pma.Reapply(ctx); err != nil {
				log("!! phpMyAdmin: " + err.Error())
			}
		}
	}
	return nil
}

func dbInstalled(items []Item, id string) bool {
	it, _ := find(items, id)
	return it.Installed
}

// Uninstall removes an item and its packages.
func Uninstall(ctx context.Context, p Params, log sysx.LogFunc) error {
	items := List(ctx)
	it, ok := find(items, p.ID)
	if !ok {
		return errors.New("unknown item")
	}
	if !it.Removable {
		return errors.New(it.Title + " cannot be removed from the panel")
	}
	var err error
	switch p.ID {
	case "nginx":
		err = sites.Uninstall(ctx, sites.Nginx, log)
	case "apache":
		err = sites.Uninstall(ctx, sites.Apache, log)
	case "mariadb", "postgresql", "redis":
		if p.ID == "mariadb" && pma.Installed() {
			return errors.New("remove phpMyAdmin first")
		}
		err = dbs.Uninstall(ctx, p.ID, p.Purge, log)
	case "phpmyadmin":
		err = pma.Uninstall(ctx)
	case "docker":
		err = docker.Uninstall(ctx, log)
	case "mail":
		err = mail.Uninstall(ctx, log)
	case "ftp":
		err = ftp.Uninstall(ctx, log)
	case "ufw":
		err = firewall.Uninstall(ctx, log)
	case "fail2ban":
		sysx.Systemctl(ctx, "disable", "--now", "fail2ban")
		err = sysx.AptPurge(ctx, log, "fail2ban")
	case "buildtools":
		err = sysx.AptPurge(ctx, log, "build-essential", "pkg-config")
	}
	if err != nil {
		return err
	}
	if len(it.Ports) > 0 && p.ID != "nginx" && p.ID != "apache" {
		firewall.Close(ctx, it.Ports...)
	}
	return nil
}
