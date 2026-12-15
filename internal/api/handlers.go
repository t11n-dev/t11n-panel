package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"strconv"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/pquerna/otp/totp"

	"t11n/panel/internal/agent"
	"t11n/panel/internal/auth"
	"t11n/panel/internal/sysinfo"
)

// --- generic agent proxies ---------------------------------------------------

func (s *Server) proxy(w http.ResponseWriter, r *http.Request, op string, params any) {
	raw, err := s.agent.Call(r.Context(), op, params, nil)
	if err != nil {
		agentErr(w, err)
		return
	}
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.Write(raw)
}

func (s *Server) agentGet(op string, params any) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) { s.proxy(w, r, op, params) }
}

// call runs an agent op and replies {"ok":true} or the error.
func (s *Server) call(w http.ResponseWriter, r *http.Request, op string, params any, auditAction, target string) bool {
	if auditAction != "" {
		s.audit(r, auditAction, target)
	}
	if _, err := s.agent.Call(r.Context(), op, params, nil); err != nil {
		agentErr(w, err)
		return false
	}
	return true
}

func okJSON(w http.ResponseWriter) { writeJSON(w, http.StatusOK, map[string]bool{"ok": true}) }

// startTask runs an agent op in the background with its log streamed to a task.
func (s *Server) startTask(r *http.Request, title, op string, params any, auditAction, target string) *taskRef {
	if auditAction != "" {
		s.audit(r, auditAction, target)
	}
	t := s.tasks.Start(s.baseCtx, title, func(ctx context.Context, log func(string)) error {
		_, err := s.agent.Call(ctx, op, params, log)
		return err
	})
	snap := t.Snapshot()
	return &taskRef{ID: snap.ID, Title: snap.Title, Status: string(snap.Status)}
}

type taskRef struct {
	ID     string `json:"id"`
	Title  string `json:"title"`
	Status string `json:"status"`
}

func (s *Server) agentTask(title, op, auditAction string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		writeJSON(w, http.StatusAccepted, s.startTask(r, title, op, nil, auditAction, ""))
	}
}

// --- auth -----------------------------------------------------------------

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if s.limiter.Blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "too many failed attempts, try again in 15 minutes")
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
		Code     string `json:"code"`
	}
	if err := readJSON(r, &body); err != nil || body.Username == "" || len(body.Password) > 1024 {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	u, err := s.auth.Authenticate(r.Context(), body.Username, body.Password)
	if errors.Is(err, auth.ErrNotFound) {
		s.limiter.Fail(ip)
		writeErr(w, http.StatusUnauthorized, "wrong username or password")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	if secret, _ := s.auth.TOTPSecret(r.Context(), u.ID); secret != "" {
		if body.Code == "" {
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "two-factor code required", "totp_required": true})
			return
		}
		if !totp.Validate(body.Code, secret) {
			s.limiter.Fail(ip)
			writeJSON(w, http.StatusUnauthorized, map[string]any{"error": "invalid two-factor code", "totp_required": true})
			return
		}
	}
	s.limiter.Reset(ip)
	token, csrf, err := s.auth.CreateSession(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		Secure: s.cfg.SecureCookie, SameSite: http.SameSiteStrictMode, MaxAge: int(auth.SessionTTL.Seconds())})
	s.auth.Audit(r.Context(), u.ID, "auth.login", "", ip)
	writeJSON(w, http.StatusOK, map[string]string{"username": u.Username, "csrf": csrf})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	secret, _ := s.auth.TOTPSecret(r.Context(), sess.User.ID)
	writeJSON(w, http.StatusOK, map[string]any{
		"username": sess.User.Username, "csrf": sess.CSRF, "totp": secret != "",
		"sessions": s.auth.SessionCount(r.Context(), sess.User.ID), "version": s.version,
	})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	s.auth.DeleteSession(r.Context(), sessionFrom(r).Token)
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: s.cfg.SecureCookie, SameSite: http.SameSiteStrictMode})
	okJSON(w)
}

