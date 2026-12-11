package config

import (
	"os"
	"path/filepath"
	"reflect"
	"testing"
)

func TestDefaultPathsAndWithDocRoot(t *testing.T) {
	p := DefaultPaths()
	if p.DocRoot != "/data/www" {
		t.Fatalf("DocRoot = %q, want /data/www", p.DocRoot)
	}
	if p.XrayConfigJSON != "/data/xray/config.json" {
		t.Fatalf("XrayConfigJSON = %q", p.XrayConfigJSON)
	}
	if p.XrayErrorLog != "/tmp/xray-error.log" {
		t.Fatalf("XrayErrorLog = %q, want /tmp/xray-error.log", p.XrayErrorLog)
	}
	if p.XrayLegacyErrorLog != "/data/xray/logs/error.log" {
		t.Fatalf("XrayLegacyErrorLog = %q, want /data/xray/logs/error.log", p.XrayLegacyErrorLog)
	}
	trimFiles := p.TrimLogFiles()
	if len(trimFiles) != 7 {
		t.Fatalf("TrimLogFiles len = %d, want 7 (%v)", len(trimFiles), trimFiles)
	}
	hasTmpErr, hasLegacyErr := false, false
	for _, f := range trimFiles {
		if f == "/tmp/xray-error.log" {
			hasTmpErr = true
		}
		if f == "/data/xray/logs/error.log" {
			hasLegacyErr = true
		}
	}
	if !hasTmpErr || !hasLegacyErr {
		t.Fatalf("TrimLogFiles missing tmp (%v) or legacy (%v): %v", hasTmpErr, hasLegacyErr, trimFiles)
	}

	custom := p.WithDocRoot("/tmp/www")
	if custom.DocRoot != "/tmp/www" {
		t.Fatalf("custom DocRoot = %q", custom.DocRoot)
	}
	if custom.IndexHTML != filepath.Join("/tmp/www", "index.html") {
		t.Fatalf("custom IndexHTML = %q", custom.IndexHTML)
	}
	if custom.ProfilesJSON != filepath.Join("/tmp/www", "profiles.json") {
		t.Fatalf("custom ProfilesJSON = %q", custom.ProfilesJSON)
	}
}

func TestParseListenAddrs(t *testing.T) {
	got := ParseListenAddrs(" :5000 , , :2017 ")
	want := []string{":5000", ":2017"}
	if !reflect.DeepEqual(got, want) {
		t.Fatalf("ParseListenAddrs = %v, want %v", got, want)
	}
	gotDefault := ParseListenAddrs(" , ")
	if !reflect.DeepEqual(gotDefault, want) {
		t.Fatalf("empty fallback = %v, want %v", gotDefault, want)
	}
}

func TestApplyRuntimeTuningRespectsEnv(t *testing.T) {
	t.Run("applies defaults when unset", func(t *testing.T) {
		var gotGC int
		var gotMem int64
		env := map[string]string{}
		aGC, aMem := applyRuntimeTuning(
			func(k string) string { return env[k] },
			func(v int) int { gotGC = v; return 100 },
			func(v int64) int64 { gotMem = v; return -1 },
		)
		if !aGC || !aMem {
			t.Fatalf("expected both applied, got gc=%v mem=%v", aGC, aMem)
		}
		if gotGC != DefaultGOGC || gotMem != DefaultMemLimit {
			t.Fatalf("got gc=%d mem=%d, want gc=%d mem=%d", gotGC, gotMem, DefaultGOGC, DefaultMemLimit)
		}
	})

	t.Run("preserves env when already set", func(t *testing.T) {
		gcCalled := false
		memCalled := false
		env := map[string]string{
			"GOGC":       "50",
			"GOMEMLIMIT": "32MiB",
		}
		aGC, aMem := applyRuntimeTuning(
			func(k string) string { return env[k] },
			func(v int) int { gcCalled = true; return 100 },
			func(v int64) int64 { memCalled = true; return -1 },
		)
		if aGC || aMem || gcCalled || memCalled {
			t.Fatalf("expected env overrides to be preserved")
		}
	})
}

func TestAtomicFileWriteAndHelpers(t *testing.T) {
	dir := t.TempDir()
	target := filepath.Join(dir, "sub", "config.json")

	if err := AtomicFileWrite(target, []byte(`{"v":1}`), 0o644); err != nil {
		t.Fatalf("AtomicFileWrite initial: %v", err)
	}
	got, err := os.ReadFile(target)
	if err != nil {
		t.Fatalf("ReadFile: %v", err)
	}
	if string(got) != `{"v":1}` {
		t.Fatalf("got %q, want %q", string(got), `{"v":1}`)
	}

	// Overwrite atomically
	if err := AtomicWriteString(target, `{"v":2}`, 0o644); err != nil {
		t.Fatalf("AtomicWriteString overwrite: %v", err)
	}
	got, _ = os.ReadFile(target)
	if string(got) != `{"v":2}` {
		t.Fatalf("after overwrite got %q", string(got))
	}

	// Ensure no stray temp files remain
	entries, err := os.ReadDir(filepath.Dir(target))
	if err != nil {
		t.Fatalf("ReadDir: %v", err)
	}
	if len(entries) != 1 {
		t.Fatalf("expected 1 file in dir, got %d", len(entries))
	}

	// BackupFile
	bak := target + ".bak"
	if err := BackupFile(target, bak); err != nil {
		t.Fatalf("BackupFile: %v", err)
	}
	bakData, _ := os.ReadFile(bak)
	if string(bakData) != `{"v":2}` {
		t.Fatalf("backup content = %q", string(bakData))
	}

	// BackupFile on missing source should succeed silently
	if err := BackupFile(filepath.Join(dir, "missing"), bak); err != nil {
		t.Fatalf("BackupFile missing: %v", err)
	}

	// TouchFile / FileExists / RemoveFile
	flagFile := filepath.Join(dir, "flags", "autostart")
	if FileExists(flagFile) {
		t.Fatalf("flagFile should not exist yet")
	}
	if err := TouchFile(flagFile); err != nil {
		t.Fatalf("TouchFile: %v", err)
	}
	if !FileExists(flagFile) {
		t.Fatalf("flagFile should exist after TouchFile")
	}
	if err := RemoveFile(flagFile); err != nil {
		t.Fatalf("RemoveFile: %v", err)
	}
	if FileExists(flagFile) {
		t.Fatalf("flagFile should be removed")
	}
	if err := RemoveFile(flagFile); err != nil {
		t.Fatalf("RemoveFile second call should return nil, got %v", err)
	}
}
