package api

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"math/big"
	"mime"
	"net/http"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/coder/websocket"
	"github.com/go-chi/chi/v5"

	"t11n/panel/internal/agent"
	"t11n/panel/internal/backup"
	"t11n/panel/internal/cron"
	"t11n/panel/internal/dbs"
	"t11n/panel/internal/docker"
	"t11n/panel/internal/firewall"
	"t11n/panel/internal/terminal"
	"t11n/panel/internal/validate"
)

// --- databases ------------------------------------------------------------

var engineRe = regexp.MustCompile(`^(mariadb|postgresql|redis)$`)

func (s *Server) engine(w http.ResponseWriter, r *http.Request) (string, bool) {
	e := chi.URLParam(r, "engine")
	if !engineRe.MatchString(e) {
		writeErr(w, http.StatusBadRequest, "invalid engine")
		return "", false
	}
	return e, true
}

// genPassword returns n random letters and digits (safe in SQL quotes).
func genPassword(n int) string {
	const chars = "abcdefghijkmnopqrstuvwxyzABCDEFGHJKLMNPQRSTUVWXYZ23456789"
	b := make([]byte, n)
	for i := range b {
		k, _ := rand.Int(rand.Reader, big.NewInt(int64(len(chars))))
		b[i] = chars[k.Int64()]
	}
	return string(b)
}

func (s *Server) dbInstall(w http.ResponseWriter, r *http.Request) {
	if e, ok := s.engine(w, r); ok {
		writeJSON(w, http.StatusAccepted, s.startTask(r, "Install "+e, "db.install", agent.EngineParams{Engine: e}, "db.install", e))
	}
}

func (s *Server) dbList(w http.ResponseWriter, r *http.Request) {
	if e, ok := s.engine(w, r); ok {
		s.proxy(w, r, "db.list", agent.EngineParams{Engine: e})
	}
}

func (s *Server) dbCreate(w http.ResponseWriter, r *http.Request) {
	e, ok := s.engine(w, r)
	if !ok {
		return
	}
	var req dbs.CreateReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if req.User == "" {
		req.User = req.Name
	}
	if req.Password == "" {
		req.Password = genPassword(24)
	}
	if !s.call(w, r, "db.create", agent.EngineParams{Engine: e, Create: req}, "db.create", e+"/"+req.Name) {
		return
	}
	host := "127.0.0.1"
	port := map[string]int{"mariadb": 3306, "postgresql": 5432}[e]
	scheme := map[string]string{"mariadb": "mysql", "postgresql": "postgresql"}[e]
	writeJSON(w, http.StatusCreated, map[string]any{
		"name": req.Name, "user": req.User, "password": req.Password, "host": host, "port": port,
		"url": fmt.Sprintf("%s://%s:%s@%s:%d/%s", scheme, req.User, req.Password, host, port, req.Name),
	})
}

func (s *Server) dbDrop(w http.ResponseWriter, r *http.Request) {
	e, ok := s.engine(w, r)
	if !ok {
		return
	}
	name := chi.URLParam(r, "name")
	if s.call(w, r, "db.drop", agent.EngineParams{Engine: e, Name: name}, "db.drop", e+"/"+name) {
		okJSON(w)
	}
}

func (s *Server) dbDropUser(w http.ResponseWriter, r *http.Request) {
	e, ok := s.engine(w, r)
	if !ok {
		return
	}
	user := chi.URLParam(r, "user")
	if s.call(w, r, "db.dropuser", agent.EngineParams{Engine: e, User: user}, "db.dropuser", e+"/"+user) {
		okJSON(w)
	}
}

func (s *Server) dbPassword(w http.ResponseWriter, r *http.Request) {
	e, ok := s.engine(w, r)
	if !ok {
		return
	}
	user := chi.URLParam(r, "user")
	pw := genPassword(24)
	if s.call(w, r, "db.password", agent.EngineParams{Engine: e, User: user, Pass: pw}, "db.password", e+"/"+user) {
		writeJSON(w, http.StatusOK, map[string]string{"password": pw})
	}
}

// --- docker -------------------------------------------------------------------

func (s *Server) dockerRun(w http.ResponseWriter, r *http.Request) {
	var spec docker.RunSpec
	if err := readJSON(r, &spec); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	writeJSON(w, http.StatusAccepted, s.startTask(r, "Run container "+spec.Name, "docker.run", spec, "docker.run", spec.Image))
}

