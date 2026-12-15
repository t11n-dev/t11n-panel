// Package dbs installs and administers MariaDB, PostgreSQL and Redis.
// Identifiers and passwords are restricted by package validate, so the SQL
// built here never contains user-controlled quoting.
package dbs

import (
	"context"
	"errors"
	"fmt"
	"os"
	"regexp"
	"strconv"
	"strings"

	"t11n/panel/internal/sysx"
	"t11n/panel/internal/validate"
)

type Engine struct {
	Name      string `json:"name"` // mariadb | postgresql | redis
	Title     string `json:"title"`
	Installed bool   `json:"installed"`
	Running   bool   `json:"running"`
	Version   string `json:"version"`
	Port      int    `json:"port"`
}

type engineDef struct {
	title, service, bin string
	pkgs                []string
	port                int
	versionArgs         []string
}

var engines = map[string]engineDef{
	"mariadb":    {"MariaDB", "mariadb", "/usr/bin/mariadb", []string{"mariadb-server", "mariadb-client"}, 3306, []string{"--version"}},
	"postgresql": {"PostgreSQL", "postgresql", "/usr/bin/psql", []string{"postgresql", "postgresql-contrib"}, 5432, []string{"--version"}},
	"redis":      {"Redis", "redis-server", "/usr/bin/redis-server", []string{"redis-server"}, 6379, []string{"--version"}},
}

var order = []string{"mariadb", "postgresql", "redis"}

func def(name string) (engineDef, error) {
	d, ok := engines[name]
	if !ok {
		return d, fmt.Errorf("unknown engine %q", name)
	}
	return d, nil
}

var versionRes = []*regexp.Regexp{regexp.MustCompile(`(\d+\.\d+\.\d+)-MariaDB`), regexp.MustCompile(`\b\d+(\.\d+)+`)}

// shortVersion extracts "10.11.14" from a --version line.
func shortVersion(s string) string {
	if m := versionRes[0].FindStringSubmatch(s); m != nil {
		return m[1]
	}
	return versionRes[1].FindString(s)
}

func Engines(ctx context.Context) []Engine {
	var out []Engine
	for _, n := range order {
		d := engines[n]
		e := Engine{Name: n, Title: d.title, Installed: sysx.IsFile(d.bin), Port: d.port}
		if e.Installed {
			e.Running = sysx.Systemctl(ctx, "is-active", "--quiet", d.service) == nil
			if b, err := sysx.Output(ctx, sysx.Opts{}, d.bin, d.versionArgs...); err == nil {
				e.Version = shortVersion(string(b))
			}
		}
		out = append(out, e)
	}
	return out
}

func Install(ctx context.Context, name string, log sysx.LogFunc) error {
	d, err := def(name)
	if err != nil {
		return err
	}
	if err := sysx.AptInstall(ctx, log, d.pkgs...); err != nil {
		return err
	}
	return sysx.Systemctl(ctx, "enable", "--now", d.service)
}

// Uninstall removes the engine. With purge the data directory is deleted too.
func Uninstall(ctx context.Context, name string, purge bool, log sysx.LogFunc) error {
	d, err := def(name)
	if err != nil {
		return err
	}
	sysx.Systemctl(ctx, "disable", "--now", d.service)
	pkgs := d.pkgs
	switch name {
	case "mariadb":
		pkgs = append(pkgs, "mariadb-server-core", "mariadb-client-core", "mariadb-common")
	case "postgresql":
		if out, err := sysx.Output(ctx, sysx.Opts{}, "dpkg-query", "-W", "-f", "${Package}\n", "postgresql-*"); err == nil {
			pkgs = append(pkgs, strings.Fields(string(out))...)
		}
	case "redis":
		pkgs = append(pkgs, "redis-tools")
	}
	remove := sysx.AptRemove
	if purge {
		remove = sysx.AptPurge
	}
	if err := remove(ctx, log, pkgs...); err != nil {
		return err
	}
	if purge {
		for _, p := range map[string][]string{"mariadb": {"/var/lib/mysql", "/etc/mysql"}, "postgresql": {"/var/lib/postgresql", "/etc/postgresql"}, "redis": {"/var/lib/redis"}}[name] {
			os.RemoveAll(p)
		}
	}
	return nil
}

