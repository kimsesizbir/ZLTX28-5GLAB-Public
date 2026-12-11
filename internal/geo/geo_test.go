package geo

import (
	"bytes"
	"context"
	"errors"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"
)

func TestGetInfo(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)

	info := mgr.GetInfo()
	if !info.OK || info.GeoIP.Exists || info.GeoSite.Exists {
		t.Fatalf("expected neither file to exist, got %+v", info)
	}
	if info.GeoIP.Date != "-" || info.GeoSite.Date != "-" {
		t.Fatalf("expected '-' dates, got %+v", info)
	}

	geoipPath := filepath.Join(dir, "geoip.dat")
	if err := os.WriteFile(geoipPath, []byte("1234567890"), 0o644); err != nil {
		t.Fatalf("write geoip: %v", err)
	}
	ts := time.Date(2026, 7, 31, 12, 0, 0, 0, time.UTC)
	if err := os.Chtimes(geoipPath, ts, ts); err != nil {
		t.Fatalf("chtimes: %v", err)
	}

	info = mgr.GetInfo()
	if !info.GeoIP.Exists || info.GeoIP.Size != 10 || info.GeoIP.Date != "2026-07-31" {
		t.Fatalf("unexpected geoip info: %+v", info.GeoIP)
	}
	if info.GeoSite.Exists {
		t.Fatalf("expected geosite absent, got %+v", info.GeoSite)
	}
}

func TestUpdate_SuccessAndTLSFallback(t *testing.T) {
	payload := bytes.Repeat([]byte("A"), 2*1024*1024) // 2.0 MB

	// Self-signed TLS server triggers x509.UnknownAuthorityError, exercising fallback.
	srv := httptest.NewTLSServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch r.URL.Path {
		case "/geoip.dat":
			_, _ = w.Write(payload)
		case "/geosite.dat":
			w.WriteHeader(http.StatusOK) // empty response should fail
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	dir := t.TempDir()
	var logged string
	mgr := NewManager(dir)
	mgr.BaseURL = srv.URL
	mgr.Logf = func(format string, args ...any) {
		logged = format
	}

	// Empty geoType defaults to "geoip"
	sizeMB, err := mgr.Update(context.Background(), "")
	if err != nil {
		t.Fatalf("Update geoip failed: %v", err)
	}
	if sizeMB != "2.0" {
		t.Fatalf("expected sizeMB=2.0, got %q", sizeMB)
	}
	if !strings.Contains(logged, "InsecureSkipVerify") {
		t.Fatalf("expected TLS fallback warning log, got %q", logged)
	}
	if _, err := os.Stat(filepath.Join(dir, "geoip.dat.tmp")); !os.IsNotExist(err) {
		t.Fatalf("expected .tmp file cleaned up")
	}
	st, err := os.Stat(filepath.Join(dir, "geoip.dat"))
	if err != nil || st.Size() != int64(len(payload)) {
		t.Fatalf("expected geoip.dat written, err=%v st=%+v", err, st)
	}

	// Empty response should fail and not leave .tmp or geosite.dat behind
	if _, err := mgr.Update(context.Background(), "geosite"); !errors.Is(err, ErrDownloadFailed) {
		t.Fatalf("expected ErrDownloadFailed for empty body, got %v", err)
	}
	if _, err := os.Stat(filepath.Join(dir, "geosite.dat")); !os.IsNotExist(err) {
		t.Fatalf("expected geosite.dat not created on empty body")
	}

	// Invalid type rejected
	if _, err := mgr.Update(context.Background(), "../etc/passwd"); !errors.Is(err, ErrUnknownGeoType) {
		t.Fatalf("expected ErrUnknownGeoType, got %v", err)
	}
}

func TestDelete_WhitelistAndBehavior(t *testing.T) {
	dir := t.TempDir()
	mgr := NewManager(dir)

	// Missing type
	if err := mgr.Delete(""); !errors.Is(err, ErrMissingGeoType) {
		t.Fatalf("expected ErrMissingGeoType, got %v", err)
	}

	// Path traversal / non-whitelisted type must be rejected
	for _, bad := range []string{"../xray.bin", "xray", "geoip.dat", "foo", "passwd"} {
		if err := mgr.Delete(bad); !errors.Is(err, ErrUnknownGeoType) {
			t.Fatalf("Delete(%q): expected ErrUnknownGeoType, got %v", bad, err)
		}
	}

	// Non-existent whitelisted file
	if err := mgr.Delete("geoip"); !errors.Is(err, os.ErrNotExist) {
		t.Fatalf("expected os.ErrNotExist, got %v", err)
	}

	// Create and delete geosite.dat
	p := filepath.Join(dir, "geosite.dat")
	if err := os.WriteFile(p, []byte("data"), 0o644); err != nil {
		t.Fatalf("write: %v", err)
	}
	if err := mgr.Delete("geosite"); err != nil {
		t.Fatalf("Delete(geosite) failed: %v", err)
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("expected geosite.dat removed")
	}
}
