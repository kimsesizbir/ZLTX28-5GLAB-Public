package xray

import (
	"context"
	"fmt"
	"log"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/firewall"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

const (
	// XrayNoFileLimit is the RLIMIT_NOFILE applied to xray.bin (matches /data/xray/bin/xray).
	XrayNoFileLimit uint64 = 32768
	// XrayGOGC is the GC percent for xray.bin.
	XrayGOGC = "25"
	// XrayMemLimit is the GOMEMLIMIT for xray.bin (72MiB prevents GC thrashing during geo/startup).
	XrayMemLimit = "72MiB"
)

// Manager orchestrates the Xray proxy, hev-socks5-tunnel, iptables rules, hosts pinning,
// autostart flag, and log management with 100% parity to start.sh and cmd.cgi.
type Manager struct {
	paths  config.Paths
	runner platform.CmdRunner
	proc   *platform.ProcFS
	sys    *platform.SysFS
	fw     *firewall.Firewall

	// Optional configuration & test hooks (zero values use production defaults).
	UseWrapper        bool
	DefaultRouteWait  time.Duration
	XrayBootDelay     time.Duration
	TunWaitTimeout    time.Duration
	TunWaitInterval   time.Duration
	HTTPStartWait     time.Duration
	StopKillDelay     time.Duration
	ResolveHost       func(ctx context.Context, host string) (string, error)
	InterfaceExists   func(iface string) bool
	HasDefaultRoute   func(ctx context.Context) bool
	KillByMatch       func(substrings ...string) (int, error)
	IsXrayRunningFunc func() bool
	IsHevRunningFunc  func() bool
	IsPIDAliveFunc    func(pid int) bool
	Logf              func(format string, args ...any)

	lockMu   sync.Mutex
	inFlight atomic.Bool
}

// NewManager constructs an Xray Manager using the provided foundation components.
func NewManager(
	paths config.Paths,
	runner platform.CmdRunner,
	proc *platform.ProcFS,
	sys *platform.SysFS,
	fw *firewall.Firewall,
) *Manager {
	if runner == nil {
		runner = platform.NewOSRunner()
	}
	if proc == nil {
		proc = platform.NewProcFS(paths.ProcDir)
	}
	if sys == nil {
		sys = platform.NewSysFS(paths.SysDir, paths.ProcDir)
	}
	if fw == nil {
		fw = firewall.New(runner, paths)
	}
	return &Manager{
		paths:            paths,
		runner:           runner,
		proc:             proc,
		sys:              sys,
		fw:               fw,
		DefaultRouteWait: 20 * time.Second,
		XrayBootDelay:    2 * time.Second,
		TunWaitTimeout:   10 * time.Second,
		TunWaitInterval:  1 * time.Second,
		HTTPStartWait:    3 * time.Second,
		StopKillDelay:    1 * time.Second,
		Logf:             log.Printf,
	}
}

// IsStartLocked returns true if an in-process start is active or /tmp/xray_start.lock
// is held by a live process (mirrors cmd.cgi start_locked() and watchdog.sh lock check).
func (m *Manager) IsStartLocked() bool {
	if m.inFlight.Load() {
		return true
	}
	lockDir := m.paths.XrayStartLock
	if lockDir == "" {
		return false
	}
	st, err := os.Stat(lockDir)
	if err != nil || !st.IsDir() {
		return false
	}
	pidBytes, err := os.ReadFile(filepath.Join(lockDir, "pid"))
	if err != nil {
		return false
	}
	pid, err := strconv.Atoi(strings.TrimSpace(string(pidBytes)))
	if err != nil || pid <= 0 {
		return false
	}
	return m.isPIDAlive(pid)
}

// acquireStartLock acquires both the in-process atomic guard and /tmp/xray_start.lock/pid.
// Returns (releaseFn, true) on success, or (nil, false) if another start is already running.
func (m *Manager) acquireStartLock() (func(), bool) {
	m.lockMu.Lock()
	defer m.lockMu.Unlock()

	if m.inFlight.Load() {
		return nil, false
	}

	lockDir := m.paths.XrayStartLock
	if lockDir != "" {
		if err := os.Mkdir(lockDir, 0o755); err != nil {
			// Check if existing lock belongs to a live process.
			if pidBytes, rerr := os.ReadFile(filepath.Join(lockDir, "pid")); rerr == nil {
				if pid, perr := strconv.Atoi(strings.TrimSpace(string(pidBytes))); perr == nil && pid > 0 && m.isPIDAlive(pid) {
					return nil, false
				}
			}
			// Stale lock: remove and recreate once.
			_ = os.RemoveAll(lockDir)
			if err2 := os.Mkdir(lockDir, 0o755); err2 != nil {
				return nil, false
			}
		}
		_ = os.WriteFile(filepath.Join(lockDir, "pid"), []byte(strconv.Itoa(os.Getpid())+"\n"), 0o644)
	}

	m.inFlight.Store(true)
	return func() {
		m.lockMu.Lock()
		defer m.lockMu.Unlock()
		m.inFlight.Store(false)
		if lockDir != "" {
			_ = os.RemoveAll(lockDir)
		}
	}, true
}

// StartSync executes the full synchronous Xray + TProxy + TUN + Router-OUTPUT + TTL
// startup sequence mirroring /data/xray/start.sh 100%.
func (m *Manager) StartSync(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}

	// 1. Timezone, THP madvise, remove /tmp/xray_stopped
	_ = os.Setenv("TZ", "UTC0")
	_ = platform.WriteEtcTZ(m.paths.EtcTZ, "UTC0")
	_ = m.sys.SetTHPMadvise()
	_ = config.RemoveFile(m.paths.XrayStoppedFlag)

	// 2. Acquire start lock (compatible with /tmp/xray_start.lock)
	release, acquired := m.acquireStartLock()
	if !acquired {
		return nil
	}
	defer release()

	// 3. Remove OUTPUT jumps first so xray DNS/handshake never stalls during startup
	m.fw.DetachRouterOut(ctx)

	// 4. Wait for default route (ccmni1) up to 20s during boot
	m.waitDefaultRoute(ctx)

	// 5. Pin proxy host in /etc/hosts and write /tmp/xray_out_ip
	_, proxyIP, _ := m.PinProxyHost(ctx)

	// 6. Setup nat XRAY chain
	if err := m.fw.SetupXrayChain(ctx); err != nil {
		m.logf("xray: SetupXrayChain failed: %v", err)
	}

	// 7. Cleanly stop old xray & hev-socks5-tunnel processes
	m.killXrayAndHev()
	sleepCtx(ctx, m.stopKillDelay())

	// 8. Start xray detached (SIGHUP immune, RLIMIT_NOFILE=32768, GOGC=25, GOMEMLIMIT=56MiB)
	if _, err := m.launchXrayDetached(); err != nil {
		return fmt.Errorf("xray start failed: %w", err)
	}

	// 9. Wait ~2s then attach nat PREROUTING -j XRAY
	sleepCtx(ctx, m.xrayBootDelay())
	if !config.FileExists(m.paths.TProxyOffFlag) {
		if err := m.fw.AttachTProxy(ctx); err != nil {
			m.logf("xray: AttachTProxy failed: %v", err)
		}
	}

	// 10. UDP + OUTPUT: clean old tun0/table 100, start hev-socks5-tunnel, wait up to 10s
	m.fw.CleanupBeforeTunStart(ctx)
	_, hevErr := m.launchHevDetached()
	if hevErr == nil && m.waitForTun(ctx) {
		if err := m.fw.SetupUDPTun(ctx); err != nil {
			m.logf("xray: SetupUDPTun failed: %v", err)
		}
		if err := m.fw.SetupRouterOut(ctx, proxyIP); err != nil {
			m.logf("xray: SetupRouterOut failed: %v", err)
		}
		pLabel := proxyIP
		if pLabel == "" {
			pLabel = "none"
		}
		m.appendWatchdogLog(fmt.Sprintf("[%s] OUTPUT + XRAYDNS AKTIF (proxy=%s)", time.Now().Format(time.RFC3339), pLabel))
	} else {
		m.fw.ClearRouterOut(ctx)
		m.appendWatchdogLog(fmt.Sprintf("[%s] [HATA] tun0 kalkmadi -> UDP/OUTPUT temizlendi", time.Now().Format(time.RFC3339)))
	}

	// 11. Ensure TTL/HL mangle rule
	_ = m.fw.EnsureTTL(ctx)
	return nil
}

