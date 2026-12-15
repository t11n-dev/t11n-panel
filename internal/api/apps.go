package api

import (
	"context"
	"crypto/subtle"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"net/http"
	"strconv"
	"strings"

	"github.com/go-chi/chi/v5"

	"t11n/panel/internal/agent"
	"t11n/panel/internal/apps"
	"t11n/panel/internal/auth"
	"t11n/panel/internal/store"
	"t11n/panel/internal/validate"
)

func (s *Server) appName(w http.ResponseWriter, r *http.Request) (string, bool) {
	name := chi.URLParam(r, "name")
	if validate.Name(name) != nil {
		writeErr(w, http.StatusBadRequest, "invalid app name")
		return "", false
	}
	return name, true
}

type appView struct {
	store.App
	Status  json.RawMessage `json:"status,omitempty"`
	Webhook string          `json:"webhook,omitempty"`
}

func (s *Server) statuses(ctx context.Context, names []string) map[string]json.RawMessage {
	res := map[string]json.RawMessage{}
	if len(names) > 0 {
		s.agent.CallInto(ctx, "app.status", agent.StatusParams{Names: names}, &res)
	}
	return res
}

func (s *Server) listApps(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.Apps(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	names := make([]string, 0, len(list))
	for _, a := range list {
		names = append(names, a.Spec.Name)
	}
	st := s.statuses(r.Context(), names)
	res := make([]appView, 0, len(list))
	for _, a := range list {
		res = append(res, appView{App: a, Status: st[a.Spec.Name]})
	}
	writeJSON(w, http.StatusOK, res)
}

func webhookURL(r *http.Request, a store.App) string {
	scheme := "https"
	if r.TLS == nil {
		scheme = "http"
	}
	return fmt.Sprintf("%s://%s/hooks/deploy/%s/%s", scheme, r.Host, a.Spec.Name, a.WebhookToken)
}

func (s *Server) getApp(w http.ResponseWriter, r *http.Request) {
	name, ok := s.appName(w, r)
	if !ok {
		return
	}
	a, err := s.st.App(r.Context(), name)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "app not found")
		return
	}
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var releases json.RawMessage
	if raw, err := s.agent.Call(r.Context(), "app.releases", agent.NameParams{Name: name}, nil); err == nil {
		releases = raw
	}
	writeJSON(w, http.StatusOK, map[string]any{
		"app":      appView{App: a, Status: s.statuses(r.Context(), []string{name})[name], Webhook: webhookURL(r, a)},
		"releases": releases,
	})
}

// checkPort refuses a port another app already uses.
func (s *Server) checkPort(ctx context.Context, spec apps.Spec) error {
	if spec.Port == 0 {
		return nil
	}
	if spec.Port == s.cfg.Port() {
		return errors.New("that port is used by the panel")
	}
	list, err := s.st.Apps(ctx)
	if err != nil {
		return err
	}
	for _, a := range list {
		if a.Spec.Name != spec.Name && a.Spec.Port == spec.Port {
			return fmt.Errorf("port %d is already used by app %s", spec.Port, a.Spec.Name)
		}
	}
	return nil
}

