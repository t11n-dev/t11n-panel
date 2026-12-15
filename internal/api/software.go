package api

import (
	"context"
	"net"
	"net/http"
	"net/netip"
	"net/url"
	"regexp"
	"slices"
	"strconv"
	"strings"
	"time"

	"github.com/go-chi/chi/v5"

	"t11n/panel/internal/agent"
	"t11n/panel/internal/mail"
	"t11n/panel/internal/software"
	"t11n/panel/internal/sshx"
	"t11n/panel/internal/validate"
)

// --- app store ---------------------------------------------------------------

var softwareRe = regexp.MustCompile(`^[a-z0-9]{2,20}$`)

func (s *Server) softwareParams(w http.ResponseWriter, r *http.Request) (software.Params, bool) {
	var p software.Params
	if r.ContentLength != 0 {
		if err := readJSON(r, &p); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid request")
			return p, false
		}
	}
	p.ID = chi.URLParam(r, "id")
	if !softwareRe.MatchString(p.ID) {
		writeErr(w, http.StatusBadRequest, "invalid item")
		return p, false
	}
	p.ServerIP = serverIP(r)
	return p, true
}

func (s *Server) softwareInstall(w http.ResponseWriter, r *http.Request) {
	p, ok := s.softwareParams(w, r)
	if !ok {
		return
	}
	s.audit(r, "software.install", p.ID)
	t := s.tasks.Start(s.baseCtx, "Install "+p.ID, func(ctx context.Context, log func(string)) error {
		if _, err := s.agent.Call(ctx, "software.install", p, log); err != nil {
			return err
		}
		if p.ID == "nginx" || p.ID == "apache" {
			s.reapplySites(ctx, log)
		}
		return nil
	})
	snap := t.Snapshot()
	writeJSON(w, http.StatusAccepted, &taskRef{ID: snap.ID, Title: snap.Title, Status: string(snap.Status)})
}

// reapplySites writes every website for a newly installed web server.
func (s *Server) reapplySites(ctx context.Context, log func(string)) {
	list, err := s.st.Sites(ctx)
	if err != nil {
		log("!! " + err.Error())
		return
	}
	for _, x := range list {
		log("▸ Moving website " + x.Spec.Name)
		spec := x.Spec
		spec.Email = s.st.Setting(ctx, settingACMEEmail)
		if _, err := s.agent.Call(ctx, "site.apply", spec, log); err != nil {
			log("!! " + x.Spec.Name + ": " + err.Error())
		}
	}
}

func (s *Server) softwareUninstall(w http.ResponseWriter, r *http.Request) {
	if p, ok := s.softwareParams(w, r); ok {
		writeJSON(w, http.StatusAccepted, s.startTask(r, "Remove "+p.ID, "software.uninstall", p, "software.uninstall", p.ID))
	}
}

func (s *Server) runtimeSetup(w http.ResponseWriter, r *http.Request) {
	if name, ok := s.runtimeParam(w, r); ok {
		writeJSON(w, http.StatusAccepted, s.startTask(r, "Set up "+name, "runtime.setup", agent.RuntimeParams{Name: name}, "runtime.setup", name))
	}
}

// --- domains -------------------------------------------------------------------

// serverIP is the address users reach this server at: the one in the panel
// URL if it is an IP, else the first public (or any) interface address.
func serverIP(r *http.Request) string {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	if a, err := netip.ParseAddr(strings.Trim(host, "[]")); err == nil && !a.IsLoopback() {
		return a.String()
	}
	any := ""
	for _, a := range localIPs() {
		if a.Is4() && !a.IsPrivate() {
			return a.String()
		}
		if any == "" && a.Is4() {
			any = a.String()
		}
	}
	return any
}

func localIPs() []netip.Addr {
	var res []netip.Addr
	addrs, _ := net.InterfaceAddrs()
	for _, a := range addrs {
		if p, err := netip.ParsePrefix(a.String()); err == nil && !p.Addr().IsLoopback() && !p.Addr().IsLinkLocalUnicast() {
			res = append(res, p.Addr().Unmap())
		}
	}
	return res
}

// domainCheck resolves a domain and tells whether it points at this server.
func (s *Server) domainCheck(w http.ResponseWriter, r *http.Request) {
	d := strings.ToLower(r.URL.Query().Get("domain"))
	if validate.Domain(d) != nil {
		writeErr(w, http.StatusBadRequest, "invalid domain")
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), 5*time.Second)
	defer cancel()
	ips, _ := net.DefaultResolver.LookupHost(ctx, d)
	if ips == nil {
		ips = []string{}
	}
	own := serverIP(r)
	ok := slices.ContainsFunc(ips, func(ip string) bool {
		if ip == own {
			return true
		}
		a, err := netip.ParseAddr(ip)
		return err == nil && slices.Contains(localIPs(), a.Unmap())
	})
	writeJSON(w, http.StatusOK, map[string]any{"ips": ips, "server_ip": own, "ok": ok})
}

