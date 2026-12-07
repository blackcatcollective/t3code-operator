package admin

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"net/http"
	"net/http/httptest"
	"net/url"
	"strings"
	"testing"
	"time"
)

const testUserHeader = "X-Auth-User"

type fakeT3 struct {
	pairing  Pairing
	sessions []Session
	revoked  []string
	err      error
}

func (f *fakeT3) ListPairings(context.Context) ([]Pairing, error) { return []Pairing{f.pairing}, f.err }

func (f *fakeT3) CreatePairing(context.Context) (Pairing, error) { return f.pairing, f.err }

func paired() *fakeT3 { return &fakeT3{sessions: []Session{{ID: "sess-1"}}} }

func (f *fakeT3) ListSessions(context.Context) ([]Session, error) { return f.sessions, f.err }

func (f *fakeT3) RevokeSession(_ context.Context, id string) error {
	f.revoked = append(f.revoked, id)
	return f.err
}

type fakeGit struct {
	settings  GitSettings
	generated int
	err       error
}

func (f *fakeGit) Settings(context.Context) (GitSettings, error) { return f.settings, f.err }

func (f *fakeGit) SetIdentity(_ context.Context, name, email string) error {
	f.settings.Name, f.settings.Email = name, email
	return f.err
}

func (f *fakeGit) SetAuth(_ context.Context, auth GitAuth) error {
	f.settings.Auth = auth
	return f.err
}

func (f *fakeGit) GenerateSSHKey(context.Context) error {
	f.generated++
	return f.err
}

func newTestServer(t3 *fakeT3) http.Handler {
	return newTestServerWithGit(t3, &fakeGit{})
}

func newTestServerWithGit(t3 *fakeT3, git *fakeGit) http.Handler {
	s := &Server{Owner: "alice", UserHeader: testUserHeader, BasePath: "/_admin", Host: "alice.t3.example.dev", T3: t3, Git: git, Log: slog.New(slog.NewTextHandler(io.Discard, nil))}
	return s.Handler()
}

func do(h http.Handler, method, path, user string) *httptest.ResponseRecorder {
	return doForm(h, method, path, user, nil)
}

