package firewall

import (
	"context"
	"errors"
	"strings"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
)

// SetupXrayChain recreates the nat XRAY chain with the exact bypass and TCP REDIRECT rules
// from start.sh (192.168.70.1:443 RETURN, PrivateCIDRsTCP RETURN, mark 0xff RETURN, REDIRECT 12345).
func (f *Firewall) SetupXrayChain(ctx context.Context) error {
	if err := f.recreateChain(ctx, "nat", "XRAY"); err != nil {
		return err
	}
	if err := f.ipt(ctx, "-t", "nat", "-A", "XRAY", "-d", DefaultLocalBypassIP, "-p", "tcp", "--dport", "443", "-j", "RETURN"); err != nil {
		return err
	}
	for _, cidr := range PrivateCIDRsTCP {
		if err := f.ipt(ctx, "-t", "nat", "-A", "XRAY", "-d", cidr, "-j", "RETURN"); err != nil {
			return err
		}
	}
	if err := f.ipt(ctx, "-t", "nat", "-A", "XRAY", "-m", "mark", "--mark", DefaultBypassMark, "-j", "RETURN"); err != nil {
		return err
	}
	return f.ipt(ctx, "-t", "nat", "-A", "XRAY", "-p", "tcp", "-j", "REDIRECT", "--to-ports", DefaultTProxyPort)
}

// AttachTProxy deduplicates and inserts `nat PREROUTING -j XRAY` at position 1 (start.sh).
func (f *Firewall) AttachTProxy(ctx context.Context) error {
	f.deleteRuleLoop(ctx, "nat", "PREROUTING", "-j", "XRAY")
	if !f.ruleExists(ctx, "nat", "PREROUTING", "-j", "XRAY") {
		return f.ipt(ctx, "-t", "nat", "-I", "PREROUTING", "1", "-j", "XRAY")
	}
	return nil
}

// EnableTProxy clears /data/xray/tproxy_off, inserts `nat PREROUTING -j XRAY` at position 1,
// and verifies it is active (mirrors cmd.cgi tproxy_on).
func (f *Firewall) EnableTProxy(ctx context.Context) error {
	if err := config.RemoveFile(f.paths.TProxyOffFlag); err != nil {
		return err
	}
	if !f.ruleExists(ctx, "nat", "PREROUTING", "-j", "XRAY") {
		_ = f.ipt(ctx, "-t", "nat", "-I", "PREROUTING", "1", "-j", "XRAY")
	}
	if !f.IsTProxyActive(ctx) {
		return errors.New("TProxy eklenemedi")
	}
	return nil
}

// DisableTProxy detaches `nat PREROUTING -j XRAY` and creates /data/xray/tproxy_off
// (mirrors cmd.cgi tproxy_off).
func (f *Firewall) DisableTProxy(ctx context.Context) error {
	f.deleteRuleLoop(ctx, "nat", "PREROUTING", "-j", "XRAY")
	return config.TouchFile(f.paths.TProxyOffFlag)
}

// IsTProxyActive checks whether `iptables -t nat -S PREROUTING` references XRAY
// (mirrors cmd.cgi tproxy_active()).
func (f *Firewall) IsTProxyActive(ctx context.Context) bool {
	out, err := f.iptOut(ctx, "-t", "nat", "-S", "PREROUTING")
	if err != nil {
		return false
	}
	return strings.Contains(string(out), "XRAY")
}

// EnsureTProxy re-inserts `nat PREROUTING -j XRAY` if /data/xray/tproxy_off does not exist,
// the XRAY chain exists, and the PREROUTING jump is missing (mirrors watchdog.sh).
// Returns true if the rule was re-added.
func (f *Firewall) EnsureTProxy(ctx context.Context) (bool, error) {
	if config.FileExists(f.paths.TProxyOffFlag) {
		return false, nil
	}
	if !f.chainExists(ctx, "nat", "XRAY") {
		return false, nil
	}
	if f.ruleExists(ctx, "nat", "PREROUTING", "-j", "XRAY") {
		return false, nil
	}
	if err := f.ipt(ctx, "-t", "nat", "-I", "PREROUTING", "1", "-j", "XRAY"); err != nil {
		return false, err
	}
	return true, nil
}

// FlushXrayChain flushes all rules inside the nat XRAY chain (mirrors cmd.cgi stop).
func (f *Firewall) FlushXrayChain(ctx context.Context) error {
	return f.ipt(ctx, "-t", "nat", "-F", "XRAY")
}
