// Package api is the HTTP layer of the unprivileged panel process.
package api

import (
	"context"
	"crypto/hmac"
	"crypto/sha256"
	"crypto/subtle"
	"encoding/hex"
	"encoding/json"
	"errors"
	"io/fs"
	"log/slog"
	"net"
	"net/http"
	"path"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"
	"github.com/go-chi/chi/v5/middleware"

	"t11n/panel/internal/agent"
	"t11n/panel/internal/auth"
	"t11n/panel/internal/config"
	"t11n/panel/internal/store"
	"t11n/panel/internal/sysinfo"
	"t11n/panel/internal/tasks"
	"t11n/panel/internal/webui"
)

const (
	sessionCookie  = "t11n_session"
	entranceCookie = "t11n_entrance"
)

type Server struct {
	cfg       config.Config
	version   string
	secret    []byte // signs the entrance cookie
	auth      *auth.Store
	st        *store.Store
	agent     *agent.Client
	tasks     *tasks.Manager
	limiter   *auth.Limiter
	hookLimit *auth.Limiter
	stats     *sysinfo.Collector
	stage     string
	// baseCtx outlives requests: background tasks use it.
	baseCtx context.Context
}

type Options struct {
	Config  config.Config
	Version string
	Secret  []byte
	Auth    *auth.Store
	Store   *store.Store
	Agent   *agent.Client
}

func New(ctx context.Context, o Options) *Server {
	s := &Server{
		cfg: o.Config, version: o.Version, secret: o.Secret, auth: o.Auth, st: o.Store, agent: o.Agent,
		tasks:     tasks.NewManager(),
		limiter:   auth.NewLimiter(5, 15*time.Minute),
		hookLimit: auth.NewLimiter(20, 15*time.Minute),
		stats:     sysinfo.NewCollector(),
		stage:     agent.StageDir(o.Config),
		baseCtx:   ctx,
	}
	go func() {
		t := time.NewTicker(10 * time.Minute)
		defer t.Stop()
		for {
			select {
			case <-ctx.Done():
				return
			case <-t.C:
				s.limiter.Sweep()
				s.hookLimit.Sweep()
			}
		}
	}()
	return s
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	// No middleware.RealIP: the panel is reached directly, and trusting
	// X-Forwarded-For would let anyone dodge the login limiter.
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)
	r.Use(s.entrance)

	// Git webhooks: outside the entrance gate, authenticated by a per-app token.
	r.Post("/hooks/deploy/{name}/{token}", s.webhook)

	r.Route("/api", func(r chi.Router) {
		r.Use(middleware.Compress(5, "application/json"))
		r.Group(func(r chi.Router) {
			r.Use(limitBody(1 << 20))
			r.Post("/auth/login", s.login)
		})
		r.Group(func(r chi.Router) {
			r.Use(s.requireSession)
			r.Use(s.requireCSRF)

			// uploads stream to disk; everything else is small JSON (≤ 8 MiB for the editor)
			r.Post("/files/upload", s.fsUpload)
			r.Get("/terminal/ws", s.terminalWS)

			r.Group(func(r chi.Router) {
				r.Use(limitBody(8 << 20))
				s.routes(r)
			})
		})
		r.NotFound(func(w http.ResponseWriter, _ *http.Request) { writeErr(w, http.StatusNotFound, "not found") })
	})

	r.Handle("/*", spaHandler(webui.FS()))
	return r
}

