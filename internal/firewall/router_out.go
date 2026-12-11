package firewall

import "context"

// DetachRouterOut removes OUTPUT jumps to XRAYOUT and XRAYDNS without deleting the chains
// (mirrors start.sh lines 24-25 and watchdog.sh lines 14-15, 37-38).
func (f *Firewall) DetachRouterOut(ctx context.Context) {
	f.deleteRuleLoop(ctx, "mangle", "OUTPUT", "-j", "XRAYOUT")
	f.deleteRuleLoop(ctx, "nat", "OUTPUT", "-j", "XRAYDNS")
}

// SetupRouterOut configures mangle XRAYOUT (router self-originated traffic -> mark 100 -> tun0,
// bypassing proxyIP to avoid loops) and nat XRAYDNS (external DNS -> 1.1.1.1:53),
// mirroring start.sh lines 80-98.
func (f *Firewall) SetupRouterOut(ctx context.Context, proxyIP string) error {
	if err := f.recreateChain(ctx, "mangle", "XRAYOUT"); err != nil {
		return err
	}
	if err := f.ipt(ctx, "-t", "mangle", "-A", "XRAYOUT", "-m", "mark", "--mark", DefaultSecondaryMark, "-j", "RETURN"); err != nil {
		return err
	}
	if err := f.ipt(ctx, "-t", "mangle", "-A", "XRAYOUT", "-m", "mark", "--mark", DefaultBypassMark, "-j", "RETURN"); err != nil {
		return err
	}
	for _, cidr := range PrivateCIDRsMangle {
		if err := f.ipt(ctx, "-t", "mangle", "-A", "XRAYOUT", "-d", cidr, "-j", "RETURN"); err != nil {
			return err
		}
	}
	if proxyIP = trimSpaces(proxyIP); proxyIP != "" {
		if err := f.ipt(ctx, "-t", "mangle", "-A", "XRAYOUT", "-d", proxyIP, "-j", "RETURN"); err != nil {
			return err
		}
	}
	// Router-originated ICMP (e.g. modem shell `ping`) cannot traverse the
	// SOCKS/TUN path (hev drops ICMP), so let it egress directly over WAN.
	if err := f.ipt(ctx, "-t", "mangle", "-A", "XRAYOUT", "-p", "icmp", "-j", "RETURN"); err != nil {
		return err
	}
	if err := f.ipt(ctx, "-t", "mangle", "-A", "XRAYOUT", "-j", "MARK", "--set-mark", DefaultTunMark); err != nil {
		return err
	}
	f.deleteRuleLoop(ctx, "mangle", "OUTPUT", "-j", "XRAYOUT")
	if err := f.ipt(ctx, "-t", "mangle", "-I", "OUTPUT", "1", "-j", "XRAYOUT"); err != nil {
		return err
	}

	if err := f.recreateChain(ctx, "nat", "XRAYDNS"); err != nil {
		return err
	}
	if err := f.ipt(ctx, "-t", "nat", "-A", "XRAYDNS", "-m", "mark", "--mark", DefaultSecondaryMark, "-j", "RETURN"); err != nil {
		return err
	}
	if err := f.ipt(ctx, "-t", "nat", "-A", "XRAYDNS", "-m", "mark", "--mark", DefaultBypassMark, "-j", "RETURN"); err != nil {
		return err
	}
	for _, cidr := range PrivateCIDRsDNS {
		if err := f.ipt(ctx, "-t", "nat", "-A", "XRAYDNS", "-d", cidr, "-j", "RETURN"); err != nil {
			return err
		}
	}
	if err := f.ipt(ctx, "-t", "nat", "-A", "XRAYDNS", "-p", "udp", "--dport", "53", "-j", "DNAT", "--to-destination", DefaultDNSTarget); err != nil {
		return err
	}
	if err := f.ipt(ctx, "-t", "nat", "-A", "XRAYDNS", "-p", "tcp", "--dport", "53", "-j", "DNAT", "--to-destination", DefaultDNSTarget); err != nil {
		return err
	}
	f.deleteRuleLoop(ctx, "nat", "OUTPUT", "-j", "XRAYDNS")
	return f.ipt(ctx, "-t", "nat", "-I", "OUTPUT", "1", "-j", "XRAYDNS")
}

// ClearRouterOut detaches, flushes, and deletes XRAYOUT and XRAYDNS (mirrors start.sh lines 101-104).
func (f *Firewall) ClearRouterOut(ctx context.Context) {
	f.DetachRouterOut(ctx)
	_ = f.ipt(ctx, "-t", "mangle", "-F", "XRAYOUT")
	_ = f.ipt(ctx, "-t", "mangle", "-X", "XRAYOUT")
	_ = f.ipt(ctx, "-t", "nat", "-F", "XRAYDNS")
	_ = f.ipt(ctx, "-t", "nat", "-X", "XRAYDNS")
}

// EnsureRouterOutRules checks that OUTPUT jumps to XRAYOUT and XRAYDNS exist when their
// chains exist, re-inserting them at position 1 if missing (mirrors watchdog.sh lines 30-35).
func (f *Firewall) EnsureRouterOutRules(ctx context.Context) (readdedOut bool, readdedDNS bool, err error) {
	if f.chainExists(ctx, "mangle", "XRAYOUT") && !f.ruleExists(ctx, "mangle", "OUTPUT", "-j", "XRAYOUT") {
		if e := f.ipt(ctx, "-t", "mangle", "-I", "OUTPUT", "1", "-j", "XRAYOUT"); e != nil {
			err = e
		} else {
			readdedOut = true
		}
	}
	if f.chainExists(ctx, "nat", "XRAYDNS") && !f.ruleExists(ctx, "nat", "OUTPUT", "-j", "XRAYDNS") {
		if e := f.ipt(ctx, "-t", "nat", "-I", "OUTPUT", "1", "-j", "XRAYDNS"); e != nil {
			if err == nil {
				err = e
			}
		} else {
			readdedDNS = true
		}
	}
	return readdedOut, readdedDNS, err
}
