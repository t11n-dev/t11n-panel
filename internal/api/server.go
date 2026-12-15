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
	"t11n/panel/internal/tasks"
	"t11n/panel/internal/webui"
)

const (
	sessionCookie  = "t11n_session"
	entranceCookie = "t11n_entrance"
)

type Server struct {
	cfg     config.Config
	secret  []byte // signs the entrance cookie
	store   *auth.Store
	agent   *agent.Client
	tasks   *tasks.Manager
	limiter *auth.Limiter
	// baseCtx outlives requests: background tasks use it.
	baseCtx context.Context
}

func New(ctx context.Context, cfg config.Config, secret []byte, store *auth.Store, ag *agent.Client) *Server {
	return &Server{
		cfg: cfg, secret: secret, store: store, agent: ag,
		tasks:   tasks.NewManager(),
		limiter: auth.NewLimiter(5, 15*time.Minute),
		baseCtx: ctx,
	}
}

func (s *Server) Handler() http.Handler {
	r := chi.NewRouter()
	// No middleware.RealIP: the panel is reached directly, and trusting
	// X-Forwarded-For would let anyone dodge the login limiter.
	r.Use(middleware.Recoverer)
	r.Use(securityHeaders)
	r.Use(s.entrance)

	r.Route("/api", func(r chi.Router) {
		r.Use(limitBody(1 << 20))
		r.Post("/auth/login", s.login)
		r.Group(func(r chi.Router) {
			r.Use(s.requireSession)
			r.Use(s.requireCSRF)
			r.Get("/auth/me", s.me)
			r.Post("/auth/logout", s.logout)

			r.Get("/system/info", s.systemInfo)
			r.Get("/system/stats", s.systemStats)

			r.Get("/runtimes", s.listProviders)
			r.Get("/runtimes/{name}/remote", s.listRemote)
			r.Get("/runtimes/{name}/installed", s.listInstalled)
			r.Post("/runtimes/{name}/install", s.mutateRuntime(true))
			r.Post("/runtimes/{name}/uninstall", s.mutateRuntime(false))

			r.Get("/tasks/{id}", s.getTask)
			r.Get("/tasks/{id}/events", s.taskEvents)
		})
		r.NotFound(func(w http.ResponseWriter, _ *http.Request) { writeErr(w, http.StatusNotFound, "not found") })
	})

	r.Handle("/*", spaHandler(webui.FS()))
	return r
}

// --- middleware ---------------------------------------------------------

func securityHeaders(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		h := w.Header()
		h.Set("Content-Security-Policy", "default-src 'self'; style-src 'self' 'unsafe-inline'; img-src 'self' data:; connect-src 'self'; frame-ancestors 'none'; base-uri 'none'; form-action 'self'")
		h.Set("X-Content-Type-Options", "nosniff")
		h.Set("X-Frame-Options", "DENY")
		h.Set("Referrer-Policy", "no-referrer")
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
		c, err := r.Cookie(entranceCookie)
		if err != nil || subtle.ConstantTimeCompare([]byte(c.Value), []byte(want)) != 1 {
			http.NotFound(w, r)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type ctxKey struct{}

func sessionFrom(r *http.Request) auth.Session {
	return r.Context().Value(ctxKey{}).(auth.Session)
}

func (s *Server) requireSession(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		c, err := r.Cookie(sessionCookie)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		sess, err := s.store.LookupSession(r.Context(), c.Value)
		if err != nil {
			writeErr(w, http.StatusUnauthorized, "unauthorized")
			return
		}
		next.ServeHTTP(w, r.WithContext(context.WithValue(r.Context(), ctxKey{}, sess)))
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
	sess := sessionFrom(r)
	if err := s.store.Audit(r.Context(), sess.User.ID, action, target, clientIP(r)); err != nil {
		slog.Error("audit", "err", err)
	}
}

// agentErr hides agent internals unless it is a validation message.
func agentErr(w http.ResponseWriter, err error) {
	if errors.Is(err, context.Canceled) {
		return
	}
	slog.Warn("agent call failed", "err", err)
	writeErr(w, http.StatusBadGateway, err.Error())
}

// spaHandler serves built assets, falling back to index.html for client routes.
func spaHandler(fsys fs.FS) http.Handler {
	files := http.FileServerFS(fsys)
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		p := strings.TrimPrefix(path.Clean("/"+r.URL.Path), "/")
		if p != "" {
			if st, err := fs.Stat(fsys, p); err == nil && !st.IsDir() {
				if strings.HasPrefix(p, "assets/") {
					w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
				}
				files.ServeHTTP(w, r)
				return
			}
		}
		w.Header().Set("Cache-Control", "no-cache")
		http.ServeFileFS(w, r, fsys, "index.html")
	})
}