func (s *Server) routes(r chi.Router) {
	r.Get("/auth/me", s.me)
	r.Post("/auth/logout", s.logout)
	r.Post("/auth/password", s.changePassword)
	r.Post("/auth/totp/setup", s.totpSetup)
	r.Post("/auth/totp/enable", s.totpEnable)
	r.Post("/auth/totp/disable", s.totpDisable)
	r.Post("/auth/sessions/revoke", s.revokeSessions)

	r.Get("/overview", s.overview)
	r.Get("/system/info", s.systemInfo)
	r.Get("/system/stats", s.systemStats)
	r.Get("/system/processes", s.processes)
	r.Post("/system/processes/{pid}/kill", s.killProcess)
	r.Get("/system/ports", s.ports)
	r.Get("/system/users", s.agentGet("system.users", nil))

	r.Get("/runtimes", s.agentGet("runtime.providers", nil))
	r.Get("/runtimes/installed", s.agentGet("runtime.all_installed", nil))
	r.Get("/runtimes/{name}/remote", s.runtimeRead("runtime.remote"))
	r.Get("/runtimes/{name}/installed", s.runtimeRead("runtime.installed"))
	r.Post("/runtimes/{name}/install", s.mutateRuntime(true))
	r.Post("/runtimes/{name}/uninstall", s.mutateRuntime(false))

	r.Get("/apps", s.listApps)
	r.Post("/apps", s.createApp)
	r.Get("/apps/{name}", s.getApp)
	r.Put("/apps/{name}", s.updateApp)
	r.Delete("/apps/{name}", s.deleteApp)
	r.Post("/apps/{name}/control/{action}", s.controlApp)
	r.Post("/apps/{name}/deploy", s.deployApp)
	r.Post("/apps/{name}/rollback", s.rollbackApp)
	r.Get("/apps/{name}/logs", s.appLogs)
	r.Get("/apps/{name}/logs/stream", s.appLogStream)
	r.Get("/apps/{name}/deploys", s.appDeploys)
	r.Get("/apps/{name}/deploys/{id}", s.appDeployLog)
	r.Get("/apps/{name}/deploy-key", s.appDeployKey)
	r.Post("/apps/{name}/webhook/rotate", s.rotateWebhook)

	r.Get("/nginx", s.agentGet("nginx.status", nil))
	r.Get("/software", s.agentGet("software.list", nil))
	r.Post("/software/{id}/install", s.softwareInstall)
	r.Post("/software/{id}/uninstall", s.softwareUninstall)
	r.Get("/software/phpmyadmin/url", s.phpMyAdminURL)
	r.Post("/runtimes/{name}/setup", s.runtimeSetup)
	r.Get("/domains/check", s.domainCheck)

	r.Get("/mail", s.mailStatus)
	r.Post("/mail/domains", s.mailOp("mail.domain.add"))
	r.Delete("/mail/domains", s.mailOp("mail.domain.delete"))
	r.Post("/mail/boxes", s.mailOp("mail.box.add"))
	r.Put("/mail/boxes", s.mailOp("mail.box.update"))
	r.Delete("/mail/boxes", s.mailOp("mail.box.delete"))
	r.Post("/mail/aliases", s.mailOp("mail.alias.add"))
	r.Delete("/mail/aliases", s.mailOp("mail.alias.delete"))
	r.Put("/mail/relay", s.mailRelay)

	r.Get("/ftp", s.agentGet("ftp.list", nil))
	r.Post("/ftp", s.ftpOp("ftp.add"))
	r.Post("/ftp/{name}/password", s.ftpOp("ftp.password"))
	r.Delete("/ftp/{name}", s.ftpOp("ftp.delete"))

	r.Get("/ssh", s.agentGet("ssh.status", nil))
	r.Put("/ssh", s.sshSave)
	r.Post("/ssh/users", s.sshUserAdd)
	r.Put("/ssh/users/{name}", s.sshUserUpdate)
	r.Delete("/ssh/users/{name}", s.sshUserDelete)
	r.Get("/ssh/users/{name}/keys", s.sshKeys)
	r.Post("/ssh/users/{name}/keys", s.sshKeyAdd)
	r.Delete("/ssh/users/{name}/keys/{index}", s.sshKeyDelete)

	r.Get("/users", s.usersList)
	r.Post("/users", s.usersCreate)
	r.Post("/users/{id}/password", s.usersPassword)
	r.Delete("/users/{id}", s.usersDelete)
	r.Get("/sites", s.listSites)
	r.Get("/sites/{name}", s.getSite)
	r.Put("/sites/{name}", s.saveSite)
	r.Delete("/sites/{name}", s.deleteSite)
	r.Post("/sites/{name}/cert", s.issueCert)
	r.Get("/sites/{name}/logs", s.siteLogs)

	r.Get("/databases", s.agentGet("db.engines", nil))
	r.Post("/databases/{engine}/install", s.dbInstall)
	r.Get("/databases/{engine}", s.dbList)
	r.Post("/databases/{engine}", s.dbCreate)
	r.Delete("/databases/{engine}/db/{name}", s.dbDrop)
	r.Post("/databases/{engine}/users", s.dbCreateUser)
	r.Post("/databases/{engine}/user/{user}/grant", s.dbGrant)
	r.Delete("/databases/{engine}/user/{user}", s.dbDropUser)
	r.Post("/databases/{engine}/user/{user}/password", s.dbPassword)

	r.Get("/docker", s.agentGet("docker.status", nil))
	r.Post("/docker/install", s.agentTask("Install Docker", "docker.install", "docker.install"))
	r.Post("/docker/prune", s.agentTask("Docker cleanup", "docker.prune", "docker.prune"))
	r.Get("/docker/containers", s.agentGet("docker.containers", nil))
	r.Post("/docker/containers", s.dockerRun)
	r.Post("/docker/containers/{id}/{action}", s.dockerAction)
	r.Get("/docker/containers/{id}/logs", s.dockerLogs)
	r.Get("/docker/images", s.agentGet("docker.images", nil))
	r.Post("/docker/images/pull", s.dockerPull)
	r.Post("/docker/images/remove", s.dockerRmi)
	r.Get("/docker/compose", s.agentGet("compose.list", nil))
	r.Get("/docker/compose/{name}", s.composeGet)
	r.Put("/docker/compose/{name}", s.composeSave)
	r.Delete("/docker/compose/{name}", s.composeDelete)
	r.Post("/docker/compose/{name}/{action}", s.composeAction)
	r.Get("/docker/compose/{name}/logs", s.composeLogs)

	r.Get("/files/list", s.fsList)
	r.Get("/files/read", s.fsRead)
	r.Get("/files/download", s.fsDownload)
	r.Get("/files/size", s.fsSize)
	r.Post("/files/{op}", s.fsOp)

	r.Get("/firewall", s.agentGet("fw.status", nil))
	r.Post("/firewall/install", s.agentTask("Install ufw", "fw.install", "fw.install"))
	r.Post("/firewall/enable", s.fwEnable)
	r.Post("/firewall/disable", s.fwSimple("fw.disable"))
	r.Post("/firewall/rules", s.fwAdd)
	r.Delete("/firewall/rules/{num}", s.fwDelete)

	r.Get("/cron", s.cronList)
	r.Post("/cron", s.cronSave)
	r.Put("/cron/{id}", s.cronSave)
	r.Delete("/cron/{id}", s.cronDelete)
	r.Post("/cron/{id}/run", s.cronRun)
	r.Get("/cron/{id}/log", s.cronLog)

	r.Get("/services", s.agentGet("svc.list", nil))
	r.Post("/services/{name}/{action}", s.svcAction)
	r.Get("/services/{name}/logs", s.svcLogs)

	r.Get("/backups", s.agentGet("backup.list", nil))
	r.Post("/backups", s.backupCreate)
	r.Post("/backups/delete", s.backupDelete)
	r.Post("/backups/restore", s.backupRestore)
	r.Post("/backups/upload", s.backupUpload)
	r.Get("/backups/download", s.backupDownload)
	r.Get("/backups/s3", s.agentGet("s3.get", nil))
	r.Put("/backups/s3", s.s3Save)
	r.Post("/backups/s3/test", s.s3Test)

	r.Get("/settings", s.getSettings)
	r.Put("/settings", s.putSettings)
	r.Get("/settings/audit", s.auditLog)
	r.Get("/update", s.checkUpdate)
	r.Post("/update", s.applyUpdate)

	r.Get("/tasks", s.listTasks)
	r.Get("/tasks/{id}", s.getTask)
	r.Get("/tasks/{id}/events", s.taskEvents)
}

