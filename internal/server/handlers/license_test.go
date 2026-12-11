package handlers

import (
	"context"
	"crypto/ed25519"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"net/http"
	"net/http/httptest"
	"path/filepath"
	"strings"
	"testing"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/license"
)

var licTestPriv = ed25519.NewKeyFromSeed(func() []byte {
	s := make([]byte, 32)
	for i := range s {
		s[i] = 7
	}
	return s
}())

func licTestToken(installID string) string {
	payload, _ := json.Marshal(map[string]any{
		"install_id": installID,
		"product_id": license.ProductID,
		"exp":        time.Now().Add(time.Hour).Unix(),
	})
	p := base64.RawURLEncoding.EncodeToString(payload)
	sig := ed25519.Sign(licTestPriv, []byte("ffd1."+p))
	return fmt.Sprintf("ffd1.%s.%s", p, base64.RawURLEncoding.EncodeToString(sig))
}

func testLicenseManager(t *testing.T) *license.Manager {
	t.Helper()
	oldKeys := license.LicensePublicKeys
	license.LicensePublicKeys = base64.RawURLEncoding.EncodeToString(licTestPriv.Public().(ed25519.PublicKey))
	t.Cleanup(func() { license.LicensePublicKeys = oldKeys })
	licSrv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		installID, _ := body["install_id"].(string)
		w.Header().Set("Content-Type", "application/json")
		_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "token": licTestToken(installID)})
	}))
	t.Cleanup(licSrv.Close)

	dir := t.TempDir()
	paths := config.DefaultPaths()
	paths.LicenseKeyFile = filepath.Join(dir, "license.key")
	paths.LicenseStateFile = filepath.Join(dir, "license.json")
	paths.InstallIDFile = filepath.Join(dir, "install_id")
	paths.SysDir = dir
	mgr := license.NewManager(paths, "test")
	mgr.Client().BaseURL = licSrv.URL
	return mgr
}

func TestLicenseActivateAndStatusPrivacy(t *testing.T) {
	mgr := testLicenseManager(t)
	activated := 0
	h := NewLicense(mgr, func() { activated++ }, nil)

	// Empty key rejected.
	rec := httptest.NewRecorder()
	req := httptest.NewRequest("POST", "/cmd.cgi?a=license_activate", strings.NewReader(`{"key":""}`))
	h.ServeHTTP(rec, req)
	if strings.Contains(rec.Body.String(), `"ok":true`) {
		t.Fatalf("empty key must fail: %s", rec.Body.String())
	}

	// Valid activation: onActivated fired, status JSON licensed.
	rec = httptest.NewRecorder()
	req = httptest.NewRequest("POST", "/cmd.cgi?a=license_activate", strings.NewReader(`{"key":"SECRETKEY123"}`))
	h.ServeHTTP(rec, req)
	if activated != 1 {
		t.Fatalf("onActivated calls=%d want 1", activated)
	}
	body := rec.Body.String()
	if strings.Contains(body, "SECRETKEY123") || strings.Contains(body, "ffd1.") {
		t.Fatalf("activate response leaked key/token: %s", body)
	}
	if !strings.Contains(body, `"licensed":true`) {
		t.Fatalf("expected licensed=true in response: %s", body)
	}

	// Status endpoint also must not leak secrets.
	rec = httptest.NewRecorder()
	h.ServeHTTP(rec, httptest.NewRequest("GET", "/cmd.cgi?a=license_status", nil))
	body = rec.Body.String()
	if strings.Contains(body, "SECRETKEY123") || strings.Contains(body, "ffd1.") {
		t.Fatalf("status leaked key/token: %s", body)
	}
	if !mgr.Valid() {
		t.Fatalf("manager should be valid after activation")
	}
	_ = context.Background()
}

