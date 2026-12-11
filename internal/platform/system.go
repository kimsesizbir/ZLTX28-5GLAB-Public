package platform

import (
	"context"
	"fmt"
	"os"
	"strconv"
)

// DefaultUnusedModules lists the ZLT X28 kernel modules unloaded by ram_clean.sh
// (hardware has no BT/GPS in use; unloading frees kernel memory).
var DefaultUnusedModules = []string{"btmtk_uart", "bluetooth", "gps_drv"}

// DiskStat holds filesystem capacity and usage statistics.
type DiskStat struct {
	TotalBytes uint64
	UsedBytes  uint64
	FreeBytes  uint64
	UsedPct    int
}

// FormatDF formats DiskStat in the exact "used / total (pct%)" shape produced by info.cgi.
func (d DiskStat) FormatDF() string {
	return fmt.Sprintf("%s / %s (%d%%)", FormatBytesHuman(d.UsedBytes), FormatBytesHuman(d.TotalBytes), d.UsedPct)
}

// FormatBytesHuman formats byte counts in busybox df -h style (e.g. "12.5M", "1.2G").
func FormatBytesHuman(b uint64) string {
	const (
		kb = 1024.0
		mb = kb * 1024.0
		gb = mb * 1024.0
		tb = gb * 1024.0
	)
	v := float64(b)
	switch {
	case v >= tb:
		return fmt.Sprintf("%.1fT", v/tb)
	case v >= gb:
		return fmt.Sprintf("%.1fG", v/gb)
	case v >= mb:
		return fmt.Sprintf("%.1fM", v/mb)
	case v >= kb:
		return fmt.Sprintf("%.1fK", v/kb)
	default:
		return fmt.Sprintf("%dB", b)
	}
}

// DiskUsage returns filesystem usage for path (e.g. "/data", "/tmp").
func DiskUsage(path string) (DiskStat, error) {
	return diskUsageOS(path)
}

// SetSystemTime sets the OS wall-clock to unixSec. On Linux it uses settimeofday(2),
// falling back to `date -s @<unixSec>` via runner if needed.
func SetSystemTime(ctx context.Context, runner CmdRunner, unixSec int64) error {
	if unixSec <= 0 {
		return fmt.Errorf("platform: invalid unix timestamp %d", unixSec)
	}
	if err := setSystemTimeOS(unixSec); err == nil {
		return nil
	} else if runner == nil {
		return err
	}
	return runner.Run(ctx, "date", "-s", "@"+strconv.FormatInt(unixSec, 10))
}

// WriteEtcTZ writes timezone string (e.g. "UTC0") to path (typically "/etc/TZ").
func WriteEtcTZ(path, tz string) error {
	if path == "" {
		path = "/etc/TZ"
	}
	return os.WriteFile(path, []byte(tz+"\n"), 0o644)
}

// Reboot triggers a clean OpenWrt reboot via `reboot`.
func Reboot(ctx context.Context, runner CmdRunner) error {
	if runner == nil {
		runner = NewOSRunner()
	}
	return runner.Run(ctx, "reboot")
}

// UnloadModules runs best-effort `rmmod` for each listed kernel module.
// If no modules are provided, DefaultUnusedModules is used.
func UnloadModules(ctx context.Context, runner CmdRunner, modules ...string) error {
	if runner == nil {
		runner = NewOSRunner()
	}
	if len(modules) == 0 {
		modules = DefaultUnusedModules
	}
	var firstErr error
	for _, mod := range modules {
		if mod == "" {
			continue
		}
		if err := runner.Run(ctx, "rmmod", mod); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// KernelInfo returns the kernel release (uname -r) and architecture (uname -m).
func KernelInfo() (release string, arch string) {
	return kernelInfoOS()
}
