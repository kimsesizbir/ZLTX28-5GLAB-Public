package daemon

import (
	"context"
	"log"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/xray"
)

const defaultBootGraceSeconds = 25.0

// BootAutostart replaces autostart_xray.sh and boot.hook's autostart branch.
// On startup, if system uptime < 25s it waits the remaining boot grace; then if
// /data/xray/autostart exists it starts Xray (unless already running or /tmp/xray_stopped
// exists), otherwise it creates /tmp/xray_stopped when Xray is not running.
type BootAutostart struct {
	paths   config.Paths
	proc    *platform.ProcFS
	xrayMgr *xray.Manager

	// Configurable overrides for testing.
	GraceSeconds float64
	ReadUptime   func() (float64, error)
	Logf         func(format string, args ...any)
	// LicenseValid, when non-nil and false, skips autostart entirely:
	// Xray must not start before online license verification succeeds.
	LicenseValid func() bool
}

// NewBootAutostart creates a BootAutostart worker.
func NewBootAutostart(paths config.Paths, proc *platform.ProcFS, xrayMgr *xray.Manager) *BootAutostart {
	if proc == nil {
		proc = platform.NewProcFS(paths.ProcDir)
	}
	return &BootAutostart{
		paths:        paths,
		proc:         proc,
		xrayMgr:      xrayMgr,
		GraceSeconds: defaultBootGraceSeconds,
		Logf:         log.Printf,
	}
}

func (b *BootAutostart) Name() string { return "boot_autostart" }

// Run executes the one-shot boot autostart sequence.
func (b *BootAutostart) Run(ctx context.Context) {
	grace := b.GraceSeconds
	if grace < 0 {
		grace = 0
	}

	if uptime, err := b.uptime(); err == nil && uptime >= 0 && uptime < grace {
		wait := time.Duration((grace - uptime) * float64(time.Second))
		sleepCtx(ctx, wait)
		if ctx.Err() != nil {
			return
		}
	}

	if b.LicenseValid != nil && !b.LicenseValid() {
		if b.Logf != nil {
			b.Logf("daemon/boot_autostart: license unverified, autostart skipped")
		}
		return
	}

	if config.FileExists(b.paths.AutostartFlag) {
		if config.FileExists(b.paths.XrayStoppedFlag) {
			return
		}
		if b.xrayMgr != nil && !b.xrayMgr.IsXrayRunning() {
			if err := b.xrayMgr.StartSync(ctx); err != nil && b.Logf != nil {
				b.Logf("daemon/boot_autostart: StartSync failed: %v", err)
			}
		}
		return
	}

	// Autostart disabled: mark /tmp/xray_stopped so watchdog will not start Xray.
	if b.xrayMgr == nil || !b.xrayMgr.IsXrayRunning() {
		_ = config.TouchFile(b.paths.XrayStoppedFlag)
	}
}

func (b *BootAutostart) uptime() (float64, error) {
	if b.ReadUptime != nil {
		return b.ReadUptime()
	}
	return b.proc.ReadUptime()
}