func doForm(h http.Handler, method, path, user string, form url.Values) *httptest.ResponseRecorder {
	req := httptest.NewRequest(method, path, strings.NewReader(form.Encode()))
	req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
	if user != "" {
		req.Header.Set(testUserHeader, user)
	}
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func TestHealthzNeedsNoUser(t *testing.T) {
	if rec := do(newTestServer(&fakeT3{}), http.MethodGet, "/_admin/healthz", ""); rec.Code != http.StatusOK {
		t.Errorf("status = %d, want 200", rec.Code)
	}
}

func TestRejectsOtherUsers(t *testing.T) {
	h := newTestServer(&fakeT3{})
	for _, tc := range []struct{ method, path, user string }{
		{http.MethodGet, "/_admin/", ""},
		{http.MethodGet, "/_admin/", "mallory"},
		{http.MethodGet, "/_admin/devices", "mallory"},
		{http.MethodGet, "/_admin/pair/abc", "mallory"},
		{http.MethodGet, "/_admin/git", "mallory"},
		{http.MethodPost, "/_admin/pair", "mallory"},
		{http.MethodPost, "/_admin/sessions/abc/revoke", ""},
		{http.MethodPost, "/_admin/git/identity", "mallory"},
		{http.MethodPost, "/_admin/git/auth", "mallory"},
		{http.MethodPost, "/_admin/git/ssh-key", "mallory"},
	} {
		if rec := do(h, tc.method, tc.path, tc.user); rec.Code != http.StatusForbidden {
			t.Errorf("%s %s as %q: status = %d, want 403", tc.method, tc.path, tc.user, rec.Code)
		}
	}
}

func TestRejectsCrossOriginPosts(t *testing.T) {
	git := &fakeGit{}
	h := newTestServerWithGit(paired(), git)
	for _, site := range []string{"cross-site", "same-site"} {
		req := httptest.NewRequest(http.MethodPost, "/_admin/git/identity", strings.NewReader("name=Mallory"))
		req.Header.Set("Content-Type", "application/x-www-form-urlencoded")
		req.Header.Set(testUserHeader, "alice")
		req.Header.Set("Sec-Fetch-Site", site)
		rec := httptest.NewRecorder()
		h.ServeHTTP(rec, req)
		if rec.Code != http.StatusForbidden {
			t.Errorf("%s POST: status = %d, want 403", site, rec.Code)
		}
	}
	if git.settings.Name != "" {
		t.Errorf("identity changed to %q by a cross-origin request", git.settings.Name)
	}
}

func TestBarePathRedirects(t *testing.T) {
	rec := do(newTestServer(&fakeT3{}), http.MethodGet, "/_admin", "alice")
	if rec.Code != http.StatusMovedPermanently || rec.Header().Get("Location") != "/_admin/" {
		t.Errorf("status = %d location = %q", rec.Code, rec.Header().Get("Location"))
	}
}

func TestIndexListsDevices(t *testing.T) {
	last := time.Date(2026, 10, 1, 12, 0, 0, 0, time.UTC)
	t3 := &fakeT3{sessions: []Session{
		{ID: "sess-1", Client: ClientInfo{Browser: "Firefox", OS: "Linux"}, ExpiresAt: time.Now().Add(20 * 24 * time.Hour), LastConnectedAt: &last},
		{ID: "sess-2", Client: ClientInfo{Label: "T3 Code Desktop", OS: "macOS"}, ExpiresAt: time.Now().Add(24 * time.Hour)},
	}}
	// The page polls the list alone, so both must show the same devices.
	for _, path := range []string{"/_admin/", "/_admin/devices"} {
		rec := do(newTestServer(t3), http.MethodGet, path, "alice")
		if rec.Code != http.StatusOK || rec.Header().Get("Cache-Control") != "no-store" {
			t.Fatalf("%s: status = %d, Cache-Control = %q", path, rec.Code, rec.Header().Get("Cache-Control"))
		}
		body := rec.Body.String()
		for _, want := range []string{"Firefox on Linux", `used <time datetime="2026-10-01T12:00:00Z">`, "T3 Code Desktop", "macOS, not used yet", `data-id="sess-1"`, `action="/_admin/sessions/sess-2/revoke"`} {
			if !strings.Contains(body, want) {
				t.Errorf("%s: body missing %q", path, want)
			}
		}
		if got := strings.Count(body, ", expires "); got != 1 {
			t.Errorf("%s: %d expiry warnings, want 1, for the device with a day left", path, got)
		}
	}
}

func TestPairReturnsALinkForEachKindOfDevice(t *testing.T) {
	expires := time.Date(2026, 10, 2, 12, 5, 0, 0, time.UTC)
	t3 := &fakeT3{pairing: Pairing{ID: "p1", PairURL: "https://alice-t3.example.dev/pair#token=ABC123", ExpiresAt: expires}}
	rec := do(newTestServer(t3), http.MethodPost, "/_admin/pair", "alice")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	if rec.Header().Get("Cache-Control") != "no-store" {
		t.Errorf("Cache-Control = %q, want no-store", rec.Header().Get("Cache-Control"))
	}
	var links pairLinks
	if err := json.Unmarshal(rec.Body.Bytes(), &links); err != nil {
		t.Fatal(err)
	}
	if links.ID != "p1" || links.Browser != t3.pairing.PairURL || !links.ExpiresAt.Equal(expires) || !strings.HasPrefix(links.QRCode, "data:image/png;base64,") {
		t.Errorf("links = %+v", links)
	}
	desktop, err := url.Parse(links.Desktop)
	if err != nil {
		t.Fatal(err)
	}
	if desktop.Scheme != "t3code" || desktop.Host != "pair" || desktop.Query().Get("pairingUrl") != t3.pairing.PairURL {
		t.Errorf("desktop link = %q", links.Desktop)
	}
}

func TestPairStatus(t *testing.T) {
	h := newTestServer(&fakeT3{pairing: Pairing{ID: "p1"}})
	for id, want := range map[string]string{"p1": `{"pending":true}`, "p2": `{"pending":false}`} {
		rec := do(h, http.MethodGet, "/_admin/pair/"+id, "alice")
		if got := strings.TrimSpace(rec.Body.String()); rec.Code != http.StatusOK || got != want {
			t.Errorf("%s: status = %d, body = %s, want %s", id, rec.Code, got, want)
		}
	}
}

func TestPairIsNotAGet(t *testing.T) {
	if rec := do(newTestServer(&fakeT3{}), http.MethodGet, "/_admin/pair", "alice"); rec.Code != http.StatusMethodNotAllowed {
		t.Errorf("status = %d, want 405: a page load must not create a link", rec.Code)
	}
}

func TestGitSettingsCanBeOff(t *testing.T) {
	h := (&Server{Owner: "alice", UserHeader: testUserHeader, BasePath: "/_admin", T3: paired(), Log: slog.New(slog.DiscardHandler)}).Handler()
	if body := do(h, http.MethodGet, "/_admin/", "alice").Body.String(); strings.Contains(body, "Git settings") {
		t.Error("git settings linked")
	}
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/_admin/git"},
		{http.MethodPost, "/_admin/git/identity"},
		{http.MethodPost, "/_admin/git/auth"},
		{http.MethodPost, "/_admin/git/ssh-key"},
	} {
		if rec := do(h, tc.method, tc.path, "alice"); rec.Code != http.StatusNotFound {
			t.Errorf("%s %s: status = %d, want 404", tc.method, tc.path, rec.Code)
		}
	}
}

