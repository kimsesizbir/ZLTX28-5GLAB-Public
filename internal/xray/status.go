package xray

import "context"

// Status mirrors the exact JSON schema of /cmd.cgi?a=status.
type Status struct {
	OK        bool `json:"ok"`
	Xray      bool `json:"xray"`
	Tun       bool `json:"tun"`
	TProxy    bool `json:"tproxy"`
	Autostart bool `json:"autostart"`
}

// IsXrayRunning reports whether an xray process with "-config" is running.
// Uses ("xray", "-config") rather than ("xray", "config") so hev-socks5-tunnel's
// /data/xray/tun_config.yml argument is never falsely matched.
func (m *Manager) IsXrayRunning() bool {
	if m.IsXrayRunningFunc != nil {
		return m.IsXrayRunningFunc()
	}
	pids, err := m.proc.FindPIDsBySubstrings("xray", "-config")
	return err == nil && len(pids) > 0
}

// GetStatus gathers live Xray, TUN, TProxy, and Autostart states.
// When test hooks are unset, xray and hev-socks5 PIDs are scanned in a single /proc pass.
func (m *Manager) GetStatus(ctx context.Context) Status {
	if ctx == nil {
		ctx = context.Background()
	}
	var xrayUp, tunUp bool
	if m.IsXrayRunningFunc == nil && m.IsHevRunningFunc == nil {
		found, err := m.proc.FindPIDsMulti(map[string][]string{
			"xray": {"xray", "-config"},
			"hev":  {"hev-socks5"},
		})
		if err == nil {
			xrayUp = len(found["xray"]) > 0
			hevUp := len(found["hev"]) > 0
			tunUp = hevUp && m.ifaceExists(m.paths.TUNIface)
		}
	} else {
		xrayUp = m.IsXrayRunning()
		tunUp = m.IsTunRunning()
	}
	return Status{
		OK:        true,
		Xray:      xrayUp,
		Tun:       tunUp,
		TProxy:    m.fw.IsTProxyActive(ctx),
		Autostart: m.IsAutostartEnabled(),
	}
}

// EnableTProxy enables TProxy via the firewall manager (clears tproxy_off flag).
func (m *Manager) EnableTProxy(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	return m.fw.EnableTProxy(ctx)
}

// DisableTProxy disables TProxy via the firewall manager (sets tproxy_off flag).
func (m *Manager) DisableTProxy(ctx context.Context) error {
	if ctx == nil {
		ctx = context.Background()
	}
	return m.fw.DisableTProxy(ctx)
}
