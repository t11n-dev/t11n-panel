// Package cron writes all panel-managed jobs to /etc/cron.d/t11n. The panel
// database is the source of truth; Apply rewrites the file from it.
package cron

import (
	"context"
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"

	"t11n/panel/internal/sysx"
	"t11n/panel/internal/validate"
)

const (
	file   = "/etc/cron.d/t11n"
	LogDir = "/var/log/t11n/cron"
)

type Job struct {
	ID       int64  `json:"id"`
	Name     string `json:"name"`
	Schedule string `json:"schedule"`
	User     string `json:"user"`
	Command  string `json:"command"`
	Enabled  bool   `json:"enabled"`
}

var (
	fieldRe = regexp.MustCompile(`^[0-9*,/\-A-Za-z]+$`)
	macros  = map[string]bool{"@reboot": true, "@yearly": true, "@annually": true, "@monthly": true,
		"@weekly": true, "@daily": true, "@midnight": true, "@hourly": true}
	userRe = regexp.MustCompile(`^[a-z_][a-z0-9_-]{0,31}$`)
)

func (j *Job) Validate() error {
	j.Schedule = strings.Join(strings.Fields(j.Schedule), " ")
	if macros[j.Schedule] {
	} else {
		f := strings.Fields(j.Schedule)
		if len(f) != 5 {
			return errors.New("schedule needs 5 fields (min hour day month weekday) or @daily etc.")
		}
		for _, x := range f {
			if !fieldRe.MatchString(x) {
				return fmt.Errorf("invalid schedule field %q", x)
			}
		}
	}
	if j.User == "" {
		j.User = "root"
	}
	if !userRe.MatchString(j.User) {
		return errors.New("invalid user")
	}
	if strings.TrimSpace(j.Command) == "" {
		return errors.New("command is required")
	}
	if err := validate.Line(j.Command, 2000); err != nil {
		return err
	}
	return validate.Line(j.Name, 100)
}

func LogPath(id int64) string { return filepath.Join(LogDir, strconv.FormatInt(id, 10)+".log") }

// Apply rewrites the cron file with every enabled job.
func Apply(ctx context.Context, jobs []Job) error {
	if len(jobs) > 0 && !sysx.IsFile("/usr/sbin/cron") {
		if err := sysx.AptInstall(ctx, nil, "cron"); err != nil {
			return err
		}
		sysx.Systemctl(ctx, "enable", "--now", "cron")
	}
	if err := os.MkdirAll(LogDir, 0o755); err != nil {
		return err
	}
	var b strings.Builder
	b.WriteString("# Managed by T11N Panel. Do not edit: changes are overwritten.\n")
	b.WriteString("SHELL=/bin/bash\nPATH=/opt/t11n/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin\n\n")
	for _, j := range jobs {
		if err := j.Validate(); err != nil {
			return fmt.Errorf("job %d: %w", j.ID, err)
		}
		u, err := sysx.LookupUser(j.User)
		if err != nil {
			return fmt.Errorf("job %d: unknown user %s", j.ID, j.User)
		}
		lp := LogPath(j.ID)
		if !sysx.Exists(lp) {
			sysx.WriteFile(lp, nil, 0o640, u.UID, u.GID)
		}
		os.Chown(lp, u.UID, u.GID)
		if !j.Enabled {
			continue
		}
		// % is special in crontab lines.
		cmd := strings.ReplaceAll(j.Command, "%", `\%`)
		fmt.Fprintf(&b, "# %d %s\n%s %s ( %s ) >> %s 2>&1\n", j.ID, j.Name, j.Schedule, j.User, cmd, lp)
	}
	return sysx.WriteFile(file, []byte(b.String()), 0o644, -1, -1)
}

// RunNow executes a job immediately as its user, streaming output.
func RunNow(ctx context.Context, j Job, log sysx.LogFunc) error {
	if err := j.Validate(); err != nil {
		return err
	}
	u, err := sysx.LookupUser(j.User)
	if err != nil {
		return err
	}
	o := sysx.Opts{CleanEnv: true, Env: []string{"HOME=" + u.Home, "USER=" + u.Name,
		"PATH=/opt/t11n/bin:/usr/local/sbin:/usr/local/bin:/usr/sbin:/usr/bin:/sbin:/bin"}, Dir: "/"}
	if u.UID != 0 {
		o.UID, o.GID = u.UID, u.GID
	}
	return sysx.Run(ctx, o, log, "/bin/bash", "-c", j.Command)
}

// Tail returns the last n lines of a job's log.
func Tail(ctx context.Context, id int64, n int) (string, error) {
	if n <= 0 || n > 5000 {
		n = 200
	}
	if !sysx.Exists(LogPath(id)) {
		return "", nil
	}
	out, err := sysx.Output(ctx, sysx.Opts{}, "tail", "-n", strconv.Itoa(n), LogPath(id))
	return string(out), err
}

func RemoveLog(id int64) { os.Remove(LogPath(id)) }
