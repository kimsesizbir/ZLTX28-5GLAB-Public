package xray

import (
	"context"
	"encoding/json"
	"net"
	"os"
	"strings"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
)

const placeholderServerAddress = "__SERVER_ADDRESS__"

type xrayConfigPartial struct {
	Outbounds []struct {
		Tag      string `json:"tag"`
		Protocol string `json:"protocol"`
		Settings struct {
			Vnext []struct {
				Address string `json:"address"`
			} `json:"vnext"`
			Servers []struct {
				Address string `json:"address"`
			} `json:"servers"`
		} `json:"settings"`
	} `json:"outbounds"`
}

// ExtractProxyHost reads configPath (/data/xray/config.json) and returns the first
// valid proxy server address from outbounds[].settings.{vnext,servers}[].address,
// ignoring "" and "__SERVER_ADDRESS__".
func ExtractProxyHost(configPath string) (string, error) {
	data, err := os.ReadFile(configPath)
	if err != nil {
		return "", err
	}
	return ExtractProxyHostFromBytes(data)
}

// ExtractProxyHostFromBytes extracts the first valid proxy server address from raw Xray JSON.
func ExtractProxyHostFromBytes(data []byte) (string, error) {
	var cfg xrayConfigPartial
	if err := json.Unmarshal(data, &cfg); err != nil {
		return "", err
	}
	for _, ob := range cfg.Outbounds {
		proto := strings.ToLower(strings.TrimSpace(ob.Protocol))
		if proto == "freedom" || proto == "blackhole" || proto == "dns" {
			continue
		}
		for _, v := range ob.Settings.Vnext {
			addr := strings.TrimSpace(v.Address)
			if addr != "" && addr != placeholderServerAddress {
				return addr, nil
			}
		}
		for _, s := range ob.Settings.Servers {
			addr := strings.TrimSpace(s.Address)
			if addr != "" && addr != placeholderServerAddress {
				return addr, nil
			}
		}
	}
	return "", nil
}

// PinProxyHost reads the active proxy host from config.json, strips stale /etc/hosts entries
// for that host, resolves its IP, appends "<ip> <host>" to /etc/hosts, and writes the IP to
// /tmp/xray_out_ip (mirroring start.sh lines 30-46 to prevent Go resolver loops).
func (m *Manager) PinProxyHost(ctx context.Context) (proxyHost string, proxyIP string, err error) {
	proxyHost, err = ExtractProxyHost(m.paths.XrayConfigJSON)
	if err != nil || proxyHost == "" {
		return "", "", err
	}

	// If config already uses a literal IP address, no /etc/hosts pinning is needed,
	// but we still record /tmp/xray_out_ip so XRAYOUT bypasses the proxy server IP.
	if ip := net.ParseIP(proxyHost); ip != nil {
		proxyIP = ip.String()
		_ = config.AtomicWriteString(m.paths.XrayOutIPFile, proxyIP+"\n", 0o644)
		return proxyHost, proxyIP, nil
	}

	// Remove any stale /etc/hosts mapping before resolving so DNS returns a fresh IP.
	cleaned, hasHosts := cleanEtcHosts(m.paths.EtcHosts, proxyHost)
	if hasHosts {
		_ = writeHostsFile(m.paths.EtcHosts, cleaned)
	}

	resolvedIP, resErr := m.resolveProxyHost(ctx, proxyHost)
	if resErr != nil || resolvedIP == "" {
		return proxyHost, "", resErr
	}
	proxyIP = resolvedIP

	_ = config.AtomicWriteString(m.paths.XrayOutIPFile, proxyIP+"\n", 0o644)

	var updated strings.Builder
	if hasHosts && cleaned != "" {
		updated.WriteString(cleaned)
		if !strings.HasSuffix(cleaned, "\n") {
			updated.WriteByte('\n')
		}
	}
	updated.WriteString(proxyIP)
	updated.WriteByte(' ')
	updated.WriteString(proxyHost)
	updated.WriteByte('\n')
	if err := writeHostsFile(m.paths.EtcHosts, updated.String()); err != nil {
		return proxyHost, proxyIP, err
	}
	return proxyHost, proxyIP, nil
}

func (m *Manager) resolveProxyHost(ctx context.Context, host string) (string, error) {
	if m.ResolveHost != nil {
		return m.ResolveHost(ctx, host)
	}
	rctx, cancel := context.WithTimeout(ctx, 5*time.Second)
	defer cancel()
	addrs, err := net.DefaultResolver.LookupHost(rctx, host)
	if err != nil || len(addrs) == 0 {
		return "", err
	}
	for _, a := range addrs {
		if ip := net.ParseIP(a); ip != nil && ip.To4() != nil {
			return a, nil
		}
	}
	return addrs[0], nil
}

func cleanEtcHosts(path, host string) (string, bool) {
	data, err := os.ReadFile(path)
	if err != nil {
		return "", false
	}
	lines := strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	kept := make([]string, 0, len(lines))
	for i, ln := range lines {
		// Preserve absence of extra trailing empty element from final newline.
		if i == len(lines)-1 && ln == "" {
			continue
		}
		trimmed := strings.TrimSpace(ln)
		if trimmed != "" && !strings.HasPrefix(trimmed, "#") {
			fields := strings.Fields(trimmed)
			if len(fields) >= 2 && fields[len(fields)-1] == host {
				continue
			}
		}
		kept = append(kept, ln)
	}
	if len(kept) == 0 {
		return "", true
	}
	return strings.Join(kept, "\n") + "\n", true
}

func writeHostsFile(path, content string) error {
	// Write directly if atomic rename across mount/overlay fails, otherwise use atomic write.
	if err := config.AtomicWriteString(path, content, 0o644); err != nil {
		return os.WriteFile(path, []byte(content), 0o644)
	}
	return nil
}