type Database struct {
	Name  string `json:"name"`
	Size  int64  `json:"size"`
	Owner string `json:"owner,omitempty"`
}

type Info struct {
	Databases []Database          `json:"databases"`
	Users     []string            `json:"users"`
	Grants    map[string][]string `json:"grants"` // user -> databases
}

// sql runs statements as the engine superuser (unix-socket auth, no password).
func sql(ctx context.Context, engine, stmt string) (string, error) {
	switch engine {
	case "mariadb":
		out, err := sysx.Output(ctx, sysx.Opts{Stdin: strings.NewReader(stmt)}, "mariadb", "-N", "-B")
		return string(out), err
	case "postgresql":
		out, err := sysx.Output(ctx, sysx.Opts{Stdin: strings.NewReader(stmt), Dir: "/"},
			"runuser", "-u", "postgres", "--", "psql", "-X", "-q", "-A", "-t", "-F", "\t", "-v", "ON_ERROR_STOP=1")
		return string(out), err
	}
	return "", fmt.Errorf("engine %q has no SQL", engine)
}

func rows(out string) [][]string {
	var r [][]string
	for _, l := range strings.Split(strings.TrimSpace(out), "\n") {
		if l != "" {
			r = append(r, strings.Split(l, "\t"))
		}
	}
	return r
}

func List(ctx context.Context, engine string) (Info, error) {
	info := Info{Grants: map[string][]string{}}
	switch engine {
	case "mariadb":
		out, err := sql(ctx, engine, `SELECT s.schema_name, COALESCE(SUM(t.data_length+t.index_length),0)
FROM information_schema.schemata s LEFT JOIN information_schema.tables t ON t.table_schema = s.schema_name
WHERE s.schema_name NOT IN ('information_schema','mysql','performance_schema','sys')
GROUP BY s.schema_name ORDER BY s.schema_name;`)
		if err != nil {
			return info, err
		}
		for _, r := range rows(out) {
			size, _ := strconv.ParseInt(r[1], 10, 64)
			info.Databases = append(info.Databases, Database{Name: r[0], Size: size})
		}
		out, err = sql(ctx, engine, `SELECT DISTINCT user FROM mysql.user WHERE user NOT IN ('root','mysql','mariadb.sys','debian-sys-maint','') ORDER BY user;`)
		if err != nil {
			return info, err
		}
		for _, r := range rows(out) {
			info.Users = append(info.Users, r[0])
		}
		out, _ = sql(ctx, engine, `SELECT DISTINCT user, db FROM mysql.db WHERE host IN ('localhost','127.0.0.1') ORDER BY user, db;`)
		for _, r := range rows(out) {
			if len(r) == 2 {
				info.Grants[r[0]] = append(info.Grants[r[0]], r[1])
			}
		}
	case "postgresql":
		out, err := sql(ctx, engine, `SELECT d.datname, pg_database_size(d.datname), r.rolname FROM pg_database d JOIN pg_roles r ON r.oid = d.datdba
WHERE NOT d.datistemplate AND d.datname <> 'postgres' ORDER BY d.datname;`)
		if err != nil {
			return info, err
		}
		for _, r := range rows(out) {
			size, _ := strconv.ParseInt(r[1], 10, 64)
			info.Databases = append(info.Databases, Database{Name: r[0], Size: size, Owner: r[2]})
		}
		out, err = sql(ctx, engine, `SELECT rolname FROM pg_roles WHERE rolcanlogin AND rolname <> 'postgres' ORDER BY rolname;`)
		if err != nil {
			return info, err
		}
		for _, r := range rows(out) {
			info.Users = append(info.Users, r[0])
		}
		out, _ = sql(ctx, engine, `SELECT r.rolname, d.datname FROM pg_database d JOIN pg_roles r ON has_database_privilege(r.oid, d.oid, 'CREATE')
WHERE r.rolcanlogin AND r.rolname <> 'postgres' AND NOT d.datistemplate AND d.datname <> 'postgres' ORDER BY 1, 2;`)
		for _, r := range rows(out) {
			if len(r) == 2 {
				info.Grants[r[0]] = append(info.Grants[r[0]], r[1])
			}
		}
	default:
		return info, errors.New("this engine has no databases to list")
	}
	return info, nil
}