func (s *Server) dockerAction(w http.ResponseWriter, r *http.Request) {
	id, action := chi.URLParam(r, "id"), chi.URLParam(r, "action")
	if s.call(w, r, "docker.action", agent.IDAction{ID: id, Action: action}, "docker."+action, id) {
		okJSON(w)
	}
}

func (s *Server) dockerLogs(w http.ResponseWriter, r *http.Request) {
	id := chi.URLParam(r, "id")
	if r.URL.Query().Get("follow") == "1" {
		s.streamAgent(w, r, "docker.logs", agent.LogsParams{Name: id, Lines: 300, Follow: true})
		return
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	var lines []string
	if _, err := s.agent.Call(r.Context(), "docker.logs", agent.LogsParams{Name: id, Lines: n}, func(l string) { lines = append(lines, l) }); err != nil {
		agentErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lines)
}

func (s *Server) dockerPull(w http.ResponseWriter, r *http.Request) {
	var body agent.NameParams
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	writeJSON(w, http.StatusAccepted, s.startTask(r, "Pull "+body.Name, "docker.pull", body, "docker.pull", body.Name))
}

func (s *Server) dockerRmi(w http.ResponseWriter, r *http.Request) {
	var body agent.NameParams
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if s.call(w, r, "docker.rmi", body, "docker.rmi", body.Name) {
		okJSON(w)
	}
}

func (s *Server) composeGet(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "compose.get", agent.ComposeParams{Name: chi.URLParam(r, "name")})
}