// StartAsync launches StartSync in the background (non-blocking HTTP start) and waits up to 3s
// for Xray to come up, returning exact legacy messages ("Xray baslatildi" / "Xray baslatiliyor...").
func (m *Manager) StartAsync(ctx context.Context) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_ = config.RemoveFile(m.paths.XrayStoppedFlag)
	if m.IsXrayRunning() {
		return "Xray baslatildi", nil
	}
	if !m.IsStartLocked() {
		go func() {
			if err := m.StartSync(context.Background()); err != nil {
				m.logf("xray: async start error: %v", err)
			}
		}()
	}
	if m.waitXrayUp(ctx) {
		return "Xray baslatildi", nil
	}
	return "Xray baslatiliyor...", nil
}

// Stop touches /tmp/xray_stopped, clears all xray iptables rules + flushes XRAY chain,
// stops xray & hev-socks5-tunnel, and deletes tun0 (mirrors cmd.cgi a=stop).
func (m *Manager) Stop(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	_ = config.TouchFile(m.paths.XrayStoppedFlag)
	m.fw.ClearAllXrayRules(ctx)
	_ = m.fw.FlushXrayChain(ctx)
	m.killXrayAndHev()
	m.fw.DeleteTunInterface(ctx)
	return nil
}

// RestartAsync stops existing xray/hev & rules (if not already start-locked), launches StartSync
// in the background, and waits up to 3s, returning exact legacy messages
// ("Xray yeniden baslatildi" / "Xray baslatiliyor...").
func (m *Manager) RestartAsync(ctx context.Context) (string, error) {
	if ctx == nil {
		ctx = context.Background()
	}
	_ = config.RemoveFile(m.paths.XrayStoppedFlag)
	if !m.IsStartLocked() {
		m.fw.ClearAllXrayRules(ctx)
		m.killXrayAndHev()
		go func() {
			if err := m.StartSync(context.Background()); err != nil {
				m.logf("xray: async restart error: %v", err)
			}
		}()
	}
	if m.waitXrayUp(ctx) {
		return "Xray yeniden baslatildi", nil
	}
	return "Xray baslatiliyor...", nil
}