func TestRevokeRedirectsToIndex(t *testing.T) {
	t3 := &fakeT3{}
	rec := do(newTestServer(t3), http.MethodPost, "/_admin/sessions/sess-1/revoke", "alice")
	if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/_admin/" {
		t.Errorf("status = %d location = %q", rec.Code, rec.Header().Get("Location"))
	}
	if len(t3.revoked) != 1 || t3.revoked[0] != "sess-1" {
		t.Errorf("revoked = %v", t3.revoked)
	}
}

func TestCLIErrorsRenderServerError(t *testing.T) {
	h := newTestServer(&fakeT3{err: errors.New("boom")})
	for _, tc := range []struct{ method, path string }{
		{http.MethodGet, "/_admin/"},
		{http.MethodGet, "/_admin/pair/x"},
		{http.MethodPost, "/_admin/pair"},
		{http.MethodPost, "/_admin/sessions/x/revoke"},
	} {
		rec := do(h, tc.method, tc.path, "alice")
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "Could not") {
			t.Errorf("%s %s: status = %d", tc.method, tc.path, rec.Code)
		}
	}
}

func TestPairQRCodeFailureRendersServerError(t *testing.T) {
	t3 := &fakeT3{pairing: Pairing{PairURL: strings.Repeat("x", 8000)}}
	if rec := do(newTestServer(t3), http.MethodPost, "/_admin/pair", "alice"); rec.Code != http.StatusInternalServerError {
		t.Errorf("status = %d, want 500 when the link cannot be QR encoded", rec.Code)
	}
}

