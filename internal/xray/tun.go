package xray

import (
	"context"
	"errors"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

// ErrTunStartFailed is returned when tun0 does not come up within the wait timeout.
var ErrTunStartFailed = errors.New("TUN baslamiyor")

// IsHevRunning reports whether hev-socks5-tunnel is currently running.
func (m *Manager) IsHevRunning() bool {
	if m.IsHevRunningFunc != nil {
		return m.IsHevRunningFunc()
	}
	pids, err := m.proc.FindPIDsByCmdline("hev-socks5")
	return err == nil && len(pids) > 0
}

// IsTunRunning reports whether both hev-socks5-tunnel is running and the tun0 interface exists
// (mirrors cmd.cgi tun_running()).
func (m *Manager) IsTunRunning() bool {
	return m.IsHevRunning() && m.ifaceExists(m.paths.TUNIface)
}

// StartTun stops any existing hev-socks5-tunnel, deletes tun0, starts hev-socks5-tunnel
// detached logging to /tmp/hev.log, waits up to 10s for tun0, brings tun0 up, and restores
// the table 100 default route (mirrors cmd.cgi tun_start + start.sh wait loop).
func (m *Manager) StartTun(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	_, _ = m.killByMatch("hev-socks5")
	m.fw.DeleteTunInterface(ctx)
	sleepCtx(ctx, m.stopKillDelay())

	if _, err := m.launchHevDetached(); err != nil {
		return err
	}
	if !m.waitForTun(ctx) {
		return ErrTunStartFailed
	}
	_ = m.fw.RestoreTable100Route(ctx)
	if !m.IsTunRunning() {
		return ErrTunStartFailed
	}
	return nil
}

// StopTun terminates hev-socks5-tunnel and deletes the tun0 interface (mirrors cmd.cgi tun_stop).
func (m *Manager) StopTun(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	_, _ = m.killByMatch("hev-socks5")
	sleepCtx(ctx, m.stopKillDelay())
	m.fw.DeleteTunInterface(ctx)
	return nil
}

func (m *Manager) launchHevDetached() (int, error) {
	return m.runner.StartDetached(m.paths.HevTunBin, []string{m.paths.HevTunConfig}, platform.StartOptions{
		StdoutPath:   m.paths.HevLog,
		StderrPath:   m.paths.HevLog,
		AppendOutput: true,
		IgnoreHUP:    true,
	})
}

func (m *Manager) waitForTun(ctx context.Context) bool {
	if m.ifaceExists(m.paths.TUNIface) {
		return true
	}
	timeout := m.tunWaitTimeout()
	interval := m.tunWaitInterval()
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return false
		case <-deadline.C:
			return m.ifaceExists(m.paths.TUNIface)
		case <-ticker.C:
			if m.ifaceExists(m.paths.TUNIface) {
				return true
			}
		}
	}
}
