package server

import (
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"testing"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/auth"
)

func TestRouterAuthDisabledPassesThrough(t *testing.T) {
	router := NewRouter(Routes{
		AuthFile: filepath.Join(t.TempDir(), "auth.json"),
		Static:   http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }),
	})
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != 200 {
		t.Fatalf("disabled auth: code=%d want 200", rec.Code)
	}
}

func TestRouterAuthEnabledRequiresCredentials(t *testing.T) {
	authFile := filepath.Join(t.TempDir(), "auth.json")
	if err := auth.NewStore(authFile).Set("admin", "s3cret"); err != nil {
		t.Fatalf("set auth: %v", err)
	}
	router := NewRouter(Routes{
		AuthFile: authFile,
		Static:   http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) { w.WriteHeader(200) }),
	})

	// No credentials -> 401 with Basic challenge.
	rec := httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("GET", "/", nil))
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("no creds: code=%d want 401", rec.Code)
	}
	if rec.Header().Get("WWW-Authenticate") == "" {
		t.Fatalf("expected WWW-Authenticate header")
	}

	// Wrong credentials -> 401.
	req := httptest.NewRequest("GET", "/", nil)
	req.SetBasicAuth("admin", "wrong")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != http.StatusUnauthorized {
		t.Fatalf("wrong creds: code=%d want 401", rec.Code)
	}

	// Correct credentials -> 200.
	req = httptest.NewRequest("GET", "/", nil)
	req.SetBasicAuth("admin", "s3cret")
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, req)
	if rec.Code != 200 {
		t.Fatalf("correct creds: code=%d want 200", rec.Code)
	}

	// CORS preflight passes without credentials.
	rec = httptest.NewRecorder()
	router.ServeHTTP(rec, httptest.NewRequest("OPTIONS", "/cmd.cgi?a=status", nil))
	if rec.Code == http.StatusUnauthorized {
		t.Fatalf("OPTIONS preflight must not require auth")
	}
}
