package controlui

// Browser geolocation consent (owner order 2026-12-15): the
// control UI has no chat surface, but it is a real browser
// surface — a share button triggers the browser's own geolocation
// prompt, and only an explicit grant POSTs coordinates, gated by
// the same owner+CSRF tokens as restart. The grant lands in the
// shared origin store (30-minute expiry) for nearby searches;
// declining stores nothing.

import (
	"io"
	"net/http"
	"net/url"
	"strings"
	"testing"

	"github.com/irfan/orion/internal/origin"
)

func startLocationServer(t *testing.T, store *origin.Store) *Server {
	t.Helper()
	srv, err := Start(Config{Enabled: true, Port: 0, Origins: store})
	if err != nil {
		t.Fatalf("Start: %v", err)
	}
	t.Cleanup(func() { _ = srv.Close() })
	return srv
}

func postLocation(t *testing.T, srv *Server, form url.Values) int {
	t.Helper()
	resp, err := http.PostForm("http://"+srv.Addr+"/location", form)
	if err != nil {
		t.Fatalf("POST /location: %v", err)
	}
	defer resp.Body.Close()
	_, _ = io.Copy(io.Discard, resp.Body)
	return resp.StatusCode
}

func TestLocationGrantStoredWithOwnerAndCSRF(t *testing.T) {
	store := origin.NewStore(nil)
	srv := startLocationServer(t, store)
	csrf := csrfFrom(t, srv)

	// Wrong owner token: refused, nothing stored.
	if code := postLocation(t, srv, url.Values{
		"owner_token": {"wrong"}, "csrf_token": {csrf},
		"lat": {"1.335"}, "lon": {"103.909"},
	}); code != http.StatusForbidden {
		t.Errorf("wrong token POST = %d, want 403", code)
	}
	if _, ok := store.Get(origin.Key(origin.SurfaceControlUI, "owner")); ok {
		t.Fatal("refused grant was stored")
	}
	// Invalid coordinates: refused even with valid tokens.
	if code := postLocation(t, srv, url.Values{
		"owner_token": {srv.BootToken}, "csrf_token": {csrf},
		"lat": {"999"}, "lon": {"103.909"},
	}); code != http.StatusBadRequest {
		t.Errorf("invalid coords POST = %d, want 400", code)
	}
	// Valid grant: stored with browser source and expiry.
	if code := postLocation(t, srv, url.Values{
		"owner_token": {srv.BootToken}, "csrf_token": {csrf},
		"lat": {"1.335"}, "lon": {"103.909"},
	}); code != http.StatusAccepted {
		t.Fatalf("valid grant POST = %d, want 202", code)
	}
	o, ok := store.Get(origin.Key(origin.SurfaceControlUI, "owner"))
	if !ok || !o.HasCoords || o.Lat != 1.335 || o.Source != origin.SourceBrowserGeolocation {
		t.Errorf("stored origin = %+v ok %v", o, ok)
	}
}

func TestLocationSectionAndScript(t *testing.T) {
	store := origin.NewStore(nil)
	srv := startLocationServer(t, store)
	_, header, body := get(t, "http://"+srv.Addr+"/")
	if !strings.Contains(body, "share-location") {
		t.Errorf("index has no share-location control:\n%s", body)
	}
	if csp := header.Get("Content-Security-Policy"); !strings.Contains(csp, "connect-src 'self'") {
		t.Errorf("CSP %q blocks the same-origin location POST", csp)
	}
	_, _, js := get(t, "http://"+srv.Addr+"/static/app.js")
	if !strings.Contains(js, "getCurrentPosition") {
		t.Errorf("app.js does not call the browser geolocation prompt")
	}
	// No store wired: no section, POST refuses honestly.
	bare := startLocationServer(t, nil)
	_, _, body = get(t, "http://"+bare.Addr+"/")
	if strings.Contains(body, "share-location") {
		t.Errorf("index shows share-location with no origin store wired")
	}
	if code := postLocation(t, bare, url.Values{"lat": {"1"}, "lon": {"2"}}); code != http.StatusNotImplemented {
		t.Errorf("unwired POST = %d, want 501", code)
	}
}
