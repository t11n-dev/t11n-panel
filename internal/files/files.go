// Package files is the root file manager behind the panel. Large transfers
// do not cross the agent socket: uploads are staged by the panel in its
// own tmp dir and moved into place here; downloads are copied out to it.
package files

import (
	"archive/zip"
	"context"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"os/user"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"syscall"
	"time"
	"unicode/utf8"

	"t11n/panel/internal/sysx"
	"t11n/panel/internal/validate"
)

const MaxEdit = 5 << 20 // 5 MiB: largest file opened in the editor

// protected may never be deleted, renamed or chmod-ed as a whole.
var protected = map[string]bool{
	"/": true, "/bin": true, "/boot": true, "/dev": true, "/etc": true, "/home": true, "/lib": true,
	"/lib64": true, "/opt": true, "/proc": true, "/root": true, "/run": true, "/sbin": true, "/srv": true,
	"/sys": true, "/usr": true, "/var": true, "/var/lib": true, "/usr/local": true, "/usr/local/bin": true,
	"/opt/t11n": true, "/etc/t11n": true, "/var/lib/t11n": true, "/srv/apps": true, "/srv/sites": true, "/srv/www": true,
}

type Entry struct {
	Name    string    `json:"name"`
	Size    int64     `json:"size"`
	Mode    string    `json:"mode"` // "0755"
	Perm    string    `json:"perm"` // "drwxr-xr-x"
	ModTime time.Time `json:"mtime"`
	IsDir   bool      `json:"dir"`
	IsLink  bool      `json:"link"`
	Target  string    `json:"target,omitempty"`
	Owner   string    `json:"owner"`
	Group   string    `json:"group"`
}

var (
	cacheMu    sync.Mutex
	userCache  = map[uint32]string{}
	groupCache = map[uint32]string{}
)

func owner(st *syscall.Stat_t) (string, string) {
	cacheMu.Lock()
	defer cacheMu.Unlock()
	u, ok := userCache[st.Uid]
	if !ok {
		u = strconv.Itoa(int(st.Uid))
		if x, err := user.LookupId(u); err == nil {
			u = x.Username
		}
		userCache[st.Uid] = u
	}
	g, ok := groupCache[st.Gid]
	if !ok {
		g = strconv.Itoa(int(st.Gid))
		if x, err := user.LookupGroupId(g); err == nil {
			g = x.Name
		}
		groupCache[st.Gid] = g
	}
	return u, g
}

func entry(dir string, fi os.FileInfo) Entry {
	e := Entry{Name: fi.Name(), Size: fi.Size(), ModTime: fi.ModTime(), IsDir: fi.IsDir(),
		Mode: fmt.Sprintf("%04o", fi.Mode().Perm()), Perm: fi.Mode().String()}
	if fi.Mode()&os.ModeSymlink != 0 {
		e.IsLink = true
		e.Target, _ = os.Readlink(filepath.Join(dir, fi.Name()))
		if st, err := os.Stat(filepath.Join(dir, fi.Name())); err == nil && st.IsDir() {
			e.IsDir = true
		}
	}
	if st, ok := fi.Sys().(*syscall.Stat_t); ok {
		e.Owner, e.Group = owner(st)
	}
	return e
}

type Listing struct {
	Path    string  `json:"path"`
	Entries []Entry `json:"entries"`
}

func List(p string) (Listing, error) {
	p, err := validate.AbsPath(p)
	if err != nil {
		return Listing{}, err
	}
	ents, err := os.ReadDir(p)
	if err != nil {
		return Listing{}, err
	}
	l := Listing{Path: p, Entries: make([]Entry, 0, len(ents))}
	for _, d := range ents {
		fi, err := d.Info()
		if err != nil {
			continue
		}
		l.Entries = append(l.Entries, entry(p, fi))
	}
	sort.Slice(l.Entries, func(i, j int) bool {
		a, b := l.Entries[i], l.Entries[j]
		if a.IsDir != b.IsDir {
			return a.IsDir
		}
		return strings.ToLower(a.Name) < strings.ToLower(b.Name)
	})
	return l, nil
}

