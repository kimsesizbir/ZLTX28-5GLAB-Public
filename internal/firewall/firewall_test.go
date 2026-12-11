package firewall

import (
	"context"
	"errors"
	"path/filepath"
	"strings"
	"testing"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

type mockRunner struct {
	calls   []string
	runFn   func(cmd string) error
	outFn   func(cmd string) ([]byte, error)
}

func (m *mockRunner) key(name string, args ...string) string {
	return strings.Join(append([]string{name}, args...), " ")
}

func (m *mockRunner) Run(_ context.Context, name string, args ...string) error {
	k := m.key(name, args...)
	m.calls = append(m.calls, k)
	if m.runFn != nil {
		return m.runFn(k)
	}
	return nil
}

func (m *mockRunner) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	k := m.key(name, args...)
	m.calls = append(m.calls, k)
	if m.outFn != nil {
		return m.outFn(k)
	}
	return nil, nil
}

func (m *mockRunner) CombinedOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return m.Output(ctx, name, args...)
}

func (m *mockRunner) RunWithInput(ctx context.Context, _ []byte, _ []string, _ bool, name string, args ...string) ([]byte, error) {
	return m.Output(ctx, name, args...)
}

func (m *mockRunner) StartDetached(_ string, _ []string, _ platform.StartOptions) (int, error) {
	return 100, nil
}

func hasCall(calls []string, substr string) bool {
	for _, c := range calls {
		if strings.Contains(c, substr) {
			return true
		}
	}
	return false
}

func testPaths(t *testing.T) config.Paths {
	t.Helper()
	dir := t.TempDir()
	p := config.DefaultPaths()
	p.TProxyOffFlag = filepath.Join(dir, "tproxy_off")
	p.TTLValueFile = filepath.Join(dir, "ttl_value")
	return p
}

func TestSetupXrayChainAndTProxy(t *testing.T) {
	ctx := context.Background()
	paths := testPaths(t)

	prHasXray := false
	mr := &mockRunner{
		runFn: func(cmd string) error {
			if strings.Contains(cmd, "-D PREROUTING -j XRAY") {
				if prHasXray {
					prHasXray = false
					return nil
				}
				return errors.New("not found")
			}
			if strings.Contains(cmd, "-C PREROUTING -j XRAY") {
				if prHasXray {
					return nil
				}
				return errors.New("not found")
			}
			if strings.Contains(cmd, "-I PREROUTING 1 -j XRAY") {
				prHasXray = true
				return nil
			}
			return nil
		},
		outFn: func(cmd string) ([]byte, error) {
			if strings.Contains(cmd, "-t nat -S PREROUTING") {
				if prHasXray {
					return []byte("-P PREROUTING ACCEPT\n-A PREROUTING -j XRAY\n"), nil
				}
				return []byte("-P PREROUTING ACCEPT\n"), nil
			}
			return nil, nil
		},
	}

	fw := New(mr, paths)
	if err := fw.SetupXrayChain(ctx); err != nil {
		t.Fatalf("SetupXrayChain: %v", err)
	}
	wantRules := []string{
		"/usr/sbin/iptables -w 5 -t nat -N XRAY",
		"-t nat -A XRAY -d 192.168.70.1 -p tcp --dport 443 -j RETURN",
		"-t nat -A XRAY -d 192.168.0.0/16 -j RETURN",
		"-t nat -A XRAY -d 255.255.255.255 -j RETURN",
		"-t nat -A XRAY -m mark --mark 0xff -j RETURN",
		"-t nat -A XRAY -p tcp -j REDIRECT --to-ports 12345",
	}
	for _, r := range wantRules {
		if !hasCall(mr.calls, r) {
			t.Fatalf("missing expected iptables rule %q in calls:\n%s", r, strings.Join(mr.calls, "\n"))
		}
	}

	if err := fw.AttachTProxy(ctx); err != nil {
		t.Fatalf("AttachTProxy: %v", err)
	}
	if !fw.IsTProxyActive(ctx) {
		t.Fatalf("expected TProxy active after AttachTProxy")
	}

	// DisableTProxy removes rule and creates tproxy_off flag
	if err := fw.DisableTProxy(ctx); err != nil {
		t.Fatalf("DisableTProxy: %v", err)
	}
	if fw.IsTProxyActive(ctx) {
		t.Fatalf("expected TProxy inactive after DisableTProxy")
	}
	if !config.FileExists(paths.TProxyOffFlag) {
		t.Fatalf("expected tproxy_off flag file created")
	}

	// EnsureTProxy must respect tproxy_off flag
	readded, err := fw.EnsureTProxy(ctx)
	if err != nil || readded {
		t.Fatalf("EnsureTProxy with tproxy_off: readded=%v err=%v", readded, err)
	}

	// EnableTProxy removes tproxy_off and activates rule
	if err := fw.EnableTProxy(ctx); err != nil {
		t.Fatalf("EnableTProxy: %v", err)
	}
	if config.FileExists(paths.TProxyOffFlag) {
		t.Fatalf("tproxy_off flag should be removed")
	}
	if !fw.IsTProxyActive(ctx) {
		t.Fatalf("expected TProxy active after EnableTProxy")
	}
}

