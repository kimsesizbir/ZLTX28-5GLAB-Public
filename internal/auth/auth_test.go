package auth

import (
	"os"
	"path/filepath"
	"runtime"
	"testing"
)

func TestStoreDisabledAllowsAll(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "auth.json"))
	if s.Enabled() {
		t.Fatalf("expected disabled with no auth file")
	}
	if !s.Check("anyone", "anything") {
		t.Fatalf("expected Check=true (allow all) when auth disabled")
	}
	if s.User() != "" {
		t.Fatalf("expected empty user when disabled, got %q", s.User())
	}
}

func TestStoreSetCheckAndClear(t *testing.T) {
	p := filepath.Join(t.TempDir(), "sub", "auth.json")
	s := NewStore(p)

	if err := s.Set("admin", "s3cret"); err != nil {
		t.Fatalf("Set: %v", err)
	}
	if !s.Enabled() {
		t.Fatalf("expected enabled after Set")
	}
	if s.User() != "admin" {
		t.Fatalf("User()=%q want admin", s.User())
	}
	if !s.Check("admin", "s3cret") {
		t.Fatalf("expected correct credentials to pass")
	}
	if s.Check("admin", "wrong") {
		t.Fatalf("expected wrong password to fail")
	}
	if s.Check("nobody", "s3cret") {
		t.Fatalf("expected wrong user to fail")
	}
	if runtime.GOOS != "windows" {
		fi, err := os.Stat(p)
		if err != nil {
			t.Fatalf("stat: %v", err)
		}
		if fi.Mode().Perm() != 0o600 {
			t.Fatalf("auth file perm=%o want 600", fi.Mode().Perm())
		}
	}

	if err := s.Set("", ""); err != nil {
		t.Fatalf("clear: %v", err)
	}
	if s.Enabled() {
		t.Fatalf("expected disabled after clear")
	}
	if _, err := os.Stat(p); !os.IsNotExist(err) {
		t.Fatalf("expected auth file removed after clear, stat err=%v", err)
	}
}

func TestStoreSetRejectsPartial(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "auth.json"))
	if err := s.Set("admin", ""); err == nil {
		t.Fatalf("expected error for user without pass")
	}
	if err := s.Set("", "s3cret"); err == nil {
		t.Fatalf("expected error for pass without user")
	}
}
