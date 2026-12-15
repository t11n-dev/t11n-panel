// Package backup creates, lists, restores and uploads backups.
//
//	/var/backups/t11n/<kind>/<name>/<YYYYmmdd-HHMMSS>.<ext>
//	kind: app | site | db-mariadb | db-postgresql | dir
package backup

import (
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"time"

	"github.com/minio/minio-go/v7"
	"github.com/minio/minio-go/v7/pkg/credentials"

	"t11n/panel/internal/apps"
	"t11n/panel/internal/dbs"
	"t11n/panel/internal/sites"
	"t11n/panel/internal/sysx"
	"t11n/panel/internal/validate"
)

const (
	Root    = "/var/backups/t11n"
	s3File  = "/etc/t11n/s3.json"
	tsFmt   = "20060102-150405"
	DefKeep = 7
)

var kindRe = regexp.MustCompile(`^(app|site|db-mariadb|db-postgresql)$`)

type Item struct {
	Path    string    `json:"path"`
	Kind    string    `json:"kind"`
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	Created time.Time `json:"created"`
}

type Req struct {
	Kind   string `json:"kind"`
	Name   string `json:"name"`
	Upload bool   `json:"upload"` // also push to S3 when configured
	Keep   int    `json:"keep"`   // local copies to keep for this target
}

func dir(kind, name string) string { return filepath.Join(Root, kind, name) }

func (r *Req) validate() error {
	if !kindRe.MatchString(r.Kind) {
		return errors.New("invalid backup kind")
	}
	if strings.HasPrefix(r.Kind, "db-") {
		return validate.DBIdent(r.Name)
	}
	return validate.Name(r.Name)
}

// Create makes one backup and returns its path.
func Create(ctx context.Context, r Req, log sysx.LogFunc) (string, error) {
	if err := r.validate(); err != nil {
		return "", err
	}
	d := dir(r.Kind, r.Name)
	if err := os.MkdirAll(d, 0o700); err != nil {
		return "", err
	}
	ts := time.Now().Format(tsFmt)
	var out string
	var err error
	switch r.Kind {
	case "app":
		src, e := filepath.EvalSymlinks(filepath.Join(apps.Dir(r.Name), "current"))
		if e != nil {
			return "", fmt.Errorf("app has no current release: %w", e)
		}
		out = filepath.Join(d, ts+".tar.gz")
		log("▸ Archiving " + src)
		err = sysx.Run(ctx, sysx.Opts{}, log, "tar", "-czf", out, "--exclude=./node_modules", "-C", src, ".")
	case "site":
		out = filepath.Join(d, ts+".tar.gz")
		log("▸ Archiving " + sites.Dir(r.Name))
		err = sysx.Run(ctx, sysx.Opts{}, log, "tar", "-czf", out, "-C", sites.Dir(r.Name), ".")
	default:
		engine := strings.TrimPrefix(r.Kind, "db-")
		out = filepath.Join(d, ts+".sql.gz")
		log("▸ Dumping " + engine + " database " + r.Name)
		err = dumpDB(ctx, engine, r.Name, out)
	}
	if err != nil {
		os.Remove(out)
		return "", err
	}
	os.Chmod(out, 0o600)
	if st, e := os.Stat(out); e == nil {
		log(fmt.Sprintf("✓ %s (%d KB)", out, st.Size()/1024))
	}
	if r.Upload {
		if cfg, e := LoadS3(); e == nil && cfg.Enabled {
			if err := Upload(ctx, cfg, out, log); err != nil {
				log("! S3 upload failed: " + err.Error())
			}
		}
	}
	keep := r.Keep
	if keep <= 0 {
		keep = DefKeep
	}
	prune(d, keep, log)
	return out, nil
}

func dumpDB(ctx context.Context, engine, name, out string) error {
	args, err := dbs.DumpCommand(engine, name)
	if err != nil {
		return err
	}
	f, err := os.OpenFile(out, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, 0o600)
	if err != nil {
		return err
	}
	defer f.Close()
	gz := gzip.NewWriter(f)
	cmd := exec.CommandContext(ctx, args[0], args[1:]...)
	cmd.Dir = "/"
	cmd.Stdout = gz
	var stderr strings.Builder
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return fmt.Errorf("%w: %s", err, strings.TrimSpace(stderr.String()))
	}
	return gz.Close()
}