func (s *Server) changePassword(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Current string `json:"current"`
		New     string `json:"new"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if len(body.New) < 10 || len(body.New) > 256 {
		writeErr(w, http.StatusBadRequest, "new password must be 10-256 characters")
		return
	}
	sess := sessionFrom(r)
	if ok, err := s.auth.CheckPassword(r.Context(), sess.User.ID, body.Current); err != nil || !ok {
		writeErr(w, http.StatusForbidden, "current password is wrong")
		return
	}
	if err := s.auth.ChangePassword(r.Context(), sess.User.ID, body.New, sess.Token); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	s.audit(r, "auth.password", "")
	okJSON(w)
}

func (s *Server) totpSetup(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	key, err := totp.Generate(totp.GenerateOpts{Issuer: "T11N Panel", AccountName: sess.User.Username})
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"secret": key.Secret(), "url": key.URL()})
}

func (s *Server) totpEnable(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Secret string `json:"secret"`
		Code   string `json:"code"`
	}
	if err := readJSON(r, &body); err != nil || len(body.Secret) < 16 || len(body.Secret) > 128 {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if !totp.Validate(body.Code, body.Secret) {
		writeErr(w, http.StatusBadRequest, "code does not match: check the time on your phone")
		return
	}
	if err := s.auth.SetTOTPSecret(r.Context(), sessionFrom(r).User.ID, body.Secret); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	s.audit(r, "auth.totp.enable", "")
	okJSON(w)
}

func (s *Server) totpDisable(w http.ResponseWriter, r *http.Request) {
	var body struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	sess := sessionFrom(r)
	if ok, err := s.auth.CheckPassword(r.Context(), sess.User.ID, body.Password); err != nil || !ok {
		writeErr(w, http.StatusForbidden, "password is wrong")
		return
	}
	s.auth.SetTOTPSecret(r.Context(), sess.User.ID, "")
	s.audit(r, "auth.totp.disable", "")
	okJSON(w)
}

func (s *Server) revokeSessions(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	s.auth.RevokeOtherSessions(r.Context(), sess.User.ID, sess.Token)
	s.audit(r, "auth.sessions.revoke", "")
	okJSON(w)
}

// --- system -----------------------------------------------------------------

func (s *Server) systemInfo(w http.ResponseWriter, r *http.Request) {
	info, err := sysinfo.GetInfo(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) systemStats(w http.ResponseWriter, r *http.Request) {
	st, hist := s.stats.Snapshot(r.Context())
	writeJSON(w, http.StatusOK, map[string]any{"stats": st, "history": hist})
}

func (s *Server) processes(w http.ResponseWriter, r *http.Request) {
	ps, err := sysinfo.Processes(r.Context(), 60)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ps)
}

func (s *Server) ports(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, sysinfo.ListeningPorts(r.Context()))
}

func (s *Server) killProcess(w http.ResponseWriter, r *http.Request) {
	pid, err := strconv.Atoi(chi.URLParam(r, "pid"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid pid")
		return
	}
	sig := r.URL.Query().Get("signal")
	if s.call(w, r, "proc.kill", agent.KillParams{PID: pid, Signal: sig}, "proc.kill", strconv.Itoa(pid)) {
		okJSON(w)
	}
}

// overview feeds the dashboard cards in one round trip.
func (s *Server) overview(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), 10*time.Second)
	defer cancel()
	res := map[string]any{"version": s.version}
	appList, _ := s.st.Apps(ctx)
	names := make([]string, 0, len(appList))
	for _, a := range appList {
		names = append(names, a.Spec.Name)
	}
	var statuses map[string]json.RawMessage
	if len(names) > 0 {
		s.agent.CallInto(ctx, "app.status", agent.StatusParams{Names: names}, &statuses)
	}
	running := 0
	for _, raw := range statuses {
		var st struct {
			State string `json:"state"`
		}
		json.Unmarshal(raw, &st)
		if st.State == "active" {
			running++
		}
	}
	siteList, _ := s.st.Sites(ctx)
	jobs, _ := s.st.CronJobs(ctx)
	res["apps"] = map[string]int{"total": len(appList), "running": running}
	res["sites"] = len(siteList)
	res["cron"] = len(jobs)
	var dock struct {
		Installed bool `json:"installed"`
		Running   bool `json:"running"`
	}
	s.agent.CallInto(ctx, "docker.status", nil, &dock)
	res["docker"] = dock
	var engines []map[string]any
	s.agent.CallInto(ctx, "db.engines", nil, &engines)
	res["databases"] = engines
	writeJSON(w, http.StatusOK, res)
}

// --- runtimes -------------------------------------------------------------

var runtimeName = regexp.MustCompile(`^[a-z]{1,16}$`)

func (s *Server) runtimeParam(w http.ResponseWriter, r *http.Request) (string, bool) {
	name := chi.URLParam(r, "name")
	if !runtimeName.MatchString(name) {
		writeErr(w, http.StatusBadRequest, "invalid runtime")
		return "", false
	}
	return name, true
}

func (s *Server) runtimeRead(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		if name, ok := s.runtimeParam(w, r); ok {
			s.proxy(w, r, op, agent.RuntimeParams{Name: name})
		}
	}
}

func (s *Server) mutateRuntime(install bool) http.HandlerFunc {
	op, verb := "runtime.uninstall", "Uninstall"
	if install {
		op, verb = "runtime.install", "Install"
	}
	return func(w http.ResponseWriter, r *http.Request) {
		name, ok := s.runtimeParam(w, r)
		if !ok {
			return
		}
		var body struct {
			Version string `json:"version"`
		}
		if err := readJSON(r, &body); err != nil || body.Version == "" || len(body.Version) > 64 {
			writeErr(w, http.StatusBadRequest, "invalid request")
			return
		}
		params := agent.RuntimeParams{Name: name, Version: body.Version}
		writeJSON(w, http.StatusAccepted, s.startTask(r, fmt.Sprintf("%s %s %s", verb, name, body.Version), op, params, op, name+"@"+body.Version))
	}
}

// --- tasks ----------------------------------------------------------------

func (s *Server) listTasks(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, s.tasks.List())
}

func (s *Server) getTask(w http.ResponseWriter, r *http.Request) {
	t, ok := s.tasks.Get(chi.URLParam(r, "id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	writeJSON(w, http.StatusOK, t.Snapshot())
}

// sse prepares a Server-Sent Events response.
func sse(w http.ResponseWriter) func(event string, v any) bool {
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")
	return func(event string, v any) bool {
		b, _ := json.Marshal(v)
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}
}

// taskEvents streams a task's log over Server-Sent Events.
func (s *Server) taskEvents(w http.ResponseWriter, r *http.Request) {
	t, ok := s.tasks.Get(chi.URLParam(r, "id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	send := sse(w)
	backlog, ch, unsub := t.Subscribe()
	defer unsub()
	for _, l := range backlog {
		if !send("log", l) {
			return
		}
	}
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if !send("ping", "") {
				return
			}
		case l, open := <-ch:
			if !open {
				send("done", t.Snapshot())
				return
			}
			if !send("log", l) {
				return
			}
		}
	}
}

// streamAgent relays a following agent op (logs -f) over SSE.
func (s *Server) streamAgent(w http.ResponseWriter, r *http.Request, op string, params any) {
	send := sse(w)
	lines := make(chan string, 256)
	go func() {
		defer close(lines)
		s.agent.Call(r.Context(), op, params, func(l string) {
			select {
			case lines <- l:
			default:
			}
		})
	}()
	ping := time.NewTicker(20 * time.Second)
	defer ping.Stop()
	for {
		select {
		case <-r.Context().Done():
			return
		case <-ping.C:
			if !send("ping", "") {
				return
			}
		case l, open := <-lines:
			if !open {
				send("done", "")
				return
			}
			if !send("log", l) {
				return
			}
		}
	}
}
