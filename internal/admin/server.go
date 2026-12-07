package admin

import (
	"context"
	"embed"
	"encoding/base64"
	"encoding/json"
	"errors"
	"html/template"
	"log/slog"
	"net/http"
	"net/url"
	"slices"
	"time"

	qrcode "github.com/skip2/go-qrcode"

	"github.com/tecnobrat/t3code-operator/internal/ui"
)

const cliTimeout = 30 * time.Second

//go:embed templates/*.html
var templateFS embed.FS

var templates = template.Must(template.New("").Funcs(ui.Funcs()).Funcs(template.FuncMap{
	"iso":       func(t time.Time) string { return t.UTC().Format(time.RFC3339) },
	"timestamp": func(t time.Time) string { return t.UTC().Format("2006-01-02 15:04 UTC") },
}).ParseFS(templateFS, "templates/*.html"))

type Server struct {
	Owner      string
	UserHeader string
	BasePath   string
	// Host names this environment on the page.
	Host string
	T3   T3
	// Git is nil when something else manages git in this environment, which hides its settings.
	Git Git
	Log *slog.Logger
}

func (s *Server) Handler() http.Handler {
	owned := http.NewServeMux()
	owned.HandleFunc("GET "+s.BasePath+"/{$}", s.index)
	owned.HandleFunc("GET "+s.BasePath+"/devices", s.devices)
	owned.HandleFunc("POST "+s.BasePath+"/pair", s.pair)
	owned.HandleFunc("GET "+s.BasePath+"/pair/{id}", s.pairStatus)
	owned.HandleFunc("POST "+s.BasePath+"/sessions/{id}/revoke", s.revoke)
	if s.Git != nil {
		owned.HandleFunc("GET "+s.BasePath+"/git", s.git)
		owned.HandleFunc("POST "+s.BasePath+"/git/identity", s.setGitIdentity)
		owned.HandleFunc("POST "+s.BasePath+"/git/auth", s.setGitAuth)
		owned.HandleFunc("POST "+s.BasePath+"/git/ssh-key", s.generateSSHKey)
	}

	mux := http.NewServeMux()
	mux.HandleFunc("GET "+s.BasePath+"/healthz", func(w http.ResponseWriter, _ *http.Request) {
		w.WriteHeader(http.StatusOK)
	})
	mux.Handle(s.BasePath+"/", s.requireOwner(http.NewCrossOriginProtection().Handler(owned)))
	mux.Handle("GET "+s.BasePath, http.RedirectHandler(s.BasePath+"/", http.StatusMovedPermanently))
	return mux
}

func (s *Server) requireOwner(next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.Header.Get(s.UserHeader) != s.Owner {
			http.Error(w, "forbidden", http.StatusForbidden)
			return
		}
		next.ServeHTTP(w, r)
	})
}

type page struct {
	BasePath    string
	Host        string
	GitSettings bool
}

type devicesData struct {
	page
	Sessions []Session
}

func (s *Server) index(w http.ResponseWriter, r *http.Request) { s.renderDevices(w, r, "index.html") }

// devices is the device list alone, which the page fetches when a pairing link ends.
func (s *Server) devices(w http.ResponseWriter, r *http.Request) { s.renderDevices(w, r, "devices") }

func (s *Server) renderDevices(w http.ResponseWriter, r *http.Request, name string) {
	ctx, cancel := context.WithTimeout(r.Context(), cliTimeout)
	defer cancel()
	sessions, err := s.T3.ListSessions(ctx)
	if err != nil {
		s.fail(w, "list devices", err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	s.render(w, http.StatusOK, name, devicesData{page: s.page(), Sessions: sessions})
}

type gitData struct {
	page
	Git      GitSettings
	GitError bool
}

func (s *Server) git(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), cliTimeout)
	defer cancel()
	data := gitData{page: s.page()}
	var err error
	if data.Git, err = s.Git.Settings(ctx); err != nil {
		s.Log.Error("admin action failed", "action", "read git settings", "error", err)
		data.GitError = true
	}
	s.render(w, http.StatusOK, "git.html", data)
}