// RestartSync performs a synchronous stop of rules/processes followed by StartSync (for CLI use).
func (m *Manager) RestartSync(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	_ = config.RemoveFile(m.paths.XrayStoppedFlag)
	if !m.IsStartLocked() {
		m.fw.ClearAllXrayRules(ctx)
		m.killXrayAndHev()
	}
	return m.StartSync(ctx)
}

func (m *Manager) launchXrayDetached() (int, error) {
	if m.UseWrapper && m.paths.XrayWrapper != "" && config.FileExists(m.paths.XrayWrapper) {
		return m.runner.StartDetached(m.paths.XrayWrapper, []string{"-config", m.paths.XrayConfigJSON}, platform.StartOptions{
			Env:       []string{"TZ=UTC0"},
			IgnoreHUP: true,
		})
	}
	return m.runner.StartDetached(m.paths.XrayBin, []string{"-config", m.paths.XrayConfigJSON}, platform.StartOptions{
		Env: []string{
			"TZ=UTC0",
			"GOGC=" + XrayGOGC,
			"GOMEMLIMIT=" + XrayMemLimit,
		},
		NoFileLimit: XrayNoFileLimit,
		IgnoreHUP:   true,
	})
}

func (m *Manager) killXrayAndHev() {
	_, _ = m.killByMatch("xray", "-config")
	_, _ = m.killByMatch("hev-socks5")
}

func (m *Manager) killByMatch(substrings ...string) (int, error) {
	if m.KillByMatch != nil {
		return m.KillByMatch(substrings...)
	}
	return platform.KillByMatch(m.proc, substrings...)
}

func (m *Manager) ifaceExists(iface string) bool {
	if m.InterfaceExists != nil {
		return m.InterfaceExists(iface)
	}
	return platform.InterfaceExists(iface)
}

func (m *Manager) isPIDAlive(pid int) bool {
	if m.IsPIDAliveFunc != nil {
		return m.IsPIDAliveFunc(pid)
	}
	return platform.IsPIDAlive(pid)
}

func (m *Manager) waitDefaultRoute(ctx context.Context) bool {
	timeout := m.DefaultRouteWait
	if timeout <= 0 {
		timeout = 20 * time.Second
	}
	if m.HasDefaultRoute != nil {
		if m.HasDefaultRoute(ctx) {
			return true
		}
		deadline := time.NewTimer(timeout)
		defer deadline.Stop()
		ticker := time.NewTicker(100 * time.Millisecond)
		defer ticker.Stop()
		for {
			select {
			case <-ctx.Done():
				return false
			case <-deadline.C:
				return m.HasDefaultRoute(ctx)
			case <-ticker.C:
				if m.HasDefaultRoute(ctx) {
					return true
				}
			}
		}
	}
	return platform.WaitDefaultRoute(ctx, m.runner, timeout)
}

func (m *Manager) waitXrayUp(ctx context.Context) bool {
	if m.IsXrayRunning() {
		return true
	}
	wait := m.HTTPStartWait
	if wait <= 0 {
		wait = 3 * time.Second
	}
	deadline := time.NewTimer(wait)
	defer deadline.Stop()
	ticker := time.NewTicker(250 * time.Millisecond)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return m.IsXrayRunning()
		case <-deadline.C:
			return m.IsXrayRunning()
		case <-ticker.C:
			if m.IsXrayRunning() {
				return true
			}
		}
	}
}

func (m *Manager) appendWatchdogLog(line string) {
	if m.paths.WatchdogLog == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(m.paths.WatchdogLog), 0o755)
	f, err := os.OpenFile(m.paths.WatchdogLog, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return
	}
	defer f.Close()
	_, _ = f.WriteString(line + "\n")
}

func (m *Manager) logf(format string, args ...any) {
	if m.Logf != nil {
		m.Logf(format, args...)
	}
}

func (m *Manager) xrayBootDelay() time.Duration {
	if m.XrayBootDelay > 0 {
		return m.XrayBootDelay
	}
	return 2 * time.Second
}

func (m *Manager) tunWaitTimeout() time.Duration {
	if m.TunWaitTimeout > 0 {
		return m.TunWaitTimeout
	}
	return 10 * time.Second
}

func (m *Manager) tunWaitInterval() time.Duration {
	if m.TunWaitInterval > 0 {
		return m.TunWaitInterval
	}
	return time.Second
}

func (m *Manager) stopKillDelay() time.Duration {
	if m.StopKillDelay > 0 {
		return m.StopKillDelay
	}
	return time.Second
}

func sleepCtx(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
