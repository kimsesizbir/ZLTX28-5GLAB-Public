package config

import (
	"errors"
	"fmt"
	"os"
	"path/filepath"
	"time"
)

// AtomicFileWrite writes data to a temporary file in the same directory as path,
// fsyncs it, sets file permissions, closes it, and atomically renames it into place.
// This guarantees crash-safe saves of config.json, profiles.json, index.html, and ttl_value.
func AtomicFileWrite(path string, data []byte, perm os.FileMode) error {
	if path == "" {
		return errors.New("config: empty target path")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("config: mkdir %s: %w", dir, err)
	}

	tmp, err := os.CreateTemp(dir, "."+filepath.Base(path)+".tmp-*")
	if err != nil {
		return fmt.Errorf("config: create temp in %s: %w", dir, err)
	}
	tmpPath := tmp.Name()
	cleanup := true
	defer func() {
		if cleanup {
			_ = os.Remove(tmpPath)
		}
	}()

	if _, err := tmp.Write(data); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("config: write temp %s: %w", tmpPath, err)
	}
	if err := tmp.Sync(); err != nil {
		_ = tmp.Close()
		return fmt.Errorf("config: sync temp %s: %w", tmpPath, err)
	}
	if perm != 0 {
		if err := tmp.Chmod(perm); err != nil {
			_ = tmp.Close()
			return fmt.Errorf("config: chmod temp %s: %w", tmpPath, err)
		}
	}
	if err := tmp.Close(); err != nil {
		return fmt.Errorf("config: close temp %s: %w", tmpPath, err)
	}
	if err := os.Rename(tmpPath, path); err != nil {
		return fmt.Errorf("config: rename %s -> %s: %w", tmpPath, path, err)
	}
	cleanup = false
	return nil
}

// AtomicWriteString is a convenience wrapper around AtomicFileWrite for string content.
func AtomicWriteString(path, content string, perm os.FileMode) error {
	return AtomicFileWrite(path, []byte(content), perm)
}

// BackupFile atomically copies src to dst if src exists.
// If src does not exist, BackupFile returns nil.
func BackupFile(src, dst string) error {
	data, err := os.ReadFile(src)
	if err != nil {
		if os.IsNotExist(err) {
			return nil
		}
		return fmt.Errorf("config: read backup source %s: %w", src, err)
	}
	perm := os.FileMode(0o644)
	if st, err := os.Stat(src); err == nil {
		if m := st.Mode().Perm(); m != 0 {
			perm = m
		}
	}
	return AtomicFileWrite(dst, data, perm)
}

// TouchFile creates path (and parent directories) if missing, or updates its modification time.
func TouchFile(path string) error {
	if path == "" {
		return errors.New("config: empty path")
	}
	dir := filepath.Dir(path)
	if err := os.MkdirAll(dir, 0o755); err != nil {
		return fmt.Errorf("config: mkdir %s: %w", dir, err)
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY, 0o644)
	if err != nil {
		return fmt.Errorf("config: touch %s: %w", path, err)
	}
	if err := f.Close(); err != nil {
		return fmt.Errorf("config: close %s: %w", path, err)
	}
	now := time.Now()
	_ = os.Chtimes(path, now, now)
	return nil
}

// RemoveFile removes path if it exists, returning nil when already absent.
func RemoveFile(path string) error {
	if err := os.Remove(path); err != nil && !os.IsNotExist(err) {
		return err
	}
	return nil
}

// FileExists returns true if path exists and is not a directory.
func FileExists(path string) bool {
	st, err := os.Stat(path)
	return err == nil && !st.IsDir()
}