// pairLinks carries one single-use pairing link in the forms that each kind of device opens.
type pairLinks struct {
	ID string `json:"id"`
	// Browser signs in the browser that opens it.
	Browser string `json:"browser"`
	// Desktop opens the T3 Code desktop app, which asks before it pairs.
	Desktop string `json:"desktop"`
	// QRCode opens the mobile app's "Add environment" screen, whose scanner then reads the pairing link from the same
	// code. Holding the browser link instead would make a phone's camera sign in its browser and use the link up.
	QRCode    string    `json:"qrCode"`
	ExpiresAt time.Time `json:"expiresAt"`
}

func (s *Server) pair(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), cliTimeout)
	defer cancel()
	p, err := s.T3.CreatePairing(ctx)
	if err != nil {
		s.fail(w, "create a pairing link", err)
		return
	}
	query := url.Values{"pairingUrl": {p.PairURL}}.Encode()
	png, err := qrcode.Encode("t3code://connections/new?"+query, qrcode.Medium, 512)
	if err != nil {
		s.fail(w, "render the QR code", err)
		return
	}
	s.renderJSON(w, pairLinks{
		ID:        p.ID,
		Browser:   p.PairURL,
		Desktop:   "t3code://pair?" + query,
		QRCode:    "data:image/png;base64," + base64.StdEncoding.EncodeToString(png),
		ExpiresAt: p.ExpiresAt,
	})
}

// pairStatus is what the page polls: a link stops pending when a device uses it or it expires.
func (s *Server) pairStatus(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), cliTimeout)
	defer cancel()
	pairings, err := s.T3.ListPairings(ctx)
	if err != nil {
		s.fail(w, "check the pairing link", err)
		return
	}
	id := r.PathValue("id")
	s.renderJSON(w, struct {
		Pending bool `json:"pending"`
	}{slices.ContainsFunc(pairings, func(p Pairing) bool { return p.ID == id })})
}

func (s *Server) renderJSON(w http.ResponseWriter, data any) {
	w.Header().Set("Cache-Control", "no-store")
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(data); err != nil {
		s.Log.Error("write response", "error", err)
	}
}

func (s *Server) revoke(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), cliTimeout)
	defer cancel()
	if err := s.T3.RevokeSession(ctx, r.PathValue("id")); err != nil {
		s.fail(w, "revoke session", err)
		return
	}
	http.Redirect(w, r, s.BasePath+"/", http.StatusSeeOther)
}

func (s *Server) setGitIdentity(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), cliTimeout)
	defer cancel()
	if err := s.Git.SetIdentity(ctx, r.PostFormValue("name"), r.PostFormValue("email")); err != nil {
		s.fail(w, "save git identity", err)
		return
	}
	http.Redirect(w, r, s.BasePath+"/git", http.StatusSeeOther)
}

func (s *Server) setGitAuth(w http.ResponseWriter, r *http.Request) {
	auth := GitAuth(r.PostFormValue("auth"))
	if auth != GitAuthNone && auth != GitAuthSSH && auth != GitAuthHTTPS {
		http.Error(w, "unknown auth mode", http.StatusBadRequest)
		return
	}
	ctx, cancel := context.WithTimeout(r.Context(), cliTimeout)
	defer cancel()
	if err := s.Git.SetAuth(ctx, auth); err != nil {
		s.fail(w, "save GitHub authentication", err)
		return
	}
	http.Redirect(w, r, s.BasePath+"/git", http.StatusSeeOther)
}

func (s *Server) generateSSHKey(w http.ResponseWriter, r *http.Request) {
	ctx, cancel := context.WithTimeout(r.Context(), cliTimeout)
	defer cancel()
	if err := s.Git.GenerateSSHKey(ctx); err != nil && !errors.Is(err, ErrSSHKeyExists) {
		s.fail(w, "generate SSH key", err)
		return
	}
	http.Redirect(w, r, s.BasePath+"/git", http.StatusSeeOther)
}

func (s *Server) fail(w http.ResponseWriter, action string, err error) {
	s.Log.Error("admin action failed", "action", action, "error", err)
	s.render(w, http.StatusInternalServerError, "error.html", struct {
		page
		Action string
	}{s.page(), action})
}

func (s *Server) page() page {
	return page{BasePath: s.BasePath, Host: s.Host, GitSettings: s.Git != nil}
}

func (s *Server) render(w http.ResponseWriter, status int, name string, data any) {
	w.Header().Set("Content-Type", "text/html; charset=utf-8")
	w.WriteHeader(status)
	if err := templates.ExecuteTemplate(w, name, data); err != nil {
		s.Log.Error("render template", "template", name, "error", err)
	}
}
