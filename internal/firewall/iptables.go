package firewall

import (
	"context"
	"strings"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

const (
	DefaultWaitSeconds   = "5"
	DefaultTProxyPort    = "12345"
	DefaultLocalBypassIP = "192.168.70.1"
	DefaultBypassMark    = "0xff"
	DefaultSecondaryMark = "5"
	DefaultTunMark       = "100"
	DefaultTunTable      = "100"
	DefaultDNSTarget     = "1.1.1.1:53"

	maxDeleteIterations = 32
)

// PrivateCIDRsTCP matches the exact bypass CIDR list in start.sh for nat XRAY.
var PrivateCIDRsTCP = []string{
	"0.0.0.0/8",
	"10.0.0.0/8",
	"127.0.0.0/8",
	"169.254.0.0/16",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"224.0.0.0/4",
	"240.0.0.0/4",
	"255.255.255.255",
}

// PrivateCIDRsMangle matches the exact bypass CIDR list in start.sh for mangle UDPTUN and XRAYOUT.
var PrivateCIDRsMangle = []string{
	"0.0.0.0/8",
	"10.0.0.0/8",
	"127.0.0.0/8",
	"169.254.0.0/16",
	"172.16.0.0/12",
	"192.168.0.0/16",
	"224.0.0.0/4",
	"240.0.0.0/4",
}

// PrivateCIDRsDNS matches the exact bypass CIDR list in start.sh for nat XRAYDNS.
var PrivateCIDRsDNS = []string{
	"127.0.0.0/8",
	"10.0.0.0/8",
	"172.16.0.0/12",
	"192.168.0.0/16",
}

// Firewall manages iptables, ip6tables, and policy-routing rules on the ZLT X28 5G CPE.
type Firewall struct {
	runner   platform.CmdRunner
	paths    config.Paths
	iptBin   string
	ip6Bin   string
	ipBin    string
	lanIface string
	wanIface string
	tunIface string
	waitSec  string
}

// New constructs a Firewall using the given CmdRunner and Paths.
// Nil runner defaults to platform.NewOSRunner(); empty path fields fall back to config.DefaultPaths().
func New(runner platform.CmdRunner, paths config.Paths) *Firewall {
	if runner == nil {
		runner = platform.NewOSRunner()
	}
	def := config.DefaultPaths()
	if paths.IPTablesBin == "" {
		paths.IPTablesBin = def.IPTablesBin
	}
	if paths.IP6TablesBin == "" {
		paths.IP6TablesBin = def.IP6TablesBin
	}
	if paths.IPBin == "" {
		paths.IPBin = def.IPBin
	}
	if paths.LANIface == "" {
		paths.LANIface = def.LANIface
	}
	if paths.WANIface == "" {
		paths.WANIface = def.WANIface
	}
	if paths.TUNIface == "" {
		paths.TUNIface = def.TUNIface
	}
	if paths.TProxyOffFlag == "" {
		paths.TProxyOffFlag = def.TProxyOffFlag
	}
	if paths.TTLValueFile == "" {
		paths.TTLValueFile = def.TTLValueFile
	}
	return &Firewall{
		runner:   runner,
		paths:    paths,
		iptBin:   paths.IPTablesBin,
		ip6Bin:   paths.IP6TablesBin,
		ipBin:    paths.IPBin,
		lanIface: paths.LANIface,
		wanIface: paths.WANIface,
		tunIface: paths.TUNIface,
		waitSec:  DefaultWaitSeconds,
	}
}

func (f *Firewall) ipt(ctx context.Context, args ...string) error {
	full := make([]string, 0, len(args)+2)
	full = append(full, "-w", f.waitSec)
	full = append(full, args...)
	return f.runner.Run(ctx, f.iptBin, full...)
}

func (f *Firewall) iptOut(ctx context.Context, args ...string) ([]byte, error) {
	full := make([]string, 0, len(args)+2)
	full = append(full, "-w", f.waitSec)
	full = append(full, args...)
	return f.runner.Output(ctx, f.iptBin, full...)
}

func (f *Firewall) ip6(ctx context.Context, args ...string) error {
	full := make([]string, 0, len(args)+2)
	full = append(full, "-w", f.waitSec)
	full = append(full, args...)
	return f.runner.Run(ctx, f.ip6Bin, full...)
}

func (f *Firewall) ip6Out(ctx context.Context, args ...string) ([]byte, error) {
	full := make([]string, 0, len(args)+2)
	full = append(full, "-w", f.waitSec)
	full = append(full, args...)
	return f.runner.Output(ctx, f.ip6Bin, full...)
}

func (f *Firewall) ipCmd(ctx context.Context, args ...string) error {
	return f.runner.Run(ctx, f.ipBin, args...)
}

func (f *Firewall) deleteRuleLoop(ctx context.Context, table string, ruleArgs ...string) {
	args := make([]string, 0, len(ruleArgs)+3)
	args = append(args, "-t", table, "-D")
	args = append(args, ruleArgs...)
	for i := 0; i < maxDeleteIterations; i++ {
		if err := f.ipt(ctx, args...); err != nil {
			break
		}
	}
}

func (f *Firewall) chainExists(ctx context.Context, table, chain string) bool {
	return f.ipt(ctx, "-t", table, "-S", chain) == nil
}

func (f *Firewall) ruleExists(ctx context.Context, table string, ruleArgs ...string) bool {
	args := make([]string, 0, len(ruleArgs)+3)
	args = append(args, "-t", table, "-C")
	args = append(args, ruleArgs...)
	return f.ipt(ctx, args...) == nil
}

func (f *Firewall) ruleExistsIP6(ctx context.Context, table string, ruleArgs ...string) bool {
	args := make([]string, 0, len(ruleArgs)+3)
	args = append(args, "-t", table, "-C")
	args = append(args, ruleArgs...)
	return f.ip6(ctx, args...) == nil
}

func (f *Firewall) recreateChain(ctx context.Context, table, chain string) error {
	if err := f.ipt(ctx, "-t", table, "-N", chain); err != nil {
		// Chain already exists, possibly still referenced by a jump rule
		// (PREROUTING/OUTPUT -j CHAIN), so it cannot be deleted (-X fails
		// with "Too many links"). Flush and reuse it instead of aborting
		// and leaving the referenced chain empty.
		return f.ipt(ctx, "-t", table, "-F", chain)
	}
	return nil
}

// ClearAllXrayRules removes all PREROUTING/OUTPUT jump rules for XRAY, UDPTUN,
// XRAYOUT, and XRAYDNS, mirroring cmd.cgi's clear_xray_rules().
func (f *Firewall) ClearAllXrayRules(ctx context.Context) {
	f.deleteRuleLoop(ctx, "nat", "PREROUTING", "-j", "XRAY")
	f.deleteRuleLoop(ctx, "mangle", "PREROUTING", "-i", f.lanIface, "-p", "udp", "-j", "UDPTUN")
	f.deleteRuleLoop(ctx, "mangle", "OUTPUT", "-j", "XRAYOUT")
	f.deleteRuleLoop(ctx, "nat", "OUTPUT", "-j", "XRAYDNS")
}

func trimSpaces(s string) string {
	return strings.TrimSpace(s)
}
