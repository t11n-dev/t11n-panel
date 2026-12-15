package api

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net/http"
	"regexp"
	"time"

	"github.com/go-chi/chi/v5"

	"t11n/panel/internal/agent"
	"t11n/panel/internal/auth"
	"t11n/panel/internal/sysinfo"
)

// --- auth -----------------------------------------------------------------

func (s *Server) login(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if s.limiter.Blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "too many failed attempts, try again later")
		return
	}
	var body struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &body); err != nil || body.Username == "" || len(body.Password) > 1024 {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	u, err := s.store.Authenticate(r.Context(), body.Username, body.Password)
	if errors.Is(err, auth.ErrNotFound) {
		s.limiter.Fail(ip)
		writeErr(w, http.StatusUnauthorized, "wrong username or password")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	s.limiter.Reset(ip)
	token, csrf, err := s.store.CreateSession(r.Context(), u.ID)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: token, Path: "/", HttpOnly: true,
		Secure: s.cfg.SecureCookie, SameSite: http.SameSiteStrictMode, MaxAge: int(auth.SessionTTL.Seconds())})
	s.store.Audit(r.Context(), u.ID, "auth.login", "", ip)
	writeJSON(w, http.StatusOK, map[string]string{"username": u.Username, "csrf": csrf})
}

func (s *Server) me(w http.ResponseWriter, r *http.Request) {
	sess := sessionFrom(r)
	writeJSON(w, http.StatusOK, map[string]string{"username": sess.User.Username, "csrf": sess.CSRF})
}

func (s *Server) logout(w http.ResponseWriter, r *http.Request) {
	if c, err := r.Cookie(sessionCookie); err == nil {
		s.store.DeleteSession(r.Context(), c.Value)
	}
	http.SetCookie(w, &http.Cookie{Name: sessionCookie, Value: "", Path: "/", MaxAge: -1, HttpOnly: true,
		Secure: s.cfg.SecureCookie, SameSite: http.SameSiteStrictMode})
	writeJSON(w, http.StatusOK, map[string]bool{"ok": true})
}

// --- system ---------------------------------------------------------------

func (s *Server) systemInfo(w http.ResponseWriter, r *http.Request) {
	info, err := sysinfo.GetInfo(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, info)
}

func (s *Server) systemStats(w http.ResponseWriter, r *http.Request) {
	writeJSON(w, http.StatusOK, sysinfo.GetStats(r.Context()))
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

func (s *Server) listProviders(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "runtime.providers", nil)
}

func (s *Server) listRemote(w http.ResponseWriter, r *http.Request) {
	if name, ok := s.runtimeParam(w, r); ok {
		s.proxy(w, r, "runtime.remote", agent.RuntimeParams{Name: name})
	}
}

func (s *Server) listInstalled(w http.ResponseWriter, r *http.Request) {
	if name, ok := s.runtimeParam(w, r); ok {
		s.proxy(w, r, "runtime.installed", agent.RuntimeParams{Name: name})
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
		s.audit(r, op, name+"@"+body.Version)
		t := s.tasks.Start(s.baseCtx, fmt.Sprintf("%s %s %s", verb, name, body.Version),
			func(ctx context.Context, log func(string)) error {
				_, err := s.agent.Call(ctx, op, params, log)
				return err
			})
		writeJSON(w, http.StatusAccepted, t.Snapshot())
	}
}

// --- tasks ----------------------------------------------------------------

func (s *Server) getTask(w http.ResponseWriter, r *http.Request) {
	t, ok := s.tasks.Get(chi.URLParam(r, "id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	writeJSON(w, http.StatusOK, t.Snapshot())
}

// taskEvents streams a task's log over Server-Sent Events.
func (s *Server) taskEvents(w http.ResponseWriter, r *http.Request) {
	t, ok := s.tasks.Get(chi.URLParam(r, "id"))
	if !ok {
		writeErr(w, http.StatusNotFound, "task not found")
		return
	}
	rc := http.NewResponseController(w)
	w.Header().Set("Content-Type", "text/event-stream")
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("X-Accel-Buffering", "no")

	send := func(event string, v any) bool {
		b, _ := json.Marshal(v)
		if _, err := fmt.Fprintf(w, "event: %s\ndata: %s\n\n", event, b); err != nil {
			return false
		}
		return rc.Flush() == nil
	}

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
			if _, err := fmt.Fprint(w, ": ping\n\n"); err != nil || rc.Flush() != nil {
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
