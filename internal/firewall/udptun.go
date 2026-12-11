package firewall

import "context"

// CleanupBeforeTunStart clears stale fwmark 100 policy rules, table 100 routes, and tun0
// prior to starting hev-socks5-tunnel (mirrors start.sh lines 63-65).
func (f *Firewall) CleanupBeforeTunStart(ctx context.Context) {
	for i := 0; i < maxDeleteIterations; i++ {
		if err := f.ipCmd(ctx, "rule", "del", "fwmark", DefaultTunMark, "lookup", DefaultTunTable); err != nil {
			break
		}
	}
	_ = f.ipCmd(ctx, "route", "flush", "table", DefaultTunTable)
	f.DeleteTunInterface(ctx)
}

// SetupUDPTun brings tun0 up, configures the mangle UDPTUN chain and PREROUTING hook,
// and installs policy routing (fwmark 100 -> table 100 -> dev tun0), mirroring start.sh lines 69-78.
func (f *Firewall) SetupUDPTun(ctx context.Context) error {
	_ = f.ipCmd(ctx, "link", "set", f.tunIface, "up")
	if err := f.recreateChain(ctx, "mangle", "UDPTUN"); err != nil {
		return err
	}
	if err := f.ipt(ctx, "-t", "mangle", "-A", "UDPTUN", "-m", "mark", "--mark", DefaultSecondaryMark, "-j", "RETURN"); err != nil {
		return err
	}
	if err := f.ipt(ctx, "-t", "mangle", "-A", "UDPTUN", "-m", "mark", "--mark", DefaultBypassMark, "-j", "RETURN"); err != nil {
		return err
	}
	for _, cidr := range PrivateCIDRsMangle {
		if err := f.ipt(ctx, "-t", "mangle", "-A", "UDPTUN", "-d", cidr, "-j", "RETURN"); err != nil {
			return err
		}
	}
	if err := f.ipt(ctx, "-t", "mangle", "-A", "UDPTUN", "-p", "udp", "-j", "MARK", "--set-mark", DefaultTunMark); err != nil {
		return err
	}
	f.deleteRuleLoop(ctx, "mangle", "PREROUTING", "-i", f.lanIface, "-p", "udp", "-j", "UDPTUN")
	if err := f.ipt(ctx, "-t", "mangle", "-A", "PREROUTING", "-i", f.lanIface, "-p", "udp", "-j", "UDPTUN"); err != nil {
		return err
	}
	_ = f.ipCmd(ctx, "rule", "add", "fwmark", DefaultTunMark, "lookup", DefaultTunTable, "pref", DefaultTunTable)
	if err := f.ipCmd(ctx, "route", "add", "default", "dev", f.tunIface, "table", DefaultTunTable); err != nil {
		_ = f.ipCmd(ctx, "route", "replace", "default", "dev", f.tunIface, "table", DefaultTunTable)
	}
	return nil
}

// ClearUDPTun removes the mangle PREROUTING UDPTUN jump, flushes/deletes UDPTUN,
// and cleans policy rule & route table 100.
func (f *Firewall) ClearUDPTun(ctx context.Context) {
	f.deleteRuleLoop(ctx, "mangle", "PREROUTING", "-i", f.lanIface, "-p", "udp", "-j", "UDPTUN")
	_ = f.ipt(ctx, "-t", "mangle", "-F", "UDPTUN")
	_ = f.ipt(ctx, "-t", "mangle", "-X", "UDPTUN")
	for i := 0; i < maxDeleteIterations; i++ {
		if err := f.ipCmd(ctx, "rule", "del", "fwmark", DefaultTunMark, "lookup", DefaultTunTable); err != nil {
			break
		}
	}
	_ = f.ipCmd(ctx, "route", "flush", "table", DefaultTunTable)
}

// RestoreTable100Route brings tun0 up and replaces the default route in table 100
// (mirrors cmd.cgi tun_start lines 133-134).
func (f *Firewall) RestoreTable100Route(ctx context.Context) error {
	_ = f.ipCmd(ctx, "link", "set", f.tunIface, "up")
	return f.ipCmd(ctx, "route", "replace", "default", "dev", f.tunIface, "table", DefaultTunTable)
}

// DeleteTunInterface brings tun0 down and deletes it (best-effort).
func (f *Firewall) DeleteTunInterface(ctx context.Context) {
	_ = f.ipCmd(ctx, "link", "set", f.tunIface, "down")
	_ = f.ipCmd(ctx, "link", "del", f.tunIface)
}
