package daemon

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/firewall"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/xray"
)

const (
	defaultWatchdogBootWaitSec = 35.0
	defaultWatchdogInterval    = 10 * time.Second
	defaultWatchdogLockDelay   = 3 * time.Second
	defaultRestartPostDelay    = 5 * time.Second
)

// Watchdog replaces /data/xray/watchdog.sh with 100% behavioral parity.
type Watchdog struct {
	paths   config.Paths
	proc    *platform.ProcFS
	fw      *firewall.Firewall
	xrayMgr *xray.Manager

	// Configurable overrides for testing.
	BootWaitSeconds  float64
	Interval         time.Duration
	LockSkipDelay    time.Duration
	RestartPostDelay time.Duration
	ReadUptime       func() (float64, error)
	InterfaceExists  func(iface string) bool
	Logf             func(format string, args ...any)
	// LicenseValid, when non-nil, gates all watchdog action: while the
	// online license is unverified the watchdog must not (re)start Xray.
	LicenseValid func() bool
}

// NewWatchdog constructs a Watchdog worker.
func NewWatchdog(paths config.Paths, proc *platform.ProcFS, fw *firewall.Firewall, xrayMgr *xray.Manager) *Watchdog {
	if proc == nil {
		proc = platform.NewProcFS(paths.ProcDir)
	}
	return &Watchdog{
		paths:            paths,
		proc:             proc,
		fw:               fw,
		xrayMgr:          xrayMgr,
		BootWaitSeconds:  defaultWatchdogBootWaitSec,
		Interval:         defaultWatchdogInterval,
		LockSkipDelay:    defaultWatchdogLockDelay,
		RestartPostDelay: defaultRestartPostDelay,
		Logf:             log.Printf,
	}
}

func (w *Watchdog) Name() string { return "watchdog" }

// Run waits until system uptime >= 35s (so it does not race boot_autostart),
// then runs Tick every 10s until ctx is canceled.
func (w *Watchdog) Run(ctx context.Context) {
	waitSec := w.BootWaitSeconds
	if waitSec < 0 {
		waitSec = 0
	}
	if uptime, err := w.uptime(); err == nil && uptime >= 0 && uptime < waitSec {
		sleepCtx(ctx, time.Duration((waitSec-uptime)*float64(time.Second)))
		if ctx.Err() != nil {
			return
		}
	}

	interval := w.Interval
	if interval <= 0 {
		interval = defaultWatchdogInterval
	}
	lockDelay := w.LockSkipDelay
	if lockDelay <= 0 {
		lockDelay = defaultWatchdogLockDelay
	}

	for {
		if ctx.Err() != nil {
			return
		}
		if w.xrayMgr != nil && w.xrayMgr.IsStartLocked() {
			sleepCtx(ctx, lockDelay)
			continue
		}
		w.Tick(ctx)
		sleepCtx(ctx, interval)
	}
}

// Tick performs a single watchdog reconciliation cycle (mirroring one loop iteration of watchdog.sh).
func (w *Watchdog) Tick(ctx context.Context) {
	if ctx.Err() != nil || w.xrayMgr == nil || w.fw == nil {
		return
	}
	if w.LicenseValid != nil && !w.LicenseValid() {
		return
	}

	// 1. Skip while start is locked
	if w.xrayMgr.IsStartLocked() {
		return
	}

	// 2. If manually stopped, ensure OUTPUT rules are detached and do nothing else
	if config.FileExists(w.paths.XrayStoppedFlag) {
		w.fw.DetachRouterOut(ctx)
		return
	}

	// 3. Restart Xray if dead
	if !w.xrayMgr.IsXrayRunning() {
		w.appendLog(fmt.Sprintf("%s: Xray oldu, yeniden baslatiliyor", time.Now().Format(time.RFC3339)))
		if err := w.xrayMgr.StartSync(ctx); err != nil && w.Logf != nil {
			w.Logf("daemon/watchdog: StartSync failed: %v", err)
		}
		sleepCtx(ctx, w.RestartPostDelay)
		if ctx.Err() != nil {
			return
		}
	}

	// 4. Ensure TTL/HL rule
	_ = w.fw.EnsureTTL(ctx)

	// 5. Ensure nat PREROUTING -j XRAY when !tproxy_off && xray running
	if !config.FileExists(w.paths.TProxyOffFlag) && w.xrayMgr.IsXrayRunning() {
		if readded, _ := w.fw.EnsureTProxy(ctx); readded {
			w.appendLog(fmt.Sprintf("%s: tproxy kurali geri eklendi", time.Now().Format(time.RFC3339)))
		}
	}

	// 6. If tun0 is up ensure XRAYOUT & XRAYDNS, otherwise detach them
	if w.ifaceExists(w.paths.TUNIface) {
		reOut, reDNS, _ := w.fw.EnsureRouterOutRules(ctx)
		if reOut {
			w.appendLog(fmt.Sprintf("%s: XRAYOUT kurali geri eklendi", time.Now().Format(time.RFC3339)))
		}
		if reDNS {
			w.appendLog(fmt.Sprintf("%s: XRAYDNS kurali geri eklendi", time.Now().Format(time.RFC3339)))
		}
	} else {
		w.fw.DetachRouterOut(ctx)
	}
}

func (w *Watchdog) uptime() (float64, error) {
	if w.ReadUptime != nil {
		return w.ReadUptime()
	}
	return w.proc.ReadUptime()
}

func (w *Watchdog) ifaceExists(iface string) bool {
	if w.InterfaceExists != nil {
		return w.InterfaceExists(iface)
	}
	return platform.InterfaceExists(iface)
}

func (w *Watchdog) appendLog(line string) {
	if w.paths.WatchdogLog == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(w.paths.WatchdogLog), 0o755)
	f, err := os.OpenFile(w.paths.WatchdogLog, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line + "\n")
}
