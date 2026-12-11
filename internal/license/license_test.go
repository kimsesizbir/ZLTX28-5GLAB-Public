package license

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
	"sync"
	"testing"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
)

// Deterministic test signing key (never used outside tests).
var testPriv = ed25519.NewKeyFromSeed(bytes32seed(7))
var wrongPriv = ed25519.NewKeyFromSeed(bytes32seed(9))

func bytes32seed(b byte) []byte {
	s := make([]byte, 32)
	for i := range s {
		s[i] = b
	}
	return s
}

func makeTestToken(priv ed25519.PrivateKey, installID string) string {
	payload, _ := json.Marshal(map[string]any{
		"install_id": installID,
		"product_id": ProductID,
		"exp":        time.Now().Add(time.Hour).Unix(),
	})
	p := base64.RawURLEncoding.EncodeToString(payload)
	sig := ed25519.Sign(priv, []byte("ffd1."+p))
	return fmt.Sprintf("ffd1.%s.%s", p, base64.RawURLEncoding.EncodeToString(sig))
}

func useTestKeys(t *testing.T) {
	t.Helper()
	old := LicensePublicKeys
	pub := testPriv.Public().(ed25519.PublicKey)
	LicensePublicKeys = base64.RawURLEncoding.EncodeToString(pub)
	t.Cleanup(func() { LicensePublicKeys = old })
}

type fakeLicenseServer struct {
	mu            sync.Mutex
	activateCalls int
	refreshCalls  int
	lastActivate  map[string]any
	lastRefresh   map[string]any
	failActivate  bool
	failRefresh   bool
	badSig        bool
	noToken       bool
	issuedToken   string
}

func (f *fakeLicenseServer) tokenFor(body map[string]any) string {
	if f.noToken {
		return ""
	}
	priv := testPriv
	if f.badSig {
		priv = wrongPriv
	}
	installID, _ := body["install_id"].(string)
	f.issuedToken = makeTestToken(priv, installID)
	return f.issuedToken
}

func (f *fakeLicenseServer) handler() http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		var body map[string]any
		_ = json.NewDecoder(r.Body).Decode(&body)
		f.mu.Lock()
		defer f.mu.Unlock()
		w.Header().Set("Content-Type", "application/json")
		switch r.URL.Path {
		case "/activate":
			f.activateCalls++
			f.lastActivate = body
			if f.failActivate {
				w.WriteHeader(403)
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "license revoked"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "token": f.tokenFor(body)})
		case "/refresh":
			f.refreshCalls++
			f.lastRefresh = body
			if f.failRefresh {
				w.WriteHeader(500)
				_ = json.NewEncoder(w).Encode(map[string]any{"ok": false, "error": "server error"})
				return
			}
			_ = json.NewEncoder(w).Encode(map[string]any{"ok": true, "token": f.tokenFor(body)})
		default:
			w.WriteHeader(404)
		}
	})
}

func testPaths(t *testing.T) config.Paths {
	t.Helper()
	dir := t.TempDir()
	paths := config.DefaultPaths()
	base := filepath.Join(dir, "xray")
	paths.LicenseKeyFile = filepath.Join(base, "license.key")
	paths.LicenseStateFile = filepath.Join(base, "license.json")
	paths.InstallIDFile = filepath.Join(base, "install_id")
	paths.SysDir = filepath.Join(dir, "sys")
	macDir := filepath.Join(paths.SysDir, "class", "net", "br0")
	if err := os.MkdirAll(macDir, 0o755); err != nil {
		t.Fatalf("mkdir mac: %v", err)
	}
	if err := os.WriteFile(filepath.Join(macDir, "address"), []byte("aa:bb:cc:dd:ee:ff\n"), 0o644); err != nil {
		t.Fatalf("write mac: %v", err)
	}
	return paths
}

