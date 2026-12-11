package profiles

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStoreSaveLoadRoundtrip(t *testing.T) {
	p := filepath.Join(t.TempDir(), "profiles.json")
	s := NewStore(p)

	body := []byte(`[{"name":"p1","link":"vless://x@y:443#n"}]`)
	if err := s.Save(body); err != nil {
		t.Fatalf("Save: %v", err)
	}
	got, err := s.Load()
	if err != nil {
		t.Fatalf("Load: %v", err)
	}
	if string(got) != string(body) {
		t.Fatalf("Load=%q want %q", got, body)
	}
}

func TestStoreSaveRejectsInvalidJSON(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "profiles.json"))
	for _, bad := range [][]byte{nil, {}, []byte("not json"), []byte("  ")} {
		if err := s.Save(bad); err == nil {
			t.Fatalf("expected error for body %q", bad)
		}
	}
	if _, err := os.Stat(s.Path()); !os.IsNotExist(err) {
		t.Fatalf("invalid save must not create file, stat err=%v", err)
	}
}

func TestStoreLoadMissing(t *testing.T) {
	s := NewStore(filepath.Join(t.TempDir(), "nope.json"))
	if _, err := s.Load(); err == nil {
		t.Fatalf("expected error loading missing file")
	}
}