type CreateReq struct {
	Name     string `json:"name"`
	User     string `json:"user"`
	Password string `json:"password"`
}

func checkCreate(r CreateReq) error {
	if err := validate.DBIdent(r.Name); err != nil {
		return err
	}
	if err := validate.DBIdent(r.User); err != nil {
		return err
	}
	return validate.Secret(r.Password)
}

func Create(ctx context.Context, engine string, r CreateReq) error {
	if err := checkCreate(r); err != nil {
		return err
	}
	switch engine {
	case "mariadb":
		_, err := sql(ctx, engine, fmt.Sprintf(`CREATE DATABASE `+"`%[1]s`"+` CHARACTER SET utf8mb4 COLLATE utf8mb4_unicode_ci;
CREATE USER IF NOT EXISTS '%[2]s'@'localhost' IDENTIFIED BY '%[3]s';
CREATE USER IF NOT EXISTS '%[2]s'@'127.0.0.1' IDENTIFIED BY '%[3]s';
GRANT ALL PRIVILEGES ON `+"`%[1]s`"+`.* TO '%[2]s'@'localhost';
GRANT ALL PRIVILEGES ON `+"`%[1]s`"+`.* TO '%[2]s'@'127.0.0.1';
FLUSH PRIVILEGES;`, r.Name, r.User, r.Password))
		return err
	case "postgresql":
		_, err := sql(ctx, engine, fmt.Sprintf(`DO $$ BEGIN
  IF NOT EXISTS (SELECT FROM pg_roles WHERE rolname = '%[2]s') THEN CREATE ROLE %[2]s LOGIN PASSWORD '%[3]s'; END IF;
END $$;
CREATE DATABASE %[1]s OWNER %[2]s ENCODING 'UTF8' TEMPLATE template0;`, r.Name, r.User, r.Password))
		return err
	}
	return errors.New("unsupported engine")
}

func Drop(ctx context.Context, engine, name string) error {
	if err := validate.DBIdent(name); err != nil {
		return err
	}
	switch engine {
	case "mariadb":
		_, err := sql(ctx, engine, "DROP DATABASE IF EXISTS `"+name+"`;")
		return err
	case "postgresql":
		_, err := sql(ctx, engine, "DROP DATABASE IF EXISTS "+name+" WITH (FORCE);")
		return err
	}
	return errors.New("unsupported engine")
}

// CreateUser adds a login without a database (grant access separately).
func CreateUser(ctx context.Context, engine, user, pw string) error {
	if err := validate.DBIdent(user); err != nil {
		return err
	}
	if err := validate.Secret(pw); err != nil {
		return err
	}
	switch engine {
	case "mariadb":
		_, err := sql(ctx, engine, fmt.Sprintf("CREATE USER '%[1]s'@'localhost' IDENTIFIED BY '%[2]s'; CREATE USER '%[1]s'@'127.0.0.1' IDENTIFIED BY '%[2]s';", user, pw))
		return err
	case "postgresql":
		_, err := sql(ctx, engine, fmt.Sprintf("CREATE ROLE %s LOGIN PASSWORD '%s';", user, pw))
		return err
	}
	return errors.New("unsupported engine")
}