func TestSetupUDPTunAndRouterOut(t *testing.T) {
	ctx := context.Background()
	paths := testPaths(t)

	mr := &mockRunner{
		runFn: func(cmd string) error {
			// Delete loops exit on first non-existence
			if strings.Contains(cmd, " -D ") || strings.Contains(cmd, "rule del") {
				return errors.New("done")
			}
			return nil
		},
	}

	fw := New(mr, paths)
	if err := fw.SetupUDPTun(ctx); err != nil {
		t.Fatalf("SetupUDPTun: %v", err)
	}
	for _, want := range []string{
		"ip link set tun0 up",
		"-t mangle -A UDPTUN -m mark --mark 5 -j RETURN",
		"-t mangle -A UDPTUN -m mark --mark 0xff -j RETURN",
		"-t mangle -A UDPTUN -p udp -j MARK --set-mark 100",
		"-t mangle -A PREROUTING -i br0 -p udp -j UDPTUN",
		"ip rule add fwmark 100 lookup 100 pref 100",
		"ip route add default dev tun0 table 100",
	} {
		if !hasCall(mr.calls, want) {
			t.Fatalf("UDPTun missing %q", want)
		}
	}

	mr.calls = nil
	if err := fw.SetupRouterOut(ctx, "203.0.113.10"); err != nil {
		t.Fatalf("SetupRouterOut: %v", err)
	}
	for _, want := range []string{
		"-t mangle -A XRAYOUT -m mark --mark 5 -j RETURN",
		"-t mangle -A XRAYOUT -d 203.0.113.10 -j RETURN",
		"-t mangle -A XRAYOUT -p icmp -j RETURN",
		"-t mangle -A XRAYOUT -j MARK --set-mark 100",
		"-t mangle -I OUTPUT 1 -j XRAYOUT",
		"-t nat -A XRAYDNS -d 192.168.0.0/16 -j RETURN",
		"-t nat -A XRAYDNS -p udp --dport 53 -j DNAT --to-destination 1.1.1.1:53",
		"-t nat -A XRAYDNS -p tcp --dport 53 -j DNAT --to-destination 1.1.1.1:53",
		"-t nat -I OUTPUT 1 -j XRAYDNS",
	} {
		if !hasCall(mr.calls, want) {
			t.Fatalf("RouterOut missing %q", want)
		}
	}

	mr.calls = nil
	if err := fw.RestoreTable100Route(ctx); err != nil {
		t.Fatalf("RestoreTable100Route: %v", err)
	}
	if !hasCall(mr.calls, "ip route replace default dev tun0 table 100") {
		t.Fatalf("expected table 100 replace")
	}
}

