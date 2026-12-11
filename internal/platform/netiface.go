package platform

import (
	"bufio"
	"context"
	"fmt"
	"net"
	"os"
	"strconv"
	"strings"
	"time"
)

// GetIPv4CIDR returns the first IPv4 address in CIDR notation (e.g. "192.168.70.1/24")
// assigned to iface, matching `ip -4 addr show <iface> | awk '/inet /{print $2; exit}'`.
func GetIPv4CIDR(iface string) (string, error) {
	ifi, err := net.InterfaceByName(iface)
	if err != nil {
		return "", err
	}
	addrs, err := ifi.Addrs()
	if err != nil {
		return "", err
	}
	for _, addr := range addrs {
		ipNet, ok := addr.(*net.IPNet)
		if !ok || ipNet.IP == nil {
			continue
		}
		if ip4 := ipNet.IP.To4(); ip4 != nil {
			ones, _ := ipNet.Mask.Size()
			return fmt.Sprintf("%s/%d", ip4.String(), ones), nil
		}
	}
	return "", fmt.Errorf("platform: no IPv4 address on interface %s", iface)
}

// InterfaceExists returns true if a network interface with the given name exists.
func InterfaceExists(iface string) bool {
	if iface == "" {
		return false
	}
	_, err := net.InterfaceByName(iface)
	return err == nil
}

// ParseHasDefaultRoute parses Linux /proc/net/route content and returns true if
// an active (RTF_UP=0x1) default route (Destination == 00000000) is present.
func ParseHasDefaultRoute(procNetRoute string) bool {
	sc := bufio.NewScanner(strings.NewReader(procNetRoute))
	first := true
	for sc.Scan() {
		if first {
			first = false
			continue
		}
		f := strings.Fields(sc.Text())
		if len(f) < 4 {
			continue
		}
		if f[1] != "00000000" {
			continue
		}
		flags, err := strconv.ParseUint(f[3], 16, 32)
		if err != nil {
			continue
		}
		// RTF_UP = 0x1
		if flags&0x1 != 0 {
			return true
		}
	}
	return false
}

// ParseIPRouteHasDefault parses `ip route` output and returns true if any line starts with "default".
func ParseIPRouteHasDefault(output string) bool {
	sc := bufio.NewScanner(strings.NewReader(output))
	for sc.Scan() {
		if strings.HasPrefix(strings.TrimSpace(sc.Text()), "default") {
			return true
		}
	}
	return false
}

// HasDefaultRoute checks /proc/net/route first and falls back to `ip route` via runner if provided.
func HasDefaultRoute(ctx context.Context, runner CmdRunner) bool {
	if b, err := os.ReadFile("/proc/net/route"); err == nil {
		return ParseHasDefaultRoute(string(b))
	}
	if runner != nil {
		if out, err := runner.Output(ctx, "ip", "route"); err == nil {
			return ParseIPRouteHasDefault(string(out))
		}
	}
	return false
}

// WaitDefaultRoute polls until a default route appears, timeout expires, or ctx is canceled.
func WaitDefaultRoute(ctx context.Context, runner CmdRunner, timeout time.Duration) bool {
	return waitDefaultRouteWithCheck(ctx, timeout, time.Second, func(c context.Context) bool {
		return HasDefaultRoute(c, runner)
	})
}

func waitDefaultRouteWithCheck(ctx context.Context, timeout, interval time.Duration, check func(context.Context) bool) bool {
	if check(ctx) {
		return true
	}
	if timeout <= 0 {
		return false
	}
	if interval <= 0 {
		interval = time.Second
	}
	deadline := time.NewTimer(timeout)
	defer deadline.Stop()
	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return false
		case <-deadline.C:
			return check(ctx)
		case <-ticker.C:
			if check(ctx) {
				return true
			}
		}
	}
}