func (s *Server) composeSave(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Content string `json:"content"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	name := chi.URLParam(r, "name")
	if s.call(w, r, "compose.save", agent.ComposeParams{Name: name, Content: body.Content}, "compose.save", name) {
		okJSON(w)
	}
}

func (s *Server) composeDelete(w http.ResponseWriter, r *http.Request) {
	name := chi.URLParam(r, "name")
	writeJSON(w, http.StatusAccepted, s.startTask(r, "Remove stack "+name, "compose.delete", agent.ComposeParams{Name: name}, "compose.delete", name))
}

func (s *Server) composeAction(w http.ResponseWriter, r *http.Request) {
	name, action := chi.URLParam(r, "name"), chi.URLParam(r, "action")
	writeJSON(w, http.StatusAccepted, s.startTask(r, "Stack "+name+": "+action, "compose.action",
		agent.ComposeParams{Name: name, Action: action}, "compose."+action, name))
}

func (s *Server) composeLogs(w http.ResponseWriter, r *http.Request) {
	var lines []string
	n, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	if _, err := s.agent.Call(r.Context(), "compose.logs", agent.LogsParams{Name: chi.URLParam(r, "name"), Lines: n},
		func(l string) { lines = append(lines, l) }); err != nil {
		agentErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lines)
}

// --- files --------------------------------------------------------------------

func (s *Server) fsList(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "fs.list", agent.PathParams{Path: r.URL.Query().Get("path")})
}

func (s *Server) fsRead(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "fs.read", agent.PathParams{Path: r.URL.Query().Get("path")})
}

func (s *Server) fsSize(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "fs.size", agent.PathParams{Path: r.URL.Query().Get("path")})
}

var fsOps = map[string]string{
	"write": "fs.write", "mkdir": "fs.mkdir", "touch": "fs.touch", "rename": "fs.rename", "copy": "fs.copy",
	"delete": "fs.delete", "chmod": "fs.chmod", "chown": "fs.chown", "extract": "fs.extract", "compress": "fs.compress",
}

func (s *Server) fsOp(w http.ResponseWriter, r *http.Request) {
	op, ok := fsOps[chi.URLParam(r, "op")]
	if !ok {
		writeErr(w, http.StatusNotFound, "unknown operation")
		return
	}
	var p agent.PathParams
	if err := readJSON(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	target := p.Path
	if len(p.Paths) > 0 {
		target = strings.Join(p.Paths, ", ")
	}
	if s.call(w, r, op, p, op, target) {
		okJSON(w)
	}
}

// fsUpload streams multipart files to the stage dir, then asks the agent
// to move each into place. Nothing is buffered in memory.
func (s *Server) fsUpload(w http.ResponseWriter, r *http.Request) {
	r.Body = http.MaxBytesReader(w, r.Body, 4<<30)
	dir := r.URL.Query().Get("path")
	if _, err := validate.AbsPath(dir); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid path")
		return
	}
	overwrite := r.URL.Query().Get("overwrite") == "1"
	mr, err := r.MultipartReader()
	if err != nil {
		writeErr(w, http.StatusBadRequest, "expected multipart upload")
		return
	}
	var done []string
	for {
		part, err := mr.NextPart()
		if err == io.EOF {
			break
		}
		if err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
		name := filepath.Base(part.FileName())
		if part.FormName() != "file" || name == "" || name == "." || name == ".." || strings.ContainsAny(name, "/\x00") {
			part.Close()
			continue
		}
		tmp, err := os.CreateTemp(s.stage, "up-*")
		if err != nil {
			writeErr(w, http.StatusInternalServerError, err.Error())
			return
		}
		_, err = io.Copy(tmp, part)
		tmp.Close()
		part.Close()
		if err != nil {
			os.Remove(tmp.Name())
			writeErr(w, http.StatusBadRequest, "upload interrupted")
			return
		}
		dest := filepath.Join(dir, name)
		_, err = s.agent.Call(r.Context(), "fs.import", agent.PathParams{Path: tmp.Name(), To: dest, Overwrite: overwrite}, nil)
		os.Remove(tmp.Name())
		if err != nil {
			agentErr(w, fmt.Errorf("%s: %w", name, err))
			return
		}
		done = append(done, name)
	}
	s.audit(r, "fs.upload", dir+": "+strings.Join(done, ", "))
	writeJSON(w, http.StatusOK, map[string]any{"uploaded": done})
}

// serveStaged streams a file the agent staged for us, then deletes it.
func (s *Server) serveStaged(w http.ResponseWriter, r *http.Request, op, path string) {
	var res struct {
		Staged string `json:"staged"`
		Name   string `json:"name"`
	}
	if err := s.agent.CallInto(r.Context(), op, agent.PathParams{Path: path}, &res); err != nil {
		agentErr(w, err)
		return
	}
	if filepath.Dir(res.Staged) != s.stage {
		writeErr(w, http.StatusInternalServerError, "unexpected staging path")
		return
	}
	defer os.Remove(res.Staged)
	f, err := os.Open(res.Staged)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	defer f.Close()
	st, _ := f.Stat()
	w.Header().Set("Content-Type", "application/octet-stream")
	w.Header().Set("Content-Disposition", mime.FormatMediaType("attachment", map[string]string{"filename": res.Name}))
	w.Header().Set("Content-Length", strconv.FormatInt(st.Size(), 10))
	w.Header().Set("Cache-Control", "no-store")
	s.audit(r, op, path)
	io.Copy(w, f)
}

func (s *Server) fsDownload(w http.ResponseWriter, r *http.Request) {
	s.serveStaged(w, r, "fs.export", r.URL.Query().Get("path"))
}

// --- terminal -----------------------------------------------------------------

// terminalWS bridges the browser (WebSocket) and a PTY in the agent. The
// websocket library rejects cross-origin handshakes, which together with
// the SameSite=Strict session cookie stops cross-site use.
func (s *Server) terminalWS(w http.ResponseWriter, r *http.Request) {
	cols, _ := strconv.Atoi(r.URL.Query().Get("cols"))
	rows, _ := strconv.Atoi(r.URL.Query().Get("rows"))
	cwd := r.URL.Query().Get("cwd")
	ws, err := websocket.Accept(w, r, nil)
	if err != nil {
		return
	}
	defer ws.CloseNow()
	ws.SetReadLimit(1 << 20)
	ctx, cancel := context.WithCancel(r.Context())
	defer cancel()

	conn, err := s.agent.Dial(ctx, "terminal", terminal.Params{Cols: uint16(cols), Rows: uint16(rows), Cwd: cwd})
	if err != nil {
		ws.Close(websocket.StatusInternalError, "agent unreachable")
		return
	}
	defer conn.Close()
	s.audit(r, "terminal.open", "")

	go func() { // browser → agent
		defer cancel()
		for {
			_, data, err := ws.Read(ctx)
			if err != nil {
				return
			}
			var m terminal.Msg
			if json.Unmarshal(data, &m) != nil || (m.Type != "data" && m.Type != "resize") {
				continue
			}
			b, _ := json.Marshal(m)
			if _, err := conn.Write(append(b, '\n')); err != nil {
				return
			}
		}
	}()
	sc := bufio.NewScanner(conn) // agent → browser
	sc.Buffer(make([]byte, 64*1024), 1<<20)
	for sc.Scan() {
		if err := ws.Write(ctx, websocket.MessageText, sc.Bytes()); err != nil {
			return
		}
	}
	ws.Close(websocket.StatusNormalClosure, "")
}

// --- firewall -----------------------------------------------------------------

func (s *Server) fwEnable(w http.ResponseWriter, r *http.Request) {
	var body agent.FWEnable
	readJSON(r, &body)
	if s.call(w, r, "fw.enable", body, "fw.enable", "") {
		okJSON(w)
	}
}

func (s *Server) fwSimple(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if s.call(w, r, op, nil, op, "") {
			okJSON(w)
		}
	}
}

func (s *Server) fwAdd(w http.ResponseWriter, r *http.Request) {
	var req firewall.AddReq
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if s.call(w, r, "fw.add", req, "fw.add", req.Action+" "+req.Port) {
		okJSON(w)
	}
}

func (s *Server) fwDelete(w http.ResponseWriter, r *http.Request) {
	n, err := strconv.Atoi(chi.URLParam(r, "num"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid rule")
		return
	}
	if s.call(w, r, "fw.delete", agent.FWDelete{Num: n}, "fw.delete", strconv.Itoa(n)) {
		okJSON(w)
	}
}

// --- cron ---------------------------------------------------------------------

func (s *Server) applyCron(ctx context.Context) error {
	jobs, err := s.st.CronJobs(ctx)
	if err != nil {
		return err
	}
	_, err = s.agent.Call(ctx, "cron.apply", agent.CronApply{Jobs: jobs}, nil)
	return err
}

func (s *Server) cronList(w http.ResponseWriter, r *http.Request) {
	jobs, err := s.st.CronJobs(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if jobs == nil {
		jobs = []cron.Job{}
	}
	writeJSON(w, http.StatusOK, jobs)
}

func cronID(r *http.Request) int64 {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	return id
}

func (s *Server) cronSave(w http.ResponseWriter, r *http.Request) {
	var j cron.Job
	if err := readJSON(r, &j); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	j.ID = cronID(r)
	if err := j.Validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	var old *cron.Job
	if j.ID != 0 {
		o, err := s.st.CronJob(r.Context(), j.ID)
		if err != nil {
			writeErr(w, http.StatusNotFound, "job not found")
			return
		}
		old = &o
	}
	id, err := s.st.SaveCronJob(r.Context(), j)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.applyCron(r.Context()); err != nil {
		if old != nil {
			s.st.SaveCronJob(r.Context(), *old)
		} else {
			s.st.DeleteCronJob(r.Context(), id)
		}
		agentErr(w, err)
		return
	}
	s.audit(r, "cron.save", j.Name)
	writeJSON(w, http.StatusOK, map[string]int64{"id": id})
}

func (s *Server) cronDelete(w http.ResponseWriter, r *http.Request) {
	id := cronID(r)
	if err := s.st.DeleteCronJob(r.Context(), id); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	if err := s.applyCron(r.Context()); err != nil {
		agentErr(w, err)
		return
	}
	s.agent.Call(r.Context(), "cron.rmlog", agent.CronTail{ID: id}, nil)
	s.audit(r, "cron.delete", strconv.FormatInt(id, 10))
	okJSON(w)
}

func (s *Server) cronRun(w http.ResponseWriter, r *http.Request) {
	j, err := s.st.CronJob(r.Context(), cronID(r))
	if err != nil {
		writeErr(w, http.StatusNotFound, "job not found")
		return
	}
	writeJSON(w, http.StatusAccepted, s.startTask(r, "Run job "+j.Name, "cron.run", j, "cron.run", j.Name))
}

func (s *Server) cronLog(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "cron.tail", agent.CronTail{ID: cronID(r), Lines: 300})
}

// --- services -------------------------------------------------------------------

func (s *Server) svcAction(w http.ResponseWriter, r *http.Request) {
	name, action := chi.URLParam(r, "name"), chi.URLParam(r, "action")
	if s.call(w, r, "svc.action", agent.SvcAction{Name: name, Action: action}, "service."+action, name) {
		okJSON(w)
	}
}

func (s *Server) svcLogs(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	s.proxy(w, r, "svc.logs", agent.SvcAction{Name: chi.URLParam(r, "name"), Lines: n})
}

// --- backups --------------------------------------------------------------------

func (s *Server) backupCreate(w http.ResponseWriter, r *http.Request) {
	var req backup.Req
	if err := readJSON(r, &req); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	writeJSON(w, http.StatusAccepted, s.startTask(r, "Backup "+req.Kind+" "+req.Name, "backup.create", req, "backup.create", req.Kind+"/"+req.Name))
}

func pathBody(w http.ResponseWriter, r *http.Request) (agent.PathParams, bool) {
	var p agent.PathParams
	if err := readJSON(r, &p); err != nil || p.Path == "" {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return p, false
	}
	return p, true
}

func (s *Server) backupDelete(w http.ResponseWriter, r *http.Request) {
	if p, ok := pathBody(w, r); ok && s.call(w, r, "backup.delete", p, "backup.delete", p.Path) {
		okJSON(w)
	}
}

func (s *Server) backupRestore(w http.ResponseWriter, r *http.Request) {
	if p, ok := pathBody(w, r); ok {
		writeJSON(w, http.StatusAccepted, s.startTask(r, "Restore "+filepath.Base(p.Path), "backup.restore", p, "backup.restore", p.Path))
	}
}

func (s *Server) backupUpload(w http.ResponseWriter, r *http.Request) {
	if p, ok := pathBody(w, r); ok {
		writeJSON(w, http.StatusAccepted, s.startTask(r, "Upload "+filepath.Base(p.Path), "backup.upload", p, "backup.upload", p.Path))
	}
}

func (s *Server) backupDownload(w http.ResponseWriter, r *http.Request) {
	s.serveStaged(w, r, "backup.export", r.URL.Query().Get("path"))
}

func (s *Server) s3Save(w http.ResponseWriter, r *http.Request) {
	var c backup.S3Config
	if err := readJSON(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if s.call(w, r, "s3.save", c, "backup.s3", c.Bucket) {
		okJSON(w)
	}
}

func (s *Server) s3Test(w http.ResponseWriter, r *http.Request) {
	var c backup.S3Config
	if err := readJSON(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if s.call(w, r, "s3.test", c, "", "") {
		okJSON(w)
	}
}

// --- settings & update ------------------------------------------------------------

func (s *Server) getSettings(w http.ResponseWriter, r *http.Request) {
	host, _ := os.Hostname()
	writeJSON(w, http.StatusOK, map[string]any{
		"acme_email": s.st.Setting(r.Context(), settingACMEEmail),
		"version":    s.version,
		"port":       s.cfg.Port(),
		"entrance":   s.cfg.Entrance,
		"hostname":   host,
		"tls":        s.cfg.TLSCert != "",
	})
}

func (s *Server) putSettings(w http.ResponseWriter, r *http.Request) {
	var body struct {
		ACMEEmail string `json:"acme_email"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	body.ACMEEmail = strings.TrimSpace(strings.ToLower(body.ACMEEmail))
	if body.ACMEEmail != "" {
		if err := validate.Email(body.ACMEEmail); err != nil {
			writeErr(w, http.StatusBadRequest, err.Error())
			return
		}
	}
	s.st.SetSetting(r.Context(), settingACMEEmail, body.ACMEEmail)
	s.audit(r, "settings.save", "")
	okJSON(w)
}

func (s *Server) auditLog(w http.ResponseWriter, r *http.Request) {
	n, _ := strconv.Atoi(r.URL.Query().Get("limit"))
	es, err := s.st.Audit(r.Context(), n)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, es)
}

func (s *Server) checkUpdate(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 20*time.Second)
	defer cancel()
	raw, err := s.agent.Call(ctx, "update.check", nil, nil)
	if err != nil {
		if errors.Is(err, context.DeadlineExceeded) {
			writeErr(w, http.StatusGatewayTimeout, "GitHub did not answer")
			return
		}
		agentErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Write(raw)
}

func (s *Server) applyUpdate(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusAccepted, s.startTask(r, "Update t11n panel", "update.apply", nil, "panel.update", s.version))
}