type Content struct {
	Path    string `json:"path"`
	Content string `json:"content"`
	Binary  bool   `json:"binary"`
	Size    int64  `json:"size"`
}

func Read(p string) (Content, error) {
	p, err := validate.AbsPath(p)
	if err != nil {
		return Content{}, err
	}
	st, err := os.Stat(p)
	if err != nil {
		return Content{}, err
	}
	if st.IsDir() {
		return Content{}, errors.New("is a directory")
	}
	c := Content{Path: p, Size: st.Size()}
	if st.Size() > MaxEdit {
		return c, fmt.Errorf("file is larger than %d MiB: download it instead", MaxEdit>>20)
	}
	b, err := os.ReadFile(p)
	if err != nil {
		return c, err
	}
	if !utf8.Valid(b) || strings.ContainsRune(string(b[:min(len(b), 8000)]), 0) {
		c.Binary = true
		return c, nil
	}
	c.Content = string(b)
	return c, nil
}

// Write keeps the existing owner and mode; new files inherit the parent's owner.
func Write(p, content string) error {
	p, err := validate.AbsPath(p)
	if err != nil {
		return err
	}
	if len(content) > MaxEdit {
		return errors.New("content too large")
	}
	mode := os.FileMode(0o644)
	uid, gid := parentOwner(p)
	if st, err := os.Stat(p); err == nil {
		if st.IsDir() {
			return errors.New("is a directory")
		}
		mode = st.Mode().Perm()
		if s, ok := st.Sys().(*syscall.Stat_t); ok {
			uid, gid = int(s.Uid), int(s.Gid)
		}
	}
	return sysx.WriteFile(p, []byte(content), mode, uid, gid)
}

func parentOwner(p string) (int, int) {
	if st, err := os.Stat(filepath.Dir(p)); err == nil {
		if s, ok := st.Sys().(*syscall.Stat_t); ok {
			return int(s.Uid), int(s.Gid)
		}
	}
	return 0, 0
}

func Mkdir(p string) error {
	p, err := validate.AbsPath(p)
	if err != nil {
		return err
	}
	if err := os.Mkdir(p, 0o755); err != nil {
		return err
	}
	uid, gid := parentOwner(p)
	return os.Chown(p, uid, gid)
}

func Touch(p string) error {
	p, err := validate.AbsPath(p)
	if err != nil {
		return err
	}
	if sysx.Exists(p) {
		return errors.New("already exists")
	}
	return Write(p, "")
}

func guard(p string) (string, error) {
	p, err := validate.AbsPath(p)
	if err != nil {
		return "", err
	}
	if protected[p] {
		return "", fmt.Errorf("%s is protected", p)
	}
	return p, nil
}

func Rename(from, to string) error {
	from, err := guard(from)
	if err != nil {
		return err
	}
	to, err = validate.AbsPath(to)
	if err != nil {
		return err
	}
	if sysx.Exists(to) {
		return errors.New("destination exists")
	}
	return os.Rename(from, to)
}

func Delete(paths []string) error {
	for _, p := range paths {
		p, err := guard(p)
		if err != nil {
			return err
		}
		if err := os.RemoveAll(p); err != nil {
			return err
		}
	}
	return nil
}

func Chmod(p, mode string, recursive bool) error {
	p, err := guard(p)
	if err != nil {
		return err
	}
	m, err := strconv.ParseUint(mode, 8, 32)
	if err != nil || m > 0o7777 {
		return errors.New("mode must be octal like 0644")
	}
	if !recursive {
		return os.Chmod(p, os.FileMode(m))
	}
	return filepath.WalkDir(p, func(q string, d fs.DirEntry, err error) error {
		if err != nil {
			return err
		}
		if d.Type()&os.ModeSymlink != 0 {
			return nil
		}
		return os.Chmod(q, os.FileMode(m))
	})
}

