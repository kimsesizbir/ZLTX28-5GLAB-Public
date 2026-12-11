package diag

import (
	"context"
	"net"
	"strings"
	"testing"
	"time"
)

func TestTCPPing_Success(t *testing.T) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	defer ln.Close()

	go func() {
		for {
			c, err := ln.Accept()
			if err != nil {
				return
			}
			_ = c.Close()
		}
	}()

	host, port, err := net.SplitHostPort(ln.Addr().String())
	if err != nil {
		t.Fatalf("split: %v", err)
	}

	res := TCPPing(context.Background(), host, port)
	if !res.OK {
		t.Fatalf("expected OK=true, got %+v", res)
	}
	if res.MS <= 0 {
		t.Fatalf("expected MS > 0, got %d", res.MS)
	}
	if res.Msg != "" {
		t.Fatalf("expected empty msg on success, got %q", res.Msg)
	}

	// Test host:port embedded syntax
	res2 := TCPPing(context.Background(), ln.Addr().String(), "")
	if !res2.OK || res2.MS <= 0 {
		t.Fatalf("expected host:port success, got %+v", res2)
	}
}

func TestTCPPing_Validation(t *testing.T) {
	tests := []struct {
		name string
		host string
		port string
		want string
	}{
		{"empty host", "", "443", "Host belirtin"},
		{"whitespace host", "   ", "443", "Host belirtin"},
		{"bad chars", "1.1.1.1;rm -rf /", "443", "Host belirtin"},
		{"invalid port non-num", "127.0.0.1", "abc", "Gecersiz port"},
		{"invalid port range 0", "127.0.0.1", "0", "Gecersiz port"},
		{"invalid port range high", "127.0.0.1", "70000", "Gecersiz port"},
	}

	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			res := TCPPing(context.Background(), tc.host, tc.port)
			if res.OK {
				t.Fatalf("expected OK=false, got %+v", res)
			}
			if res.MS != -1 {
				t.Fatalf("expected MS=-1, got %d", res.MS)
			}
			if res.Msg != tc.want {
				t.Fatalf("expected Msg=%q, got %q", tc.want, res.Msg)
			}
		})
	}
}

func TestTCPPing_DefaultPortAndUnreachable(t *testing.T) {
	// Bind and immediately close to get an unused port on localhost.
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		t.Fatalf("listen: %v", err)
	}
	addr := ln.Addr().String()
	_ = ln.Close()

	host, port, _ := net.SplitHostPort(addr)
	res := TCPPingWithOptions(context.Background(), host, port, 1, 300*time.Millisecond)
	if res.OK || res.MS != -1 || !strings.HasPrefix(res.Msg, "Baglanamadi:") || len(res.Msg) <= len("Baglanamadi:") {
		t.Fatalf("expected failure with dial error detail, got %+v", res)
	}

	// Hostname (not just IP literal) must resolve+dial in a single attempt.
	resH := TCPPingWithOptions(context.Background(), "localhost", port, 1, 300*time.Millisecond)
	if resH.OK || resH.MS != -1 {
		t.Fatalf("expected closed-port hostname failure, got %+v", resH)
	}

	h, p, errMsg := parseAndValidateHostPort("example.com", "")
	if errMsg != "" || h != "example.com" || p != "443" {
		t.Fatalf("expected default port 443, got h=%q p=%q err=%q", h, p, errMsg)
	}
}
