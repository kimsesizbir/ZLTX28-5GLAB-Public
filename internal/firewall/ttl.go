package firewall

import (
	"bufio"
	"context"
	"errors"
	"os"
	"strconv"
	"strings"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
)

// ErrInvalidTTL is returned when a TTL value is outside the valid 1..255 range.
var ErrInvalidTTL = errors.New("Gecersiz TTL: 1-255")

// TTLStatus represents the current persisted TTL/HL override state.
type TTLStatus struct {
	Active bool
	Value  int
	Raw    string
}

// GetTTLStatus reads /data/xray/ttl_value and returns the current TTL status
// (mirrors ttl.cgi ?a=status).
func (f *Firewall) GetTTLStatus() TTLStatus {
	b, err := os.ReadFile(f.paths.TTLValueFile)
	if err != nil {
		return TTLStatus{Active: false, Value: 0, Raw: "off"}
	}
	raw := strings.TrimSpace(string(b))
	if raw == "" {
		return TTLStatus{Active: false, Value: 0, Raw: "off"}
	}
	v, _ := strconv.Atoi(raw)
	return TTLStatus{
		Active: true,
		Value:  v,
		Raw:    raw,
	}
}

// SetTTL validates val in [1, 255], clears any prior TTL/HL mangle rules, installs
// IPv4 TTL and IPv6 HL POSTROUTING rules on WAN (ccmni1), and persists /data/xray/ttl_value
// atomically (replaces ttl.cgi ?a=set).
func (f *Firewall) SetTTL(ctx context.Context, val int) error {
	if val < 1 || val > 255 {
		return ErrInvalidTTL
	}
	f.clearTTLRules(ctx)
	vStr := strconv.Itoa(val)
	if err := f.ipt(ctx, "-t", "mangle", "-A", "POSTROUTING", "-o", f.wanIface, "-j", "TTL", "--ttl-set", vStr); err != nil {
		return err
	}
	_ = f.ip6(ctx, "-t", "mangle", "-A", "POSTROUTING", "-o", f.wanIface, "-j", "HL", "--hl-set", vStr)
	return config.AtomicWriteString(f.paths.TTLValueFile, vStr+"\n", 0o644)
}

// ClearTTL removes /data/xray/ttl_value and deletes all IPv4 TTL and IPv6 HL rules
// from mangle POSTROUTING (replaces ttl.cgi ?a=off).
func (f *Firewall) ClearTTL(ctx context.Context) error {
	if err := config.RemoveFile(f.paths.TTLValueFile); err != nil {
		return err
	}
	f.clearTTLRules(ctx)
	return nil
}

// EnsureTTL enforces the persisted TTL/HL value if /data/xray/ttl_value exists and is valid,
// without duplicating existing rules (replaces ttl.sh, invoked by start & 10s watchdog).
func (f *Firewall) EnsureTTL(ctx context.Context) error {
	st := f.GetTTLStatus()
	if !st.Active || st.Value < 1 || st.Value > 255 {
		return nil
	}
	vStr := strconv.Itoa(st.Value)
	if !f.ruleExists(ctx, "mangle", "POSTROUTING", "-o", f.wanIface, "-j", "TTL", "--ttl-set", vStr) {
		if err := f.ipt(ctx, "-t", "mangle", "-A", "POSTROUTING", "-o", f.wanIface, "-j", "TTL", "--ttl-set", vStr); err != nil {
			return err
		}
	}
	if !f.ruleExistsIP6(ctx, "mangle", "POSTROUTING", "-o", f.wanIface, "-j", "HL", "--hl-set", vStr) {
		_ = f.ip6(ctx, "-t", "mangle", "-A", "POSTROUTING", "-o", f.wanIface, "-j", "HL", "--hl-set", vStr)
	}
	return nil
}

func (f *Firewall) clearTTLRules(ctx context.Context) {
	if out, err := f.iptOut(ctx, "-t", "mangle", "-S", "POSTROUTING"); err == nil {
		for _, delArgs := range extractDeleteRules(string(out), "-j TTL") {
			args := append([]string{"-t", "mangle"}, delArgs...)
			_ = f.ipt(ctx, args...)
		}
	}
	if out, err := f.ip6Out(ctx, "-t", "mangle", "-S", "POSTROUTING"); err == nil {
		for _, delArgs := range extractDeleteRules(string(out), "-j HL") {
			args := append([]string{"-t", "mangle"}, delArgs...)
			_ = f.ip6(ctx, args...)
		}
	}
}

// extractDeleteRules parses `iptables -S POSTROUTING` output, finds rules matching target,
// and converts leading "-A" to "-D" arguments safely without shell eval.
func extractDeleteRules(rulesOutput, targetMatch string) [][]string {
	var result [][]string
	sc := bufio.NewScanner(strings.NewReader(rulesOutput))
	for sc.Scan() {
		ln := strings.TrimSpace(sc.Text())
		if !strings.HasPrefix(ln, "-A ") || !strings.Contains(ln, targetMatch) {
			continue
		}
		fields := strings.Fields(ln)
		if len(fields) < 2 {
			continue
		}
		fields[0] = "-D"
		result = append(result, fields)
	}
	return result
}