func TestGitShowsGitSettings(t *testing.T) {
	git := &fakeGit{settings: GitSettings{Name: "Alice", Email: "alice@example.dev", Auth: GitAuthSSH, PublicKey: "ssh-ed25519 AAAA alice@t3"}}
	rec := do(newTestServerWithGit(paired(), git), http.MethodGet, "/_admin/git", "alice")
	if rec.Code != http.StatusOK {
		t.Fatalf("status = %d, want 200", rec.Code)
	}
	body := rec.Body.String()
	for _, want := range []string{`value="Alice"`, `value="alice@example.dev"`, `value="ssh" checked`, `value="ssh-ed25519 AAAA alice@t3"`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
	if strings.Contains(body, `action="/_admin/git/ssh-key"`) {
		t.Error("generate button shown although a key exists")
	}
}

func TestGitWarnsWhenUserConfigOverridesAuth(t *testing.T) {
	git := &fakeGit{settings: GitSettings{Auth: GitAuthHTTPS, GitHubURL: "ssh://git@github.com/owner/repo.git"}}
	body := do(newTestServerWithGit(paired(), git), http.MethodGet, "/_admin/git", "alice").Body.String()
	if !strings.Contains(body, "overrides this") || !strings.Contains(body, "ssh://git@github.com/owner/repo.git") {
		t.Error("override warning missing")
	}
}

func TestGitWarnsAboutInsecureKey(t *testing.T) {
	git := &fakeGit{settings: GitSettings{PublicKey: "ssh-ed25519 AAAA", KeyInsecure: true}}
	if body := do(newTestServerWithGit(paired(), git), http.MethodGet, "/_admin/git", "alice").Body.String(); !strings.Contains(body, "chmod 600") {
		t.Error("insecure key warning missing")
	}
}

func TestGitOffersKeyGenerationAndGhHint(t *testing.T) {
	git := &fakeGit{settings: GitSettings{Auth: GitAuthHTTPS}}
	body := do(newTestServerWithGit(paired(), git), http.MethodGet, "/_admin/git", "alice").Body.String()
	for _, want := range []string{`action="/_admin/git/ssh-key"`, "gh auth login", `value="https" checked`} {
		if !strings.Contains(body, want) {
			t.Errorf("body missing %q", want)
		}
	}
}

func TestGitFormsSaveAndRedirect(t *testing.T) {
	git := &fakeGit{}
	h := newTestServerWithGit(&fakeT3{}, git)
	for _, tc := range []struct {
		path string
		form url.Values
	}{
		{"/_admin/git/identity", url.Values{"name": {"Alice"}, "email": {"alice@example.dev"}}},
		{"/_admin/git/auth", url.Values{"auth": {"https"}}},
		{"/_admin/git/ssh-key", nil},
	} {
		rec := doForm(h, http.MethodPost, tc.path, "alice", tc.form)
		if rec.Code != http.StatusSeeOther || rec.Header().Get("Location") != "/_admin/git" {
			t.Errorf("%s: status = %d location = %q", tc.path, rec.Code, rec.Header().Get("Location"))
		}
	}
	if git.settings.Name != "Alice" || git.settings.Email != "alice@example.dev" || git.settings.Auth != GitAuthHTTPS || git.generated != 1 {
		t.Errorf("git = %+v", git)
	}
}

func TestGitAuthRejectsUnknownMode(t *testing.T) {
	rec := doForm(newTestServer(&fakeT3{}), http.MethodPost, "/_admin/git/auth", "alice", url.Values{"auth": {"gitlab"}})
	if rec.Code != http.StatusBadRequest {
		t.Errorf("status = %d, want 400", rec.Code)
	}
}

func TestGenerateExistingSSHKeyRedirects(t *testing.T) {
	rec := do(newTestServerWithGit(&fakeT3{}, &fakeGit{err: ErrSSHKeyExists}), http.MethodPost, "/_admin/git/ssh-key", "alice")
	if rec.Code != http.StatusSeeOther {
		t.Errorf("status = %d, want 303", rec.Code)
	}
}

func TestGitErrorsRenderServerError(t *testing.T) {
	h := newTestServerWithGit(&fakeT3{}, &fakeGit{err: errors.New("boom")})
	for _, tc := range []struct {
		method, path string
		form         url.Values
	}{
		{http.MethodPost, "/_admin/git/identity", nil},
		{http.MethodPost, "/_admin/git/auth", url.Values{"auth": {"ssh"}}},
		{http.MethodPost, "/_admin/git/ssh-key", nil},
	} {
		rec := doForm(h, tc.method, tc.path, "alice", tc.form)
		if rec.Code != http.StatusInternalServerError || !strings.Contains(rec.Body.String(), "Could not") {
			t.Errorf("%s %s: status = %d", tc.method, tc.path, rec.Code)
		}
	}
}

func TestGitPageSurvivesGitErrors(t *testing.T) {
	rec := do(newTestServerWithGit(paired(), &fakeGit{err: errors.New("bad config")}), http.MethodGet, "/_admin/git", "alice")
	body := rec.Body.String()
	if rec.Code != http.StatusOK || !strings.Contains(body, "Could not read the git settings") {
		t.Errorf("status = %d, want 200 with the error explained", rec.Code)
	}
	if strings.Contains(body, `action="/_admin/git/identity"`) {
		t.Error("git forms shown despite the read error")
	}
}
