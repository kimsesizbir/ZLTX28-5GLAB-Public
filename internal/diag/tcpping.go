package diag

import (
	"context"
	"net"
	"strconv"
	"strings"
	"time"
)

const (
	defaultPort     = "443"
	defaultAttempts = 2
	// Per-attempt budget covering DNS resolution + TCP handshake together.
	// A separate short DNS pre-resolve (2s) made profile ping fail spuriously
	// whenever DNS via TUN took longer than the pre-resolve timeout.
	defaultTimeout = 4 * time.Second
)

// PingResult holds the JSON-compatible result of a TCP handshake measurement.
type PingResult struct {
	OK  bool   `json:"ok"`
	MS  int    `json:"ms"`
	Msg string `json:"msg,omitempty"`
}

// TCPPing measures TCP handshake latency to host:port (DNS resolution included
// in each attempt's timeout) using 2 attempts, returning the best latency in ms.
// On Linux the dial socket carries fwmark 0xff, which the XRAYOUT chain returns
// unmarked, so the measurement is a direct handshake to the target instead of a
// ~1ms local accept via tun0/hev-socks5-tunnel.
func TCPPing(ctx context.Context, host, port string) PingResult {
	return TCPPingWithOptions(ctx, host, port, defaultAttempts, defaultTimeout)
}

// TCPPingWithOptions performs TCP handshake latency measurement with custom attempts and timeout.
func TCPPingWithOptions(ctx context.Context, host, port string, attempts int, timeout time.Duration) PingResult {
	if ctx == nil {
		ctx = context.Background()
	}
	if attempts <= 0 {
		attempts = defaultAttempts
	}
	if timeout <= 0 {
		timeout = defaultTimeout
	}

	cleanHost, cleanPort, errMsg := parseAndValidateHostPort(host, port)
	if errMsg != "" {
		return PingResult{OK: false, MS: -1, Msg: errMsg}
	}

	targetAddr := net.JoinHostPort(cleanHost, cleanPort)
	dialer := &net.Dialer{Timeout: timeout, Control: bypassDialControl}

	best := -1
	var lastErr error
	for i := 0; i < attempts; i++ {
		if ctx.Err() != nil {
			break
		}
		attemptCtx, cancel := context.WithTimeout(ctx, timeout)
		start := time.Now()
		conn, err := dialer.DialContext(attemptCtx, "tcp", targetAddr)
		elapsed := time.Since(start)
		cancel()

		if err != nil {
			lastErr = err
			continue
		}
		_ = conn.Close()

		ms := int(elapsed.Milliseconds())
		if ms < 1 {
			ms = 1
		}
		if best < 0 || ms < best {
			best = ms
		}
	}

	if best > 0 {
		return PingResult{OK: true, MS: best}
	}
	if lastErr != nil {
		return PingResult{OK: false, MS: -1, Msg: "Baglanamadi: " + lastErr.Error()}
	}
	return PingResult{OK: false, MS: -1, Msg: "Baglanamadi"}
}

func parseAndValidateHostPort(rawHost, rawPort string) (string, string, string) {
	host := strings.TrimSpace(rawHost)
	port := strings.TrimSpace(rawPort)

	if host == "" {
		return "", "", "Host belirtin"
	}

	// Support host:port or [ipv6]:port embedded inside host (matches cmd.cgi).
	if strings.HasPrefix(host, "[") {
		if h, p, err := net.SplitHostPort(host); err == nil {
			host = h
			if p != "" {
				port = p
			}
		} else {
			host = strings.Trim(host, "[]")
		}
	} else if strings.Count(host, ":") == 1 {
		if h, p, err := net.SplitHostPort(host); err == nil {
			host = h
			if p != "" {
				port = p
			}
		}
	}

	if host == "" || !isValidHost(host) {
		return "", "", "Host belirtin"
	}

	if port == "" {
		port = defaultPort
	}
	pNum, err := strconv.Atoi(port)
	if err != nil || pNum < 1 || pNum > 65535 {
		return "", "", "Gecersiz port"
	}

	return host, strconv.Itoa(pNum), ""
}

func isValidHost(host string) bool {
	if len(host) == 0 || len(host) > 253 {
		return false
	}
	if ip := net.ParseIP(host); ip != nil {
		return true
	}
	for i := 0; i < len(host); i++ {
		c := host[i]
		if (c >= 'a' && c <= 'z') || (c >= 'A' && c <= 'Z') || (c >= '0' && c <= '9') || c == '.' || c == '-' {
			continue
		}
		return false
	}
	if strings.HasPrefix(host, ".") || strings.HasPrefix(host, "-") || strings.HasSuffix(host, "-") {
		return false
	}
	return true
}

