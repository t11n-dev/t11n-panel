package agent

import (
	"bufio"
	"context"
	"encoding/json"
	"errors"
	"io"
	"path/filepath"
	"time"

	"t11n/panel/internal/apps"
	"t11n/panel/internal/backup"
	"t11n/panel/internal/config"
	"t11n/panel/internal/cron"
	"t11n/panel/internal/dbs"
	"t11n/panel/internal/docker"
	"t11n/panel/internal/files"
	"t11n/panel/internal/firewall"
	"t11n/panel/internal/runtime"
	"t11n/panel/internal/selfupdate"
	"t11n/panel/internal/services"
	"t11n/panel/internal/sites"
	"t11n/panel/internal/sysx"
	"t11n/panel/internal/terminal"
)

// Deps is what the agent's operations need.
type Deps struct {
	Cfg     config.Config
	Reg     *runtime.Registry
	Apps    *apps.Manager
	Version string
}

// StageDir is where the panel stages uploads and the agent stages downloads.
func StageDir(cfg config.Config) string { return filepath.Join(cfg.DataDir, "tmp") }

type RuntimeParams struct {
	Name    string `json:"name"`
	Version string `json:"version,omitempty"`
}

func decode[T any](raw json.RawMessage) (T, error) {
	var v T
	if len(raw) == 0 {
		return v, nil
	}
	return v, json.Unmarshal(raw, &v)
}

// h adapts a typed function into a Handler.
func h[T any](fn func(ctx context.Context, p T, log sysx.LogFunc) (any, error)) Handler {
	return func(ctx context.Context, raw json.RawMessage, log func(string)) (any, error) {
		p, err := decode[T](raw)
		if err != nil {
			return nil, err
		}
		return fn(ctx, p, log)
	}
}

func ok(err error) (any, error) {
	if err != nil {
		return nil, err
	}
	return map[string]bool{"ok": true}, nil
}

const (
	quick  = 30 * time.Second
	medium = 5 * time.Minute
	long   = 60 * time.Minute
	follow = 12 * time.Hour
)

type none struct{}

// Param types shared with the panel.
type (
	NameParams struct {
		Name string `json:"name"`
	}
	AppAction struct {
		Name   string `json:"name"`
		Action string `json:"action"`
	}
	AppApply struct {
		Spec  apps.Spec `json:"spec"`
		Start bool      `json:"start"`
	}
	AppRollback struct {
		Name    string `json:"name"`
		Release string `json:"release"`
	}
	DeleteParams struct {
		Name  string `json:"name"`
		Purge bool   `json:"purge"`
	}
	LogsParams struct {
		Name   string `json:"name"`
		Lines  int    `json:"lines"`
		Follow bool   `json:"follow"`
	}
	StatusParams struct {
		Names []string `json:"names"`
	}
	EngineParams struct {
		Engine string        `json:"engine"`
		Name   string        `json:"name,omitempty"`
		Create dbs.CreateReq `json:"create,omitempty"`
		User   string        `json:"user,omitempty"`
		Pass   string        `json:"password,omitempty"`
	}
	IDAction struct {
		ID     string `json:"id"`
		Action string `json:"action"`
	}
	ComposeParams struct {
		Name    string `json:"name"`
		Content string `json:"content,omitempty"`
		Action  string `json:"action,omitempty"`
	}
	PathParams struct {
		Path      string   `json:"path"`
		To        string   `json:"to,omitempty"`
		Paths     []string `json:"paths,omitempty"`
		Content   string   `json:"content,omitempty"`
		Mode      string   `json:"mode,omitempty"`
		Owner     string   `json:"owner,omitempty"`
		Recursive bool     `json:"recursive,omitempty"`
		Overwrite bool     `json:"overwrite,omitempty"`
	}
	FWEnable struct {
		Extra []int `json:"extra"`
	}
	FWDelete struct {
		Num int `json:"num"`
	}
	CronApply struct {
		Jobs []cron.Job `json:"jobs"`
	}
	CronTail struct {
		ID    int64 `json:"id"`
		Lines int   `json:"lines"`
	}
	SvcAction struct {
		Name   string `json:"name"`
		Action string `json:"action"`
		Lines  int    `json:"lines"`
	}
	KillParams struct {
		PID    int    `json:"pid"`
		Signal string `json:"signal"`
	}
)

