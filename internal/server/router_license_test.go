package server

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"testing"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/license"
)

var routerLicPriv = ed25519.NewKeyFromSeed(func() []byte {
	s := make([]byte, 32)
	for i := range s {
		s[i] = 7
	}
	return s
}())

func TestRouterLicenseGate(t *testing.T) {
	oldKeys := license.LicensePublicKeys
	license.LicensePublicKeys = base64.RawURLEncoding.EncodeToString(routerLicPriv.Public().(ed25519.PublicKey))
	defer func() { license.LicensePublicKeys = oldKeys }()

	// Fake license server that accepts any key and signs a token.
	licSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		installID, _ := body["install_id"].(string)
		payload, _ := json.Marshal(map[string]any{
			"install_id": installID,
			"product_id": license.ProductID,
			"exp":        time.Now().Add(time.Hour).Unix(),
		})
		p := base64.RawURLEncoding.EncodeToString(payload)
		sig := ed25519.Sign(routerLicPriv, []byte("ffd1."+p))
		token := fmt.Sprintf("ffd1.%s.%s", p, base64.RawURLEncoding.EncodeToString(sig))
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "token": token})
	}))
	defer licSrv.Close()

	dir := t.TempDir()
	paths := config.DefaultPaths()
	paths.LicenseKeyFile = filepath.Join(dir, "license.key")
	paths.LicenseStateFile = filepath.Join(dir, "license.json")
	paths.InstallIDFile = filepath.Join(dir, "install_id")
	paths.SysDir = dir
	mgr := license.NewManager(paths, "test")
	mgr.Client().BaseURL = licSrv.URL

	stub := func(s string) http.Handler {
		return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
			w.WriteHeader(200)
			_, _ = w.Write([]byte(s))
		})
	}
	router := NewRouter(Routes{
		License:     mgr,
		LicensePage: stub("license-page"),
		CmdLicense:  stub("license-api"),
		Stats:       stub("stats-ok"),
		Static:      stub("static-ok"),
	})

	do := func(method, target string) *httptest.ResponseRecorder {
		rec := httptest.NewRecorder()
		router.ServeHTTP(rec, httptest.NewRequest(method, target, nil))
		return rec
	}

	if rec := do("GET", "/"); rec.Code != http.StatusFound || rec.Header().Get("Location") != "/license" {
		t.Fatalf("GET / unlicensed: code=%d loc=%q want 302 /license", rec.Code, rec.Header().Get("Location"))
	}
	if rec := do("GET", "/license"); rec.Code != 200 || rec.Body.String() != "license-page" {
		t.Fatalf("GET /license: code=%d body=%q", rec.Code, rec.Body.String())
	}
	if rec := do("GET", "/stats.cgi"); rec.Code != http.StatusForbidden {
		t.Fatalf("GET /stats.cgi unlicensed: code=%d want 403", rec.Code)
	}
	if rec := do("GET", "/cmd.cgi?a=status"); rec.Code != http.StatusForbidden {
		t.Fatalf("GET /cmd.cgi?a=status unlicensed: code=%d want 403", rec.Code)
	}
	if rec := do("GET", "/cmd.cgi?a=license_status"); rec.Code != 200 || rec.Body.String() != "license-api" {
		t.Fatalf("GET license_status unlicensed: code=%d body=%q", rec.Code, rec.Body.String())
	}
	if rec := do("GET", "/js/profiles.js"); rec.Code != http.StatusForbidden {
		t.Fatalf("GET static unlicensed: code=%d want 403", rec.Code)
	}

	// Activate against the fake server -> gate opens.
	if err := mgr.Activate(context.Background(), "KEY-1"); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if rec := do("GET", "/stats.cgi"); rec.Code != 200 || rec.Body.String() != "stats-ok" {
		t.Fatalf("GET /stats.cgi licensed: code=%d body=%q", rec.Code, rec.Body.String())
	}
	if rec := do("GET", "/"); rec.Code != 200 || rec.Body.String() != "static-ok" {
		t.Fatalf("GET / licensed: code=%d body=%q", rec.Code, rec.Body.String())
	}
	_ = os.WriteFile(filepath.Join(dir, "keep"), nil, 0o644)
}