func (s *Server) createApp(w http.ResponseWriter, r *http.Request) {
	var spec apps.Spec
	if err := readJSON(r, &spec); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if err := spec.Validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if err := s.checkPort(r.Context(), spec); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.st.App(r.Context(), spec.Name); err == nil {
		writeErr(w, http.StatusConflict, "an app with this name exists")
		return
	}
	s.audit(r, "app.create", spec.Name)
	// Without a repository there is nothing to run yet: just install the unit.
	if _, err := s.agent.Call(r.Context(), "app.apply", agent.AppApply{Spec: spec, Start: false}, nil); err != nil {
		agentErr(w, err)
		return
	}
	if err := s.st.CreateApp(r.Context(), spec, auth.RandomToken(24)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	res := map[string]any{"ok": true}
	if spec.Repo != "" {
		res["task"] = s.startDeploy(r, spec, "create")
	}
	writeJSON(w, http.StatusCreated, res)
}

func (s *Server) updateApp(w http.ResponseWriter, r *http.Request) {
	name, ok := s.appName(w, r)
	if !ok {
		return
	}
	var spec apps.Spec
	if err := readJSON(r, &spec); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	spec.Name = name
	if err := spec.Validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if _, err := s.st.App(r.Context(), name); err != nil {
		writeErr(w, http.StatusNotFound, "app not found")
		return
	}
	if err := s.checkPort(r.Context(), spec); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	if !s.call(w, r, "app.apply", agent.AppApply{Spec: spec}, "app.update", name) {
		return
	}
	if err := s.st.UpdateApp(r.Context(), spec); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	okJSON(w)
}

func (s *Server) deleteApp(w http.ResponseWriter, r *http.Request) {
	name, ok := s.appName(w, r)
	if !ok {
		return
	}
	purge := r.URL.Query().Get("purge") == "1"
	if !s.call(w, r, "app.delete", agent.DeleteParams{Name: name, Purge: purge}, "app.delete", name) {
		return
	}
	s.st.DeleteApp(r.Context(), name)
	okJSON(w)
}

func (s *Server) controlApp(w http.ResponseWriter, r *http.Request) {
	name, ok := s.appName(w, r)
	if !ok {
		return
	}
	action := chi.URLParam(r, "action")
	if s.call(w, r, "app.control", agent.AppAction{Name: name, Action: action}, "app."+action, name) {
		okJSON(w)
	}
}

// startDeploy runs a deploy as a task and records it in the history.
func (s *Server) startDeploy(r *http.Request, spec apps.Spec, trigger string) *taskRef {
	if r != nil {
		s.audit(r, "app.deploy", spec.Name)
	}
	var id int64
	t := s.tasks.Start(s.baseCtx, "Deploy "+spec.Name, func(ctx context.Context, log func(string)) error {
		_, err := s.agent.Call(ctx, "app.deploy", agent.AppApply{Spec: spec}, log)
		return err
	})
	id, _ = s.st.StartDeploy(s.baseCtx, spec.Name, trigger, t.ID)
	go func() {
		<-t.Done()
		snap := t.Snapshot()
		status := "success"
		if snap.Status == "failed" {
			status = "failed"
		}
		lines := t.Lines()
		if snap.Error != "" {
			lines = append(lines, "✗ "+snap.Error)
		}
		s.st.FinishDeploy(context.Background(), id, status, strings.Join(lines, "\n"))
	}()
	snap := t.Snapshot()
	return &taskRef{ID: snap.ID, Title: snap.Title, Status: string(snap.Status)}
}

func (s *Server) deployApp(w http.ResponseWriter, r *http.Request) {
	name, ok := s.appName(w, r)
	if !ok {
		return
	}
	a, err := s.st.App(r.Context(), name)
	if err != nil {
		writeErr(w, http.StatusNotFound, "app not found")
		return
	}
	if a.Spec.Repo == "" {
		writeErr(w, http.StatusBadRequest, "set a Git repository first")
		return
	}
	writeJSON(w, http.StatusAccepted, s.startDeploy(r, a.Spec, "manual"))
}

func (s *Server) rollbackApp(w http.ResponseWriter, r *http.Request) {
	name, ok := s.appName(w, r)
	if !ok {
		return
	}
	var body struct {
		Release string `json:"release"`
	}
	if err := readJSON(r, &body); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if s.call(w, r, "app.rollback", agent.AppRollback{Name: name, Release: body.Release}, "app.rollback", name+"@"+body.Release) {
		okJSON(w)
	}
}

func (s *Server) appLogs(w http.ResponseWriter, r *http.Request) {
	name, ok := s.appName(w, r)
	if !ok {
		return
	}
	n, _ := strconv.Atoi(r.URL.Query().Get("lines"))
	var lines []string
	if _, err := s.agent.Call(r.Context(), "app.logs", agent.LogsParams{Name: name, Lines: n}, func(l string) { lines = append(lines, l) }); err != nil {
		agentErr(w, err)
		return
	}
	writeJSON(w, http.StatusOK, lines)
}

func (s *Server) appLogStream(w http.ResponseWriter, r *http.Request) {
	name, ok := s.appName(w, r)
	if !ok {
		return
	}
	s.streamAgent(w, r, "app.logs", agent.LogsParams{Name: name, Lines: 200, Follow: true})
}

func (s *Server) appDeploys(w http.ResponseWriter, r *http.Request) {
	name, ok := s.appName(w, r)
	if !ok {
		return
	}
	ds, err := s.st.Deploys(r.Context(), name)
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusOK, ds)
}

func (s *Server) appDeployLog(w http.ResponseWriter, r *http.Request) {
	name, ok := s.appName(w, r)
	if !ok {
		return
	}
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	log, err := s.st.DeployLog(r.Context(), name, id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	writeJSON(w, http.StatusOK, map[string]string{"log": log})
}

func (s *Server) appDeployKey(w http.ResponseWriter, r *http.Request) {
	if name, ok := s.appName(w, r); ok {
		s.proxy(w, r, "app.deploykey", agent.NameParams{Name: name})
	}
}

func (s *Server) rotateWebhook(w http.ResponseWriter, r *http.Request) {
	name, ok := s.appName(w, r)
	if !ok {
		return
	}
	if err := s.st.SetWebhookToken(r.Context(), name, auth.RandomToken(24)); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	s.audit(r, "app.webhook.rotate", name)
	okJSON(w)
}

// webhook: POST /hooks/deploy/{name}/{token}. Works with GitHub, GitLab,
// Gitea and plain curl. Pushes to other branches are ignored.
func (s *Server) webhook(w http.ResponseWriter, r *http.Request) {
	ip := clientIP(r)
	if s.hookLimit.Blocked(ip) {
		writeErr(w, http.StatusTooManyRequests, "too many requests")
		return
	}
	name := chi.URLParam(r, "name")
	a, err := s.st.App(r.Context(), name)
	if err != nil || subtle.ConstantTimeCompare([]byte(chi.URLParam(r, "token")), []byte(a.WebhookToken)) != 1 {
		s.hookLimit.Fail(ip)
		writeErr(w, http.StatusNotFound, "not found")
		return
	}
	var payload struct {
		Ref string `json:"ref"`
	}
	body, _ := io.ReadAll(io.LimitReader(r.Body, 5<<20))
	json.Unmarshal(body, &payload)
	if payload.Ref != "" && a.Spec.Branch != "" && payload.Ref != "refs/heads/"+a.Spec.Branch {
		writeJSON(w, http.StatusOK, map[string]string{"skipped": "push to " + payload.Ref})
		return
	}
	if a.Spec.Repo == "" {
		writeErr(w, http.StatusBadRequest, "app has no repository")
		return
	}
	s.auth.Audit(r.Context(), 0, "app.deploy.webhook", name, ip)
	t := s.startDeploy(nil, a.Spec, "webhook")
	writeJSON(w, http.StatusAccepted, t)
}