func TestActivateThenRefreshOnNextCheck(t *testing.T) {
	useTestKeys(t)
	paths := testPaths(t)
	fake := &fakeLicenseServer{}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	mgr := NewManager(paths, "9.9.9-test")
	mgr.Client().BaseURL = srv.URL

	if mgr.Valid() {
		t.Fatalf("expected initially invalid")
	}
	if err := mgr.Activate(context.Background(), "KEY-123"); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	if !mgr.Valid() {
		t.Fatalf("expected valid after Activate")
	}
	if !mgr.HasKey() {
		t.Fatalf("expected key persisted after Activate")
	}

	fake.mu.Lock()
	actCalls, lastAct, firstToken := fake.activateCalls, fake.lastActivate, fake.issuedToken
	fake.mu.Unlock()
	if firstToken == "" {
		t.Fatalf("fake server issued no token")
	}
	if actCalls != 1 {
		t.Fatalf("activateCalls=%d want 1", actCalls)
	}
	installID, _ := lastAct["install_id"].(string)
	if installID == "" {
		t.Fatalf("activate payload missing install_id: %v", lastAct)
	}
	if lastAct["key"] != "KEY-123" || lastAct["hwid"] == "" || lastAct["version"] != "9.9.9-test" || lastAct["os"] == "" {
		t.Fatalf("activate payload incomplete: %v", lastAct)
	}

	// Simulate restart: a fresh manager over the same paths must use
	// /refresh (not /activate) and reuse the same install_id/hwid.
	mgr2 := NewManager(paths, "9.9.9-test")
	mgr2.Client().BaseURL = srv.URL
	if err := mgr2.Check(context.Background()); err != nil {
		t.Fatalf("Check after restart: %v", err)
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.activateCalls != 1 {
		t.Fatalf("activateCalls=%d want still 1 (refresh path)", fake.activateCalls)
	}
	if fake.refreshCalls != 1 {
		t.Fatalf("refreshCalls=%d want 1", fake.refreshCalls)
	}
	if fake.lastRefresh["install_id"] != installID {
		t.Fatalf("install_id changed across restart: refresh=%v activate=%v", fake.lastRefresh["install_id"], installID)
	}
	if fake.lastRefresh["hwid"] != lastAct["hwid"] {
		t.Fatalf("hwid changed across restart")
	}
	if fake.lastRefresh["token"] != firstToken {
		t.Fatalf("refresh should present stored token, got %v want %v", fake.lastRefresh["token"], firstToken)
	}
}

func TestActivateRejectedKeepsKeyButInvalid(t *testing.T) {
	paths := testPaths(t)
	fake := &fakeLicenseServer{failActivate: true}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	mgr := NewManager(paths, "1.0.0")
	mgr.Client().BaseURL = srv.URL
	err := mgr.Activate(context.Background(), "BAD-KEY")
	if err == nil {
		t.Fatalf("expected Activate error on server rejection")
	}
	if mgr.Valid() {
		t.Fatalf("expected invalid after rejection")
	}
	if !mgr.HasKey() {
		t.Fatalf("expected key file saved for retry even when activation rejected")
	}
	st := mgr.Status()
	if st.Activated {
		t.Fatalf("expected not activated after rejection")
	}
	// Status must never expose the key.
	if st.Key != "" {
		t.Fatalf("status leaked key field")
	}
}

func TestRefreshFailureInvalidates(t *testing.T) {
	useTestKeys(t)
	paths := testPaths(t)
	fake := &fakeLicenseServer{}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	mgr := NewManager(paths, "1.0.0")
	mgr.Client().BaseURL = srv.URL
	if err := mgr.Activate(context.Background(), "KEY-1"); err != nil {
		t.Fatalf("Activate: %v", err)
	}
	fake.mu.Lock()
	fake.failRefresh = true
	fake.mu.Unlock()
	if err := mgr.Refresh(context.Background()); err == nil {
		t.Fatalf("expected Refresh error")
	}
	if mgr.Valid() {
		t.Fatalf("expected invalid after failed Refresh")
	}
}

func TestCheckWithoutKey(t *testing.T) {
	paths := testPaths(t)
	fake := &fakeLicenseServer{}
	srv := httptest.NewServer(fake.handler())
	defer srv.Close()

	mgr := NewManager(paths, "1.0.0")
	mgr.Client().BaseURL = srv.URL
	if err := mgr.Check(context.Background()); err == nil {
		t.Fatalf("expected error without key")
	}
	fake.mu.Lock()
	defer fake.mu.Unlock()
	if fake.activateCalls != 0 || fake.refreshCalls != 0 {
		t.Fatalf("no HTTP call expected without key (act=%d ref=%d)", fake.activateCalls, fake.refreshCalls)
	}
}

func TestInstallIDStableAndHWIDFromMAC(t *testing.T) {
	paths := testPaths(t)
	m1 := NewManager(paths, "1.0.0")
	id1, err := m1.InstallID()
	if err != nil || id1 == "" {
		t.Fatalf("InstallID: %q err=%v", id1, err)
	}
	m2 := NewManager(paths, "1.0.0")
	id2, _ := m2.InstallID()
	if id1 != id2 {
		t.Fatalf("install_id not stable: %q vs %q", id1, id2)
	}
	h1 := m1.HWID()
	if h1 == "" {
		t.Fatalf("HWID empty with br0 MAC present")
	}
	// Change MAC -> HWID must change.
	if err := os.WriteFile(filepath.Join(paths.SysDir, "class", "net", "br0", "address"), []byte("11:22:33:44:55:66\n"), 0o644); err != nil {
		t.Fatalf("rewrite mac: %v", err)
	}
	if m1.HWID() == h1 {
		t.Fatalf("HWID did not change with MAC")
	}
}

func TestActivateRejectsBadSignatureAndMissingToken(t *testing.T) {
	useTestKeys(t)
	for _, tc := range []struct {
		name string
		fake *fakeLicenseServer
	}{
		{"bad-signature", &fakeLicenseServer{badSig: true}},
		{"missing-token", &fakeLicenseServer{noToken: true}},
	} {
		t.Run(tc.name, func(t *testing.T) {
			srv := httptest.NewServer(tc.fake.handler())
			defer srv.Close()
			mgr := NewManager(testPaths(t), "1.0.0")
			mgr.Client().BaseURL = srv.URL
			if err := mgr.Activate(context.Background(), "KEY-1"); err == nil {
				t.Fatalf("expected Activate to fail (%s)", tc.name)
			}
			if mgr.Valid() {
				t.Fatalf("expected invalid (%s)", tc.name)
			}
		})
	}
}