// RegisterOps wires the allowed operations. Add new capabilities here only.
func RegisterOps(s *Server, d Deps) {
	reg, am, cfg := d.Reg, d.Apps, d.Cfg

	s.Handle("ping", 5*time.Second, h(func(context.Context, none, sysx.LogFunc) (any, error) {
		return map[string]string{"version": d.Version}, nil
	}))

	// --- runtimes --------------------------------------------------------
	s.Handle("runtime.providers", quick, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		return reg.Infos(ctx), nil
	}))
	s.Handle("runtime.remote", time.Minute, h(func(ctx context.Context, p RuntimeParams, _ sysx.LogFunc) (any, error) {
		prov, err := reg.Get(p.Name)
		if err != nil {
			return nil, err
		}
		return prov.ListRemote(ctx)
	}))
	s.Handle("runtime.installed", quick, h(func(ctx context.Context, p RuntimeParams, _ sysx.LogFunc) (any, error) {
		prov, err := reg.Get(p.Name)
		if err != nil {
			return nil, err
		}
		return prov.ListInstalled(ctx)
	}))
	s.Handle("runtime.all_installed", time.Minute, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		res := map[string][]runtime.Version{}
		for _, n := range reg.Names() {
			prov, _ := reg.Get(n)
			if !prov.Info(ctx).Available {
				continue
			}
			if vs, err := prov.ListInstalled(ctx); err == nil {
				res[n] = vs
			}
		}
		return res, nil
	}))
	mutate := func(install bool) Handler {
		return h(func(ctx context.Context, p RuntimeParams, log sysx.LogFunc) (any, error) {
			prov, err := reg.Get(p.Name)
			if err != nil {
				return nil, err
			}
			defer reg.Lock(p.Name)()
			if install {
				return ok(prov.Install(ctx, p.Version, runtime.LogFunc(log)))
			}
			return ok(prov.Uninstall(ctx, p.Version, runtime.LogFunc(log)))
		})
	}
	s.Handle("runtime.install", 45*time.Minute, mutate(true))
	s.Handle("runtime.uninstall", 10*time.Minute, mutate(false))

	// --- apps ------------------------------------------------------------
	s.Handle("app.apply", medium, h(func(ctx context.Context, p AppApply, _ sysx.LogFunc) (any, error) {
		return ok(am.Apply(ctx, p.Spec, p.Start))
	}))
	s.Handle("app.control", time.Minute, h(func(ctx context.Context, p AppAction, _ sysx.LogFunc) (any, error) {
		return ok(am.Control(ctx, p.Name, p.Action))
	}))
	s.Handle("app.status", quick, h(func(ctx context.Context, p StatusParams, _ sysx.LogFunc) (any, error) {
		return apps.Statuses(ctx, p.Names)
	}))
	s.Handle("app.logs", follow, h(func(ctx context.Context, p LogsParams, log sysx.LogFunc) (any, error) {
		return ok(apps.Logs(ctx, apps.Unit(p.Name), p.Lines, p.Follow, log))
	}))
	s.Handle("app.deploy", long, h(func(ctx context.Context, p AppApply, log sysx.LogFunc) (any, error) {
		return ok(am.Deploy(ctx, p.Spec, log))
	}))
	s.Handle("app.releases", quick, h(func(ctx context.Context, p NameParams, _ sysx.LogFunc) (any, error) {
		return apps.Releases(p.Name)
	}))
	s.Handle("app.rollback", time.Minute, h(func(ctx context.Context, p AppRollback, _ sysx.LogFunc) (any, error) {
		return ok(am.Rollback(ctx, p.Name, p.Release))
	}))
	s.Handle("app.delete", medium, h(func(ctx context.Context, p DeleteParams, _ sysx.LogFunc) (any, error) {
		return ok(am.Delete(ctx, p.Name, p.Purge))
	}))
	s.Handle("app.deploykey", quick, h(func(ctx context.Context, p NameParams, _ sysx.LogFunc) (any, error) {
		k, err := am.DeployKey(ctx, p.Name)
		return map[string]string{"key": k}, err
	}))
	s.Handle("app.disk", time.Minute, h(func(ctx context.Context, p NameParams, _ sysx.LogFunc) (any, error) {
		return map[string]int64{"bytes": apps.DiskUsage(ctx, p.Name)}, nil
	}))

	// --- sites -------------------------------------------------------------
	s.Handle("nginx.status", quick, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		st := map[string]any{"installed": sites.NginxInstalled(), "running": false, "certs": sites.Certs()}
		if sites.NginxInstalled() {
			st["running"] = sysx.Systemctl(ctx, "is-active", "--quiet", "nginx") == nil
		}
		return st, nil
	}))
	s.Handle("nginx.install", long, h(func(ctx context.Context, _ none, log sysx.LogFunc) (any, error) {
		return ok(sites.InstallNginx(ctx, log))
	}))
	s.Handle("site.apply", medium, h(func(ctx context.Context, p sites.Spec, log sysx.LogFunc) (any, error) {
		return ok(sites.Apply(ctx, p, log))
	}))
	s.Handle("site.cert", medium, h(func(ctx context.Context, p sites.Spec, log sysx.LogFunc) (any, error) {
		return ok(sites.IssueCert(ctx, p, log))
	}))
	s.Handle("site.delete", medium, h(func(ctx context.Context, p DeleteParams, _ sysx.LogFunc) (any, error) {
		return ok(sites.Delete(ctx, p.Name, p.Purge))
	}))
	s.Handle("site.logs", quick, h(func(ctx context.Context, p LogsParams, _ sysx.LogFunc) (any, error) {
		if err := validateName(p.Name); err != nil {
			return nil, err
		}
		n := p.Lines
		if n <= 0 || n > 2000 {
			n = 200
		}
		res := map[string]string{}
		for _, kind := range []string{"access", "error"} {
			out, _ := sysx.Output(ctx, sysx.Opts{}, "tail", "-n", itoa(n), "/var/log/nginx/t11n-"+p.Name+"."+kind+".log")
			res[kind] = string(out)
		}
		return res, nil
	}))

	// --- databases -----------------------------------------------------------
	s.Handle("db.engines", quick, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		return dbs.Engines(ctx), nil
	}))
	s.Handle("db.install", long, h(func(ctx context.Context, p EngineParams, log sysx.LogFunc) (any, error) {
		return ok(dbs.Install(ctx, p.Engine, log))
	}))
	s.Handle("db.list", quick, h(func(ctx context.Context, p EngineParams, _ sysx.LogFunc) (any, error) {
		return dbs.List(ctx, p.Engine)
	}))
	s.Handle("db.create", time.Minute, h(func(ctx context.Context, p EngineParams, _ sysx.LogFunc) (any, error) {
		return ok(dbs.Create(ctx, p.Engine, p.Create))
	}))
	s.Handle("db.drop", time.Minute, h(func(ctx context.Context, p EngineParams, _ sysx.LogFunc) (any, error) {
		return ok(dbs.Drop(ctx, p.Engine, p.Name))
	}))
	s.Handle("db.dropuser", time.Minute, h(func(ctx context.Context, p EngineParams, _ sysx.LogFunc) (any, error) {
		return ok(dbs.DropUser(ctx, p.Engine, p.User))
	}))
	s.Handle("db.password", time.Minute, h(func(ctx context.Context, p EngineParams, _ sysx.LogFunc) (any, error) {
		return ok(dbs.SetPassword(ctx, p.Engine, p.User, p.Pass))
	}))

	// --- docker --------------------------------------------------------------
	s.Handle("docker.status", quick, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		return docker.GetStatus(ctx), nil
	}))
	s.Handle("docker.install", long, h(func(ctx context.Context, _ none, log sysx.LogFunc) (any, error) {
		return ok(docker.Install(ctx, log))
	}))
	s.Handle("docker.containers", quick, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		return docker.Containers(ctx)
	}))
	s.Handle("docker.action", time.Minute, h(func(ctx context.Context, p IDAction, _ sysx.LogFunc) (any, error) {
		return ok(docker.ContainerAction(ctx, p.ID, p.Action))
	}))
	s.Handle("docker.logs", follow, h(func(ctx context.Context, p LogsParams, log sysx.LogFunc) (any, error) {
		return ok(docker.Logs(ctx, p.Name, p.Lines, p.Follow, log))
	}))
	s.Handle("docker.run", long, h(func(ctx context.Context, p docker.RunSpec, log sysx.LogFunc) (any, error) {
		return ok(docker.Run(ctx, p, log))
	}))
	s.Handle("docker.images", quick, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		return docker.Images(ctx)
	}))
	s.Handle("docker.pull", long, h(func(ctx context.Context, p NameParams, log sysx.LogFunc) (any, error) {
		return ok(docker.Pull(ctx, p.Name, log))
	}))
	s.Handle("docker.rmi", time.Minute, h(func(ctx context.Context, p NameParams, _ sysx.LogFunc) (any, error) {
		return ok(docker.RemoveImage(ctx, p.Name))
	}))
	s.Handle("docker.prune", medium, h(func(ctx context.Context, _ none, log sysx.LogFunc) (any, error) {
		return ok(docker.Prune(ctx, log))
	}))
	s.Handle("compose.list", quick, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		return docker.Projects(ctx)
	}))
	s.Handle("compose.get", quick, h(func(ctx context.Context, p ComposeParams, _ sysx.LogFunc) (any, error) {
		c, err := docker.ReadProject(p.Name)
		return map[string]string{"content": c}, err
	}))
	s.Handle("compose.save", time.Minute, h(func(ctx context.Context, p ComposeParams, _ sysx.LogFunc) (any, error) {
		return ok(docker.SaveProject(ctx, p.Name, p.Content))
	}))
	s.Handle("compose.action", long, h(func(ctx context.Context, p ComposeParams, log sysx.LogFunc) (any, error) {
		return ok(docker.ProjectAction(ctx, p.Name, p.Action, log))
	}))
	s.Handle("compose.logs", time.Minute, h(func(ctx context.Context, p LogsParams, log sysx.LogFunc) (any, error) {
		return ok(docker.ProjectLogs(ctx, p.Name, p.Lines, log))
	}))
	s.Handle("compose.delete", medium, h(func(ctx context.Context, p ComposeParams, log sysx.LogFunc) (any, error) {
		return ok(docker.DeleteProject(ctx, p.Name, log))
	}))

	// --- files ---------------------------------------------------------------
	stage := StageDir(cfg)
	s.Handle("fs.list", quick, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return files.List(p.Path)
	}))
	s.Handle("fs.read", quick, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return files.Read(p.Path)
	}))
	s.Handle("fs.write", quick, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return ok(files.Write(p.Path, p.Content))
	}))
	s.Handle("fs.mkdir", quick, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return ok(files.Mkdir(p.Path))
	}))
	s.Handle("fs.touch", quick, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return ok(files.Touch(p.Path))
	}))
	s.Handle("fs.rename", quick, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return ok(files.Rename(p.Path, p.To))
	}))
	s.Handle("fs.copy", long, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return ok(files.Copy(ctx, p.Path, p.To))
	}))
	s.Handle("fs.delete", medium, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return ok(files.Delete(p.Paths))
	}))
	s.Handle("fs.chmod", medium, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return ok(files.Chmod(p.Path, p.Mode, p.Recursive))
	}))
	s.Handle("fs.chown", medium, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return ok(files.Chown(p.Path, p.Owner, p.Recursive))
	}))
	s.Handle("fs.import", medium, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return ok(files.Import(stage, p.Path, p.To, p.Overwrite))
	}))
	s.Handle("fs.export", long, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		staged, name, err := files.Export(ctx, stage, p.Path, cfg.PanelUID, cfg.PanelGID)
		return map[string]string{"staged": staged, "name": name}, err
	}))
	s.Handle("fs.extract", long, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return ok(files.Extract(ctx, p.Path, p.To))
	}))
	s.Handle("fs.compress", long, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return ok(files.Compress(ctx, p.Paths, p.To))
	}))
	s.Handle("fs.size", medium, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		n, err := files.DirSize(ctx, p.Path)
		return map[string]int64{"bytes": n}, err
	}))

	// --- terminal ----------------------------------------------------------------
	s.HandleRaw("terminal", func(ctx context.Context, raw json.RawMessage, in *bufio.Reader, out io.Writer) error {
		p, err := decode[terminal.Params](raw)
		if err != nil {
			return err
		}
		return terminal.Serve(ctx, p, in, out)
	})

	// --- firewall ----------------------------------------------------------------
	panelPort := cfg.Port()
	s.Handle("fw.status", quick, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		return firewall.Get(ctx)
	}))
	s.Handle("fw.install", long, h(func(ctx context.Context, _ none, log sysx.LogFunc) (any, error) {
		return ok(firewall.Install(ctx, log))
	}))
	s.Handle("fw.enable", time.Minute, h(func(ctx context.Context, p FWEnable, _ sysx.LogFunc) (any, error) {
		return ok(firewall.Enable(ctx, panelPort, p.Extra))
	}))
	s.Handle("fw.disable", time.Minute, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		return ok(firewall.Disable(ctx))
	}))
	s.Handle("fw.add", time.Minute, h(func(ctx context.Context, p firewall.AddReq, _ sysx.LogFunc) (any, error) {
		return ok(firewall.Add(ctx, p))
	}))
	s.Handle("fw.delete", time.Minute, h(func(ctx context.Context, p FWDelete, _ sysx.LogFunc) (any, error) {
		return ok(firewall.Delete(ctx, p.Num, panelPort))
	}))

	// --- cron ------------------------------------------------------------------
	s.Handle("cron.apply", quick, h(func(ctx context.Context, p CronApply, _ sysx.LogFunc) (any, error) {
		return ok(cron.Apply(ctx, p.Jobs))
	}))
	s.Handle("cron.run", long, h(func(ctx context.Context, p cron.Job, log sysx.LogFunc) (any, error) {
		return ok(cron.RunNow(ctx, p, log))
	}))
	s.Handle("cron.tail", quick, h(func(ctx context.Context, p CronTail, _ sysx.LogFunc) (any, error) {
		out, err := cron.Tail(ctx, p.ID, p.Lines)
		return map[string]string{"log": out}, err
	}))
	s.Handle("cron.rmlog", quick, h(func(ctx context.Context, p CronTail, _ sysx.LogFunc) (any, error) {
		cron.RemoveLog(p.ID)
		return ok(nil)
	}))
	s.Handle("system.users", quick, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		return systemUsers(), nil
	}))

	// --- services & processes --------------------------------------------------
	s.Handle("svc.list", quick, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		return services.List(ctx)
	}))
	s.Handle("svc.action", time.Minute, h(func(ctx context.Context, p SvcAction, _ sysx.LogFunc) (any, error) {
		return ok(services.Action(ctx, p.Name, p.Action))
	}))
	s.Handle("svc.logs", quick, h(func(ctx context.Context, p SvcAction, _ sysx.LogFunc) (any, error) {
		return services.Logs(ctx, p.Name, p.Lines)
	}))
	s.Handle("proc.kill", quick, h(func(ctx context.Context, p KillParams, _ sysx.LogFunc) (any, error) {
		return ok(services.Kill(p.PID, p.Signal))
	}))

	// --- backups ---------------------------------------------------------------
	s.Handle("backup.list", quick, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		return backup.List()
	}))
	s.Handle("backup.create", long, h(func(ctx context.Context, p backup.Req, log sysx.LogFunc) (any, error) {
		path, err := backup.Create(ctx, p, log)
		return map[string]string{"path": path}, err
	}))
	s.Handle("backup.delete", quick, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		return ok(backup.Delete(p.Path))
	}))
	s.Handle("backup.restore", long, h(func(ctx context.Context, p PathParams, log sysx.LogFunc) (any, error) {
		return ok(backup.Restore(ctx, p.Path, am, log))
	}))
	s.Handle("backup.upload", long, h(func(ctx context.Context, p PathParams, log sysx.LogFunc) (any, error) {
		c, err := backup.LoadS3()
		if err != nil || !c.Enabled {
			return nil, errors.New("S3 is not configured")
		}
		return ok(backup.Upload(ctx, c, p.Path, log))
	}))
	s.Handle("backup.export", long, h(func(ctx context.Context, p PathParams, _ sysx.LogFunc) (any, error) {
		if _, err := backup.Open(p.Path); err != nil {
			return nil, err
		}
		staged, name, err := files.Export(ctx, stage, p.Path, cfg.PanelUID, cfg.PanelGID)
		return map[string]string{"staged": staged, "name": name}, err
	}))
	s.Handle("s3.get", quick, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		return backup.Masked(), nil
	}))
	s.Handle("s3.save", quick, h(func(ctx context.Context, p backup.S3Config, _ sysx.LogFunc) (any, error) {
		if p.SecretKey != "" && p.SecretKey[0] == 0xe2 { // "•" placeholder from the UI
			p.SecretKey = ""
		}
		return ok(backup.SaveS3(p))
	}))
	s.Handle("s3.test", time.Minute, h(func(ctx context.Context, p backup.S3Config, _ sysx.LogFunc) (any, error) {
		return ok(backup.TestS3(ctx, p))
	}))

	// --- self update -------------------------------------------------------------
	s.Handle("update.check", time.Minute, h(func(ctx context.Context, _ none, _ sysx.LogFunc) (any, error) {
		r, err := selfupdate.Latest(ctx)
		return map[string]any{"current": d.Version, "latest": r}, err
	}))
	s.Handle("update.apply", 15*time.Minute, h(func(ctx context.Context, _ none, log sysx.LogFunc) (any, error) {
		return ok(selfupdate.Update(ctx, d.Version, log))
	}))
}