func prune(d string, keep int, log sysx.LogFunc) {
	ents, _ := os.ReadDir(d)
	var names []string
	for _, e := range ents {
		if !e.IsDir() {
			names = append(names, e.Name())
		}
	}
	sort.Sort(sort.Reverse(sort.StringSlice(names)))
	for i, n := range names {
		if i >= keep {
			os.Remove(filepath.Join(d, n))
			log("▸ Removed old backup " + n)
		}
	}
}

func List() ([]Item, error) {
	var items []Item
	err := filepath.WalkDir(Root, func(p string, d os.DirEntry, err error) error {
		if err != nil {
			if os.IsNotExist(err) {
				return filepath.SkipDir
			}
			return err
		}
		if d.IsDir() {
			return nil
		}
		rel, _ := filepath.Rel(Root, p)
		parts := strings.Split(rel, string(filepath.Separator))
		if len(parts) != 3 {
			return nil
		}
		info, err := d.Info()
		if err != nil {
			return nil
		}
		it := Item{Path: p, Kind: parts[0], Name: parts[1], Size: info.Size(), Created: info.ModTime()}
		if t, err := time.ParseInLocation(tsFmt, strings.SplitN(parts[2], ".", 2)[0], time.Local); err == nil {
			it.Created = t
		}
		items = append(items, it)
		return nil
	})
	sort.Slice(items, func(i, j int) bool { return items[i].Created.After(items[j].Created) })
	return items, err
}

func checkPath(p string) (string, error) {
	p, err := validate.AbsPath(p)
	if err != nil {
		return "", err
	}
	if !strings.HasPrefix(p, Root+"/") {
		return "", errors.New("not a backup file")
	}
	return p, nil
}

func Delete(p string) error {
	p, err := checkPath(p)
	if err != nil {
		return err
	}
	return os.Remove(p)
}

// Restore puts a backup back: databases are re-imported, sites overwritten
// in place, apps restored as a new release and activated.
func Restore(ctx context.Context, p string, m *apps.Manager, log sysx.LogFunc) error {
	p, err := checkPath(p)
	if err != nil {
		return err
	}
	rel, _ := filepath.Rel(Root, p)
	parts := strings.Split(rel, string(filepath.Separator))
	if len(parts) != 3 {
		return errors.New("unexpected backup path")
	}
	kind, name := parts[0], parts[1]
	switch kind {
	case "site":
		if err := validate.Name(name); err != nil {
			return err
		}
		u, err := sysx.LookupUser(sites.UserName(name))
		if err != nil {
			return err
		}
		log("▸ Extracting into " + sites.Dir(name))
		if err := sysx.Run(ctx, sysx.Opts{}, log, "tar", "-xzf", p, "-C", sites.Dir(name)); err != nil {
			return err
		}
		return sysx.ChownR(sites.Dir(name), u.UID, u.GID)
	case "app":
		if err := validate.Name(name); err != nil {
			return err
		}
		u, err := sysx.LookupUser(apps.UserName(name))
		if err != nil {
			return err
		}
		relName := "restore-" + time.Now().Format(tsFmt)
		target := filepath.Join(apps.Dir(name), "releases", relName)
		if err := sysx.MkdirOwned(target, 0o750, u.UID, u.GID); err != nil {
			return err
		}
		log("▸ Extracting into release " + relName)
		if err := sysx.Run(ctx, sysx.Opts{}, log, "tar", "-xzf", p, "-C", target); err != nil {
			return err
		}
		if err := sysx.ChownR(target, u.UID, u.GID); err != nil {
			return err
		}
		return m.Rollback(ctx, name, relName)
	case "db-mariadb", "db-postgresql":
		engine := strings.TrimPrefix(kind, "db-")
		args, err := dbs.RestoreCommand(engine, name)
		if err != nil {
			return err
		}
		f, err := os.Open(p)
		if err != nil {
			return err
		}
		defer f.Close()
		gz, err := gzip.NewReader(f)
		if err != nil {
			return err
		}
		log("▸ Importing into " + engine + " " + name)
		cmd := exec.CommandContext(ctx, args[0], args[1:]...)
		cmd.Dir = "/"
		cmd.Stdin = gz
		out, err := cmd.CombinedOutput()
		if err != nil {
			return fmt.Errorf("%w: %s", err, strings.TrimSpace(string(out)))
		}
		log("✓ Restored")
		return nil
	}
	return errors.New("unknown backup kind")
}