func Chown(p, owner string, recursive bool) error {
	p, err := guard(p)
	if err != nil {
		return err
	}
	un, gn, _ := strings.Cut(owner, ":")
	u, err := user.Lookup(un)
	if err != nil {
		return fmt.Errorf("unknown user %q", un)
	}
	uid, _ := strconv.Atoi(u.Uid)
	gid, _ := strconv.Atoi(u.Gid)
	if gn != "" {
		g, err := user.LookupGroup(gn)
		if err != nil {
			return fmt.Errorf("unknown group %q", gn)
		}
		gid, _ = strconv.Atoi(g.Gid)
	}
	if recursive {
		return sysx.ChownR(p, uid, gid)
	}
	return os.Lchown(p, uid, gid)
}

// Copy copies a file or directory tree (keeps modes and owners).
func Copy(ctx context.Context, from, to string) error {
	from, err := validate.AbsPath(from)
	if err != nil {
		return err
	}
	to, err = validate.AbsPath(to)
	if err != nil {
		return err
	}
	if sysx.Exists(to) {
		return errors.New("destination exists")
	}
	_, err = sysx.Output(ctx, sysx.Opts{}, "cp", "-a", "--", from, to)
	return err
}

// Import moves a file staged by the panel (inside stageDir) to dest.
func Import(stageDir, src, dest string, overwrite bool) error {
	src, err := validate.AbsPath(src)
	if err != nil {
		return err
	}
	if !strings.HasPrefix(src, stageDir+"/") {
		return errors.New("invalid upload")
	}
	dest, err = validate.AbsPath(dest)
	if err != nil {
		return err
	}
	if sysx.Exists(dest) && !overwrite {
		return errors.New("destination exists")
	}
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		return err
	}
	if err := os.Rename(src, dest); err != nil {
		if err := copyFile(src, dest); err != nil {
			return err
		}
		os.Remove(src)
	}
	os.Chmod(dest, 0o644)
	uid, gid := parentOwner(dest)
	return os.Chown(dest, uid, gid)
}

func copyFile(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	if _, err := io.Copy(out, in); err != nil {
		out.Close()
		return err
	}
	return out.Close()
}

// Export copies p (a file, or a directory as .tar.gz) into stageDir, owned by
// uid/gid so the panel can stream it; returns the staged path and file name.
func Export(ctx context.Context, stageDir, p string, uid, gid int) (string, string, error) {
	p, err := validate.AbsPath(p)
	if err != nil {
		return "", "", err
	}
	st, err := os.Stat(p)
	if err != nil {
		return "", "", err
	}
	f, err := os.CreateTemp(stageDir, "dl-*")
	if err != nil {
		return "", "", err
	}
	staged := f.Name()
	f.Close()
	name := filepath.Base(p)
	if st.IsDir() {
		name += ".tar.gz"
		if _, err := sysx.Output(ctx, sysx.Opts{}, "tar", "-czf", staged, "-C", filepath.Dir(p), "--", filepath.Base(p)); err != nil {
			os.Remove(staged)
			return "", "", err
		}
	} else if err := copyFile(p, staged); err != nil {
		os.Remove(staged)
		return "", "", err
	}
	if err := os.Chown(staged, uid, gid); err != nil {
		os.Remove(staged)
		return "", "", err
	}
	os.Chmod(staged, 0o600)
	return staged, name, nil
}

// Extract unpacks .zip, .tar, .tar.gz/.tgz, .tar.xz, .tar.bz2 into dest.
func Extract(ctx context.Context, archive, dest string) error {
	archive, err := validate.AbsPath(archive)
	if err != nil {
		return err
	}
	dest, err = validate.AbsPath(dest)
	if err != nil {
		return err
	}
	if err := os.MkdirAll(dest, 0o755); err != nil {
		return err
	}
	uid, gid := parentOwner(filepath.Join(dest, "x"))
	lower := strings.ToLower(archive)
	switch {
	case strings.HasSuffix(lower, ".zip"):
		if err := unzip(archive, dest); err != nil {
			return err
		}
	case strings.HasSuffix(lower, ".tar"), strings.HasSuffix(lower, ".tar.gz"), strings.HasSuffix(lower, ".tgz"),
		strings.HasSuffix(lower, ".tar.xz"), strings.HasSuffix(lower, ".tar.bz2"), strings.HasSuffix(lower, ".tar.zst"):
		if _, err := sysx.Output(ctx, sysx.Opts{}, "tar", "--no-same-owner", "-xf", archive, "-C", dest); err != nil {
			return err
		}
	default:
		return errors.New("unsupported archive type")
	}
	return sysx.ChownR(dest, uid, gid)
}

