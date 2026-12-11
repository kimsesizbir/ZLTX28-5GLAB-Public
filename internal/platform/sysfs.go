package platform

import (
	"fmt"
	"os"
	"path/filepath"
	"strconv"
	"strings"
)

// SysFS reads/writes Linux /sys and /proc/sys virtual files.
type SysFS struct {
	SysRoot  string
	ProcRoot string
}

// NewSysFS creates a SysFS with configurable roots (defaulting to "/sys" and "/proc").
func NewSysFS(sysRoot, procRoot string) *SysFS {
	if sysRoot == "" {
		sysRoot = "/sys"
	}
	if procRoot == "" {
		procRoot = "/proc"
	}
	return &SysFS{
		SysRoot:  sysRoot,
		ProcRoot: procRoot,
	}
}

// DefaultSysFS returns a SysFS pointing at "/sys" and "/proc".
func DefaultSysFS() *SysFS {
	return NewSysFS("/sys", "/proc")
}

// ReadThermalTempC reads thermal_zone0/temp (millidegrees C) and returns integer degrees C.
func (s *SysFS) ReadThermalTempC() (int64, error) {
	p := filepath.Join(s.SysRoot, "class", "thermal", "thermal_zone0", "temp")
	b, err := os.ReadFile(p)
	if err != nil {
		return 0, err
	}
	raw, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return 0, fmt.Errorf("platform: parse thermal temp: %w", err)
	}
	return raw / 1000, nil
}

// ReadNetBytes reads rx_bytes and tx_bytes for the given network interface from sysfs.
func (s *SysFS) ReadNetBytes(iface string) (rxBytes int64, txBytes int64, err error) {
	base := filepath.Join(s.SysRoot, "class", "net", iface, "statistics")
	rxRaw, err := os.ReadFile(filepath.Join(base, "rx_bytes"))
	if err != nil {
		return 0, 0, err
	}
	txRaw, err := os.ReadFile(filepath.Join(base, "tx_bytes"))
	if err != nil {
		return 0, 0, err
	}
	rx, err := strconv.ParseInt(strings.TrimSpace(string(rxRaw)), 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("platform: parse rx_bytes: %w", err)
	}
	tx, err := strconv.ParseInt(strings.TrimSpace(string(txRaw)), 10, 64)
	if err != nil {
		return 0, 0, fmt.Errorf("platform: parse tx_bytes: %w", err)
	}
	return rx, tx, nil
}

// SetTHPMadvise writes "madvise" to /sys/kernel/mm/transparent_hugepage/enabled.
func (s *SysFS) SetTHPMadvise() error {
	p := filepath.Join(s.SysRoot, "kernel", "mm", "transparent_hugepage", "enabled")
	return os.WriteFile(p, []byte("madvise\n"), 0o644)
}

// DropPageCaches syncs filesystems and writes "1" to /proc/sys/vm/drop_caches.
func (s *SysFS) DropPageCaches() error {
	syncFilesystem()
	p := filepath.Join(s.ProcRoot, "sys", "vm", "drop_caches")
	return os.WriteFile(p, []byte("1\n"), 0o644)
}