// --- mail ------------------------------------------------------------------------

func (s *Server) mailStatus(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "mail.status", agent.IPParams{ServerIP: serverIP(r)})
}

// mailOp runs a mail change; the address comes from the body or, for
// DELETE, from ?address=.
func (s *Server) mailOp(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var p agent.MailParams
		if r.Method == http.MethodDelete {
			p.Address = r.URL.Query().Get("address")
		} else if err := readJSON(r, &p); err != nil {
			writeErr(w, http.StatusBadRequest, "invalid request")
			return
		}
		if op == "mail.box.add" && p.Password == "" {
			p.Password = genPassword(18)
		}
		if s.call(w, r, op, p, op, p.Address) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "password": p.Password})
		}
	}
}

func (s *Server) mailRelay(w http.ResponseWriter, r *http.Request) {
	var p mail.Relay
	if err := readJSON(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if s.call(w, r, "mail.relay", p, "mail.relay", p.Host) {
		okJSON(w)
	}
}

// --- ftp ---------------------------------------------------------------------------

func (s *Server) ftpOp(op string) http.HandlerFunc {
	return func(w http.ResponseWriter, r *http.Request) {
		var p agent.FTPParams
		if r.Method != http.MethodDelete {
			if err := readJSON(r, &p); err != nil {
				writeErr(w, http.StatusBadRequest, "invalid request")
				return
			}
			if p.Password == "" {
				p.Password = genPassword(18)
			}
		}
		if n := chi.URLParam(r, "name"); n != "" {
			p.Name = n
		}
		if s.call(w, r, op, p, op, p.Name) {
			writeJSON(w, http.StatusOK, map[string]any{"ok": true, "name": p.Name, "password": p.Password, "host": serverIP(r), "port": 21})
		}
	}
}

// --- ssh ---------------------------------------------------------------------------

func (s *Server) sshSave(w http.ResponseWriter, r *http.Request) {
	var c sshx.Config
	if err := readJSON(r, &c); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if s.call(w, r, "ssh.save", c, "ssh.save", strconv.Itoa(c.Port)) {
		okJSON(w)
	}
}

func (s *Server) sshUserAdd(w http.ResponseWriter, r *http.Request) {
	var p sshx.CreateReq
	if err := readJSON(r, &p); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if p.Password == "" && p.Key == "" {
		p.Password = genPassword(18)
	}
	if s.call(w, r, "ssh.user.add", p, "ssh.user.add", p.Name) {
		writeJSON(w, http.StatusCreated, map[string]string{"name": p.Name, "password": p.Password, "host": serverIP(r)})
	}
}

func (s *Server) sshUserUpdate(w http.ResponseWriter, r *http.Request) {
	p := agent.SSHUserParams{Name: chi.URLParam(r, "name")}
	if err := readJSON(r, &p.Update); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if s.call(w, r, "ssh.user.update", p, "ssh.user.update", p.Name) {
		okJSON(w)
	}
}

func (s *Server) sshUserDelete(w http.ResponseWriter, r *http.Request) {
	p := agent.SSHUserParams{Name: chi.URLParam(r, "name"), RemoveHome: r.URL.Query().Get("home") == "1"}
	if s.call(w, r, "ssh.user.delete", p, "ssh.user.delete", p.Name) {
		okJSON(w)
	}
}

func (s *Server) sshKeys(w http.ResponseWriter, r *http.Request) {
	s.proxy(w, r, "ssh.keys", agent.SSHUserParams{Name: chi.URLParam(r, "name")})
}

func (s *Server) sshKeyAdd(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Key string `json:"key"`
	}
	if err := readJSON(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	p := agent.SSHUserParams{Name: chi.URLParam(r, "name"), Key: b.Key}
	if s.call(w, r, "ssh.key.add", p, "ssh.key.add", p.Name) {
		okJSON(w)
	}
}

func (s *Server) sshKeyDelete(w http.ResponseWriter, r *http.Request) {
	i, err := strconv.Atoi(chi.URLParam(r, "index"))
	if err != nil {
		writeErr(w, http.StatusBadRequest, "invalid key")
		return
	}
	p := agent.SSHUserParams{Name: chi.URLParam(r, "name"), Index: i}
	if s.call(w, r, "ssh.key.delete", p, "ssh.key.delete", p.Name) {
		okJSON(w)
	}
}

// --- sql users ----------------------------------------------------------------------

func (s *Server) dbCreateUser(w http.ResponseWriter, r *http.Request) {
	e, ok := s.engine(w, r)
	if !ok {
		return
	}
	var b struct{ User, Password string }
	if err := readJSON(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if b.Password == "" {
		b.Password = genPassword(24)
	}
	if s.call(w, r, "db.createuser", agent.EngineParams{Engine: e, User: b.User, Pass: b.Password}, "db.createuser", e+"/"+b.User) {
		writeJSON(w, http.StatusCreated, map[string]string{"user": b.User, "password": b.Password})
	}
}

func (s *Server) dbGrant(w http.ResponseWriter, r *http.Request) {
	e, ok := s.engine(w, r)
	if !ok {
		return
	}
	var b struct {
		Database string `json:"database"`
		Revoke   bool   `json:"revoke"`
	}
	if err := readJSON(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	u := chi.URLParam(r, "user")
	if s.call(w, r, "db.grant", agent.EngineParams{Engine: e, User: u, Name: b.Database, Revoke: b.Revoke}, "db.grant", e+"/"+u+"/"+b.Database) {
		okJSON(w)
	}
}

// --- panel users (all are administrators) ------------------------------------------

var usernameRe = regexp.MustCompile(`^[a-zA-Z0-9][a-zA-Z0-9._-]{1,31}$`)

func (s *Server) usersList(w http.ResponseWriter, r *http.Request) {
	us, err := s.auth.Users(r.Context())
	if err != nil {
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	writeJSON(w, http.StatusOK, us)
}

func validPassword(w http.ResponseWriter, pw string) bool {
	if len(pw) < 10 || len(pw) > 256 {
		writeErr(w, http.StatusBadRequest, "password must be 10-256 characters")
		return false
	}
	return true
}

func (s *Server) usersCreate(w http.ResponseWriter, r *http.Request) {
	var b struct {
		Username string `json:"username"`
		Password string `json:"password"`
	}
	if err := readJSON(r, &b); err != nil || !usernameRe.MatchString(b.Username) {
		writeErr(w, http.StatusBadRequest, "user name: 2-32 letters, digits, . _ -")
		return
	}
	if !validPassword(w, b.Password) {
		return
	}
	if err := s.auth.CreateUser(r.Context(), b.Username, b.Password); err != nil {
		writeErr(w, http.StatusConflict, err.Error())
		return
	}
	s.audit(r, "user.create", b.Username)
	okJSON(w)
}

// otherUser resolves {id}, refusing the caller's own account (it is managed
// in Settings, where the current password is required).
func (s *Server) otherUser(w http.ResponseWriter, r *http.Request) (int64, string, bool) {
	id, _ := strconv.ParseInt(chi.URLParam(r, "id"), 10, 64)
	if id == sessionFrom(r).User.ID {
		writeErr(w, http.StatusBadRequest, "use Settings for your own account")
		return 0, "", false
	}
	name, err := s.auth.Username(r.Context(), id)
	if err != nil {
		writeErr(w, http.StatusNotFound, "user not found")
		return 0, "", false
	}
	return id, name, true
}

func (s *Server) usersPassword(w http.ResponseWriter, r *http.Request) {
	id, name, ok := s.otherUser(w, r)
	if !ok {
		return
	}
	var b struct {
		Password string `json:"password"`
	}
	if err := readJSON(r, &b); err != nil {
		writeErr(w, http.StatusBadRequest, "invalid request")
		return
	}
	if !validPassword(w, b.Password) {
		return
	}
	if err := s.auth.ChangePassword(r.Context(), id, b.Password, ""); err != nil {
		writeErr(w, http.StatusInternalServerError, "internal error")
		return
	}
	s.audit(r, "user.password", name)
	okJSON(w)
}

func (s *Server) usersDelete(w http.ResponseWriter, r *http.Request) {
	id, name, ok := s.otherUser(w, r)
	if !ok {
		return
	}
	if err := s.auth.DeleteUser(r.Context(), id); err != nil {
		writeErr(w, http.StatusBadRequest, err.Error())
		return
	}
	s.audit(r, "user.delete", name)
	okJSON(w)
}

// phpMyAdminURL is where the browser finds phpMyAdmin on this host.
func (s *Server) phpMyAdminURL(w http.ResponseWriter, r *http.Request) {
	host := r.Host
	if h, _, err := net.SplitHostPort(host); err == nil {
		host = h
	}
	u := url.URL{Scheme: "https", Host: net.JoinHostPort(strings.Trim(host, "[]"), "8090"), Path: "/"}
	writeJSON(w, http.StatusOK, map[string]string{"url": u.String()})
}