func unzip(archive, dest string) error {
	r, err := zip.OpenReader(archive)
	if err != nil {
		return err
	}
	defer r.Close()
	// Never write more than the free space minus 1 GiB (zip bombs).
	var fs syscall.Statfs_t
	budget := int64(8 << 30)
	if syscall.Statfs(dest, &fs) == nil {
		budget = int64(fs.Bavail)*int64(fs.Bsize) - 1<<30
	}
	for _, f := range r.File {
		target := filepath.Join(dest, f.Name)
		if !strings.HasPrefix(target, filepath.Clean(dest)+string(os.PathSeparator)) {
			return fmt.Errorf("illegal path in archive: %s", f.Name) // zip-slip
		}
		if f.FileInfo().IsDir() {
			os.MkdirAll(target, 0o755)
			continue
		}
		if f.Mode()&os.ModeSymlink != 0 {
			continue
		}
		if err := os.MkdirAll(filepath.Dir(target), 0o755); err != nil {
			return err
		}
		rc, err := f.Open()
		if err != nil {
			return err
		}
		out, err := os.OpenFile(target, os.O_CREATE|os.O_WRONLY|os.O_TRUNC, f.Mode().Perm()|0o600)
		if err != nil {
			rc.Close()
			return err
		}
		n, err := io.Copy(out, io.LimitReader(rc, max(budget, 0)+1))
		rc.Close()
		out.Close()
		if err != nil {
			return err
		}
		if budget -= n; budget < 0 {
			os.Remove(target)
			return errors.New("archive is larger than the free disk space")
		}
	}
	return nil
}

// Compress creates a .zip or .tar.gz of paths (all in the same directory).
func Compress(ctx context.Context, paths []string, dest string) error {
	dest, err := validate.AbsPath(dest)
	if err != nil {
		return err
	}
	if sysx.Exists(dest) {
		return errors.New("destination exists")
	}
	if len(paths) == 0 {
		return errors.New("nothing selected")
	}
	dir := ""
	var names []string
	for _, p := range paths {
		p, err := validate.AbsPath(p)
		if err != nil {
			return err
		}
		if dir == "" {
			dir = filepath.Dir(p)
		} else if filepath.Dir(p) != dir {
			return errors.New("select items from one folder")
		}
		names = append(names, filepath.Base(p))
	}
	if strings.HasSuffix(dest, ".zip") {
		if !sysx.HasCommand("zip") {
			return errors.New("zip is not installed; use .tar.gz")
		}
		_, err = sysx.Output(ctx, sysx.Opts{Dir: dir}, "zip", append([]string{"-qr", dest, "--"}, names...)...)
	} else {
		_, err = sysx.Output(ctx, sysx.Opts{}, "tar", append([]string{"-czf", dest, "-C", dir, "--"}, names...)...)
	}
	if err != nil {
		return err
	}
	uid, gid := parentOwner(dest)
	return os.Chown(dest, uid, gid)
}

type DiskUsage struct {
	Path string `json:"path"`
	Size int64  `json:"size"`
}

// DirSize returns the size of a directory (du -sb).
func DirSize(ctx context.Context, p string) (int64, error) {
	p, err := validate.AbsPath(p)
	if err != nil {
		return 0, err
	}
	out, err := sysx.Output(ctx, sysx.Opts{}, "du", "-sb", "--", p)
	if err != nil {
		return 0, err
	}
	f := strings.Fields(string(out))
	if len(f) == 0 {
		return 0, errors.New("du failed")
	}
	return strconv.ParseInt(f[0], 10, 64)
}