// --- middleware ---------------------------------------------------------

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; font-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
		h.Set("Permissions-Policy", "camera=(), microphone=(), geolocation=()")
		next.ServeHTTP(w, r)
	})
}

func limitBody(n int64) func(http.Handler) http.Handler {
	return func(next http.Handler) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			r.Body = http.MaxBytesReader(w, r.Body, n)
			next.ServeHTTP(w, r)
		})
	}
}

func (s *Server) entranceToken() string {
	m := hmac.New(sha256.New, s.secret)
	m.Write([]byte("entrance:" + s.cfg.Entrance))
	return hex.EncodeToString(m.Sum(nil))
}

// entrance hides the whole panel (404) until the secret path is visited once.
func (s *Server) entrance(next http.Handler) http.Handler {
	if s.cfg.Entrance == "" {
		return next
	}
	want := s.entranceToken()
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/"+s.cfg.Entrance {
			http.SetCookie(w, &http.Cookie{Name: entranceCookie, Value: want, Path: "/", HttpOnly: true,
				Secure: s.cfg.SecureCookie, SameSite: http.SameSiteStrictMode, MaxAge: 30 * 24 * 3600})
			http.Redirect(w, r, "/", http.StatusFound)
			return
		}
		if strings.HasPrefix(r.URL.Path, "/hooks/") {
			next.ServeHTTP(w, r)
			return
		}
		c, err := r.Cookie(entranceCookie)
		if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(want)) != 1 {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type ctxKey struct{}

type sessionInfo struct {
	auth.Session
	Token string
}

func sessionFrom(r *http.Request) sessionInfo {
	return r.Context().Value(ctxKey{}).(sessionInfo)
}

func (s *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		sess, err := s.auth.LookupSession(r.Context(), c.Value)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sessionInfo{sess, c.Value})))
	})
}