// --- S3 -------------------------------------------------------------------

type S3Config struct {
	Enabled   bool   `json:"enabled"`
	Endpoint  string `json:"endpoint"` // s3.amazonaws.com, <acct>.r2.cloudflarestorage.com, …
	Region    string `json:"region"`
	Bucket    string `json:"bucket"`
	Prefix    string `json:"prefix"`
	AccessKey string `json:"access_key"`
	SecretKey string `json:"secret_key,omitempty"`
}

var (
	endpointRe = regexp.MustCompile(`^[a-z0-9.-]+(:[0-9]{1,5})?$`)
	bucketRe   = regexp.MustCompile(`^[a-z0-9][a-z0-9.-]{1,62}$`)
)

func (c *S3Config) validate() error {
	if !c.Enabled {
		return nil
	}
	c.Endpoint = strings.TrimPrefix(strings.TrimPrefix(c.Endpoint, "https://"), "http://")
	if !endpointRe.MatchString(c.Endpoint) || !bucketRe.MatchString(c.Bucket) {
		return errors.New("invalid endpoint or bucket")
	}
	if validate.Line(c.Region, 64) != nil || validate.Line(c.Prefix, 200) != nil ||
		validate.Line(c.AccessKey, 256) != nil || validate.Line(c.SecretKey, 256) != nil {
		return errors.New("invalid S3 settings")
	}
	return nil
}

func LoadS3() (S3Config, error) {
	var c S3Config
	b, err := os.ReadFile(s3File)
	if err != nil {
		return c, err
	}
	return c, json.Unmarshal(b, &c)
}

// SaveS3 stores the config root-only; an empty secret keeps the old one.
func SaveS3(c S3Config) error {
	if err := c.validate(); err != nil {
		return err
	}
	if c.SecretKey == "" {
		if old, err := LoadS3(); err == nil {
			c.SecretKey = old.SecretKey
		}
	}
	b, _ := json.MarshalIndent(c, "", "  ")
	return sysx.WriteFile(s3File, b, 0o600, -1, -1)
}

// Masked returns the config without the secret.
func Masked() S3Config {
	c, _ := LoadS3()
	if c.SecretKey != "" {
		c.SecretKey = "••••••••"
	}
	return c
}

func client(c S3Config) (*minio.Client, error) {
	return minio.New(c.Endpoint, &minio.Options{
		Creds: credentials.NewStaticV4(c.AccessKey, c.SecretKey, ""), Secure: true, Region: c.Region,
	})
}

func Upload(ctx context.Context, c S3Config, p string, log sysx.LogFunc) error {
	p, err := checkPath(p)
	if err != nil {
		return err
	}
	cl, err := client(c)
	if err != nil {
		return err
	}
	rel, _ := filepath.Rel(Root, p)
	key := strings.TrimSuffix(c.Prefix, "/")
	if key != "" {
		key += "/"
	}
	key += rel
	log("▸ Uploading to s3://" + c.Bucket + "/" + key)
	_, err = cl.FPutObject(ctx, c.Bucket, key, p, minio.PutObjectOptions{})
	if err == nil {
		log("✓ Uploaded")
	}
	return err
}

// TestS3 checks credentials and bucket access.
func TestS3(ctx context.Context, c S3Config) error {
	if c.SecretKey == "" || strings.HasPrefix(c.SecretKey, "•") {
		if old, err := LoadS3(); err == nil {
			c.SecretKey = old.SecretKey
		}
	}
	c.Enabled = true
	if err := c.validate(); err != nil {
		return err
	}
	cl, err := client(c)
	if err != nil {
		return err
	}
	ok, err := cl.BucketExists(ctx, c.Bucket)
	if err != nil {
		return err
	}
	if !ok {
		return errors.New("bucket not found")
	}
	return nil
}

// Copy helper used by downloads.
func Open(p string) (io.ReadCloser, error) {
	p, err := checkPath(p)
	if err != nil {
		return nil, err
	}
	return os.Open(p)
}