// Grant gives (or with revoke, takes away) full access to one database.
func Grant(ctx context.Context, engine, user, db string, revoke bool) error {
	if err := validate.DBIdent(user); err != nil {
		return err
	}
	if err := validate.DBIdent(db); err != nil {
		return err
	}
	switch engine {
	case "mariadb":
		stmt := "GRANT ALL PRIVILEGES ON `%[2]s`.* TO '%[1]s'@'localhost'; GRANT ALL PRIVILEGES ON `%[2]s`.* TO '%[1]s'@'127.0.0.1'; FLUSH PRIVILEGES;"
		if revoke {
			stmt = "REVOKE ALL PRIVILEGES ON `%[2]s`.* FROM '%[1]s'@'localhost'; REVOKE ALL PRIVILEGES ON `%[2]s`.* FROM '%[1]s'@'127.0.0.1'; FLUSH PRIVILEGES;"
		}
		_, err := sql(ctx, engine, fmt.Sprintf(stmt, user, db))
		return err
	case "postgresql":
		stmt := "GRANT ALL PRIVILEGES ON DATABASE %[2]s TO %[1]s;"
		if revoke {
			stmt = "REVOKE ALL PRIVILEGES ON DATABASE %[2]s FROM %[1]s;"
		}
		_, err := sql(ctx, engine, fmt.Sprintf(stmt, user, db))
		return err
	}
	return errors.New("unsupported engine")
}

func DropUser(ctx context.Context, engine, user string) error {
	if err := validate.DBIdent(user); err != nil {
		return err
	}
	switch engine {
	case "mariadb":
		_, err := sql(ctx, engine, fmt.Sprintf("DROP USER IF EXISTS '%[1]s'@'localhost', '%[1]s'@'127.0.0.1';", user))
		return err
	case "postgresql":
		_, err := sql(ctx, engine, "DROP ROLE IF EXISTS "+user+";")
		return err
	}
	return errors.New("unsupported engine")
}

func SetPassword(ctx context.Context, engine, user, pw string) error {
	if err := validate.DBIdent(user); err != nil {
		return err
	}
	if err := validate.Secret(pw); err != nil {
		return err
	}
	switch engine {
	case "mariadb":
		_, err := sql(ctx, engine, fmt.Sprintf("ALTER USER '%[1]s'@'localhost' IDENTIFIED BY '%[2]s'; ALTER USER IF EXISTS '%[1]s'@'127.0.0.1' IDENTIFIED BY '%[2]s'; FLUSH PRIVILEGES;", user, pw))
		return err
	case "postgresql":
		_, err := sql(ctx, engine, fmt.Sprintf("ALTER ROLE %s WITH PASSWORD '%s';", user, pw))
		return err
	}
	return errors.New("unsupported engine")
}

// Dump streams a gzip-compressed logical dump to path (used by backups).
func DumpCommand(engine, name string) ([]string, error) {
	if err := validate.DBIdent(name); err != nil {
		return nil, err
	}
	switch engine {
	case "mariadb":
		return []string{"mariadb-dump", "--single-transaction", "--quick", "--routines", "--triggers", "--databases", name}, nil
	case "postgresql":
		return []string{"runuser", "-u", "postgres", "--", "pg_dump", "--clean", "--if-exists", "--create", name}, nil
	}
	return nil, errors.New("unsupported engine")
}

// RestoreCommand reads SQL from stdin.
func RestoreCommand(engine, name string) ([]string, error) {
	if err := validate.DBIdent(name); err != nil {
		return nil, err
	}
	switch engine {
	case "mariadb":
		return []string{"mariadb"}, nil
	case "postgresql":
		return []string{"runuser", "-u", "postgres", "--", "psql", "-X", "-q", "-v", "ON_ERROR_STOP=1", "-d", "postgres"}, nil
	}
	return nil, errors.New("unsupported engine")
}