// requireCSRF: state-changing requests must echo the session's CSRF token.
func (s *Server) requireCSRF(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.Method {
		case http.MethodGet, http.MethodHead, http.MethodOptions:
		default:
			got := r.Header.Get("X-CSRF-Token")
			if subtle.ConstantTimeCompare([]byte(got), []byte(sessionFrom(r).CSRF)) != 1 {
				writeErr(w, http.StatusForbidden, "csrf token mismatch")
				return
			}
		}
		next.ServeHTTP(w, r)
	})
}

// --- helpers --------------------------------------------------------------

func writeJSON(w http.ResponseWriter, status int, v any) {
	w.Header().Set("Content-Type", "application/json")
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(status)
	json.NewEncoder(w).Encode(v)
}

func writeErr(w http.ResponseWriter, status int, msg string) {
	writeJSON(w, status, map[string]string{"error": msg})
}

func readJSON(r *http.Request, v any) error {
	dec := json.NewDecoder(r.Body)
	dec.DisallowUnknownFields()
	return dec.Decode(v)
}

func clientIP(r *http.Request) string {
	host, _, err := net.SplitHostPort(r.RemoteAddr)
	if err != nil {
		return r.RemoteAddr
	}
	return host
}

func (s *Server) audit(r *http.Request, action, target string) {
	var uid int64
	if v, ok := r.Context().Value(ctxKey{}).(sessionInfo); ok {
		uid = v.User.ID
	}
	if err := s.auth.Audit(r.Context(), uid, action, target, clientIP(r)); err != nil {
		slog.Error("audit", "err", err)
	}
}

// agentErr reports an agent failure; its messages are validation errors
// meant for the user.
func agentErr(w http.ResponseWriter, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	slog.Warn("agent call failed", "err", err)
	writeErr(w, http.StatusBadGateway, err.Error())
}

// spaHandler serves built assets (preferring precompressed .br/.gz) and
// falls back to index.html for client routes.
func spaHandler(fsys fs.FS) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if p == "" {
			p = "index.html"
		}
		if st, err := fs.Stat(fsys, p); err != nil || st.IsDir() {
			p = "index.html"
		}
		if strings.HasPrefix(p, "assets/") {
			w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
		} else {
			w.Header().Set("Cache-Control", "no-cache")
		}
		w.Header().Add("Vary", "Accept-Encoding")
		ae := r.Header.Get("Accept-Encoding")
		for _, enc := range []struct{ ext, name string }{{".br", "br"}, {".gz", "gzip"}} {
			if strings.Contains(ae, enc.name) {
				if _, err := fs.Stat(fsys, p+enc.ext); err == nil {
					w.Header().Set("Content-Encoding", enc.name)
					if ct := contentType(p); ct != "" {
						w.Header().Set("Content-Type", ct)
					}
					http.ServeFileFS(w, r, fsys, p+enc.ext)
					return
				}
			}
		}
		http.ServeFileFS(w, r, fsys, p)
	})
}

func contentType(p string) string {
	switch path.Ext(p) {
	case ".html":
		return "text/html; charset=utf-8"
	case ".js", ".mjs":
		return "text/javascript; charset=utf-8"
	case ".css":
		return "text/css; charset=utf-8"
	case ".svg":
		return "image/svg+xml"
	case ".json", ".webmanifest":
		return "application/json"
	case ".woff2":
		return "font/woff2"
	}
	return ""
}