func TestTTLManagementParity(t *testing.T) {
	ctx := context.Background()
	paths := testPaths(t)

	v4Has65 := false
	v6Has65 := false
	mr := &mockRunner{
		runFn: func(cmd string) error {
			if strings.Contains(cmd, "iptables -w 5 -t mangle -C POSTROUTING -o ccmni1 -j TTL --ttl-set 65") {
				if v4Has65 {
					return nil
				}
				return errors.New("missing")
			}
			if strings.Contains(cmd, "ip6tables -w 5 -t mangle -C POSTROUTING -o ccmni1 -j HL --hl-set 65") {
				if v6Has65 {
					return nil
				}
				return errors.New("missing")
			}
			if strings.Contains(cmd, "-j TTL --ttl-set 65") && strings.Contains(cmd, " -A ") {
				v4Has65 = true
			}
			if strings.Contains(cmd, "-j HL --hl-set 65") && strings.Contains(cmd, " -A ") {
				v6Has65 = true
			}
			return nil
		},
		outFn: func(cmd string) ([]byte, error) {
			if strings.Contains(cmd, "iptables -w 5 -t mangle -S POSTROUTING") {
				return []byte("-P POSTROUTING ACCEPT\n-A POSTROUTING -o ccmni1 -j TTL --ttl-set 64\n"), nil
			}
			if strings.Contains(cmd, "ip6tables -w 5 -t mangle -S POSTROUTING") {
				return []byte("-P POSTROUTING ACCEPT\n-A POSTROUTING -o ccmni1 -j HL --hl-set 64\n"), nil
			}
			return nil, nil
		},
	}

	fw := New(mr, paths)

	// Default status when file absent
	st := fw.GetTTLStatus()
	if st.Active || st.Raw != "off" {
		t.Fatalf("initial TTL status = %+v", st)
	}

	// Out-of-range validation
	if err := fw.SetTTL(ctx, 0); !errors.Is(err, ErrInvalidTTL) {
		t.Fatalf("SetTTL(0) err = %v, want ErrInvalidTTL", err)
	}
	if err := fw.SetTTL(ctx, 256); !errors.Is(err, ErrInvalidTTL) {
		t.Fatalf("SetTTL(256) err = %v, want ErrInvalidTTL", err)
	}

	// SetTTL(65) clears prior 64 rules, adds 65 for v4+v6, writes file
	if err := fw.SetTTL(ctx, 65); err != nil {
		t.Fatalf("SetTTL(65): %v", err)
	}
	for _, want := range []string{
		"/usr/sbin/iptables -w 5 -t mangle -D POSTROUTING -o ccmni1 -j TTL --ttl-set 64",
		"/usr/sbin/ip6tables -w 5 -t mangle -D POSTROUTING -o ccmni1 -j HL --hl-set 64",
		"/usr/sbin/iptables -w 5 -t mangle -A POSTROUTING -o ccmni1 -j TTL --ttl-set 65",
		"/usr/sbin/ip6tables -w 5 -t mangle -A POSTROUTING -o ccmni1 -j HL --hl-set 65",
	} {
		if !hasCall(mr.calls, want) {
			t.Fatalf("SetTTL missing %q in:\n%s", want, strings.Join(mr.calls, "\n"))
		}
	}

	st = fw.GetTTLStatus()
	if !st.Active || st.Value != 65 || st.Raw != "65" {
		t.Fatalf("TTL status after SetTTL(65) = %+v", st)
	}

	// EnsureTTL when rules exist should NOT add duplicates
	mr.calls = nil
	if err := fw.EnsureTTL(ctx); err != nil {
		t.Fatalf("EnsureTTL (existing): %v", err)
	}
	if hasCall(mr.calls, " -A ") {
		t.Fatalf("EnsureTTL should not re-add existing rules: %v", mr.calls)
	}

	// EnsureTTL when rules vanished should re-add them
	v4Has65, v6Has65 = false, false
	mr.calls = nil
	if err := fw.EnsureTTL(ctx); err != nil {
		t.Fatalf("EnsureTTL (missing): %v", err)
	}
	if !hasCall(mr.calls, "-A POSTROUTING -o ccmni1 -j TTL --ttl-set 65") ||
		!hasCall(mr.calls, "-A POSTROUTING -o ccmni1 -j HL --hl-set 65") {
		t.Fatalf("EnsureTTL did not restore rules: %v", mr.calls)
	}

	// ClearTTL removes file and deletes rules
	if err := fw.ClearTTL(ctx); err != nil {
		t.Fatalf("ClearTTL: %v", err)
	}
	st = fw.GetTTLStatus()
	if st.Active || st.Raw != "off" {
		t.Fatalf("TTL status after ClearTTL = %+v", st)
	}
}

// TestSetupXrayChainWhenChainStillReferenced reproduces the watchdog-retry bug:
// when a chain is still referenced by a PREROUTING jump, iptables -X/-N fail
// ("Too many links" / "Chain already exists"), and recreateChain must fall back
// to flushing and reusing the existing chain instead of aborting with empty rules.
func TestSetupXrayChainWhenChainStillReferenced(t *testing.T) {
	ctx := context.Background()
	paths := testPaths(t)

	mr := &mockRunner{
		runFn: func(cmd string) error {
			if strings.Contains(cmd, "-t nat -N XRAY") {
				return errors.New("Chain already exists")
			}
			return nil
		},
	}

	fw := New(mr, paths)
	if err := fw.SetupXrayChain(ctx); err != nil {
		t.Fatalf("SetupXrayChain with referenced chain: %v", err)
	}
	if !hasCall(mr.calls, "-t nat -F XRAY") {
		t.Fatalf("expected existing XRAY chain to be flushed, calls:\n%s", strings.Join(mr.calls, "\n"))
	}
	if !hasCall(mr.calls, "-t nat -A XRAY -p tcp -j REDIRECT --to-ports 12345") {
		t.Fatalf("expected REDIRECT rule to be re-added, calls:\n%s", strings.Join(mr.calls, "\n"))
	}
}
