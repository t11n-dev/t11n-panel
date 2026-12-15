package api

import (
	"encoding/json"
	"errors"
	"net/http"
	"strconv"

	"github.com/go-chi/chi/v5"

	"t11n/panel/internal/agent"
	"t11n/panel/internal/sites"
	"t11n/panel/internal/store"
	"t11n/panel/internal/validate"
)

const settingACMEEmail = "acme_email"

func (s *Server) siteName(w http.ResponseWriter, r *http.Request) (string, bool) {
	name := chi.URLParam(r, "name")
	if validate.Name(name) != nil {
		writeErr(w, http.StatusBadRequest, "invalid site name")
		return "", false
	}
	return name, true
}

func (s *Server) listSites(w http.ResponseWriter, r *http.Request) {
	list, err := s.st.Sites(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	var ng struct {
		Installed bool                       `json:"installed"`
		Running   bool                       `json:"running"`
		Server    string                     `json:"server"`
		Dirs      map[string]string          `json:"dirs"`
		Certs     map[string]json.RawMessage `json:"certs"`
	}
	s.agent.CallInto(r.Context(), "nginx.status", nil, &ng)
	type view struct {
		store.Site
		Cert json.RawMessage `json:"cert,omitempty"`
		Dir  string          `json:"dir,omitempty"`
	}
	res := make([]view, 0, len(list))
	for _, x := range list {
		res = append(res, view{Site: x, Cert: ng.Certs[x.Spec.Name], Dir: ng.Dirs[x.Spec.Name]})
	}
	writeJSON(w, http.StatusOK, map[string]any{"sites": res, "web": map[string]any{"installed": ng.Installed, "running": ng.Running, "server": ng.Server}})
}

func (s *Server) getSite(w http.ResponseWriter, r *http.Request) {
	name, ok := s.siteName(w, r)
	if !ok {
		return
	}
	x, err := s.st.Site(r.Context(), name)
	if errors.Is(err, store.ErrNotFound) {
		writeErr(w, http.StatusNotFound, "site not found")
		return
	}
	writeJSON(w, http.StatusOK, x)
}

// saveSite creates or updates a site and applies it as a task (ACME logs stream).
func (s *Server) saveSite(w http.ResponseWriter, r *http.Request) {
	name, ok := s.siteName(w, r)
	if !ok {
		return
	}
	var spec sites.Spec
	if err := readJSON(r, &spec); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	spec.Name = name
	if spec.SSL {
		spec.Email = s.st.Setting(r.Context(), settingACMEEmail)
		if spec.Email == "" {
			writeErr(w, http.StatusBadRequest, "set a Let's Encrypt email in Settings before enabling HTTPS")
			return
		}
	}
	if err := spec.Validate(); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	// domains must be unique across sites
	if list, err := s.st.Sites(r.Context()); err == nil {
		for _, x := range list {
			if x.Spec.Name == name {
				continue
			}
			for _, d := range x.Spec.Domains {
				for _, nd := range spec.Domains {
					if d == nd {
						writeErr(w, http.StatusConflict, nd+" is already used by site "+x.Spec.Name)
						return
					}
				}
			}
		}
	}
	if err := s.st.SaveSite(r.Context(), spec); err != nil {
		writeErr(w, http.StatusInternalServerError, err.Error())
		return
	}
	writeJSON(w, http.StatusAccepted, s.startTask(r, "Apply site "+name, "site.apply", spec, "site.save", name))
}

func (s *Server) deleteSite(w http.ResponseWriter, r *http.Request) {
	name, ok := s.siteName(w, r)
	if !ok {
		return
	}
	purge := r.URL.Query().Get("purge") == "1"
	if !s.call(w, r, "site.delete", agent.DeleteParams{Name: name, Purge: purge}, "site.delete", name) {
		return
	}
	s.st.DeleteSite(r.Context(), name)
	okJSON(w)
}

func (s *Server) issueCert(w http.ResponseWriter, r *http.Request) {
	name, ok := s.siteName(w, r)
	if !ok {
		return
	}
	x, err := s.st.Site(r.Context(), name)
	if err != nil {
		writeErr(w, http.StatusNotFound, "site not found")
		return
	}
	spec := x.Spec
	spec.Email = s.st.Setting(r.Context(), settingACMEEmail)
	if spec.Email == "" {
		writeErr(w, http.StatusBadRequest, "set a Let's Encrypt email in Settings first")
		return
	}
	spec.SSL = true
	s.st.SaveSite(r.Context(), spec)
	writeJSON(w, http.StatusAccepted, s.startTask(r, "Certificate for "+name, "site.cert", spec, "site.cert", name))
}

func (s *Server) siteLogs(w http.ResponseWriter, r *http.Request) {
	if name, ok := s.siteName(w, r); ok {
		n, _ := strconv.Atoi(r.URL.Query().Get("lines"))
		s.proxy(w, r, "site.logs", agent.LogsParams{Name: name, Lines: n})
	}
}
