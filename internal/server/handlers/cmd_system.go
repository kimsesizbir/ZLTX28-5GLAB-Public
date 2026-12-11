package handlers

import (
	"context"
	"log"
	"net/http"
	"strconv"
	"strings"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/diag"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
)

const defaultRebootDelay = 2 * time.Second

// SystemService abstracts network ping, delayed reboot, and system clock sync.
type SystemService interface {
	TCPPing(ctx context.Context, host, port string) diag.PingResult
	Reboot(ctx context.Context) error
	SetSystemTime(ctx context.Context, unixSec int64) error
}

// CmdSystem serves /cmd.cgi?a=tcpping|reboot|time_sync.
type CmdSystem struct {
	svc         SystemService
	rebootDelay time.Duration
}

// NewCmdSystem creates a handler for system actions with the default 2s reboot delay.
func NewCmdSystem(svc SystemService) *CmdSystem {
	return &CmdSystem{
		svc:         svc,
		rebootDelay: defaultRebootDelay,
	}
}

// WithRebootDelay overrides the delayed reboot duration (useful in tests).
func (h *CmdSystem) WithRebootDelay(d time.Duration) *CmdSystem {
	h.rebootDelay = d
	return h
}

func (h *CmdSystem) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch q.Get("a") {
	case "tcpping":
		host := q.Get("host")
		port := q.Get("port")
		server.WriteJSON(w, h.svc.TCPPing(r.Context(), host, port))

	case "reboot":
		server.WriteOK(w, "Modem yeniden basliyor")
		if flusher, ok := w.(http.Flusher); ok {
			flusher.Flush()
		}
		delay := h.rebootDelay
		svc := h.svc
		go func() {
			if delay > 0 {
				time.Sleep(delay)
			}
			ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
			defer cancel()
			if err := svc.Reboot(ctx); err != nil {
				log.Printf("reboot failed: %v", err)
			}
		}()

	case "time_sync":
		rawTS := strings.TrimSpace(q.Get("ts"))
		ts, err := strconv.ParseInt(rawTS, 10, 64)
		if err != nil || ts <= 0 {
			server.WriteErr(w, "ts gerekli")
			return
		}
		if err := h.svc.SetSystemTime(r.Context(), ts); err != nil {
			server.WriteErr(w, "Saat ayarlanamadi: "+err.Error())
			return
		}
		formatted := time.Unix(ts, 0).Format("2006-01-02 15:04:05")
		server.WriteOK(w, "Saat ayarlandi: "+formatted)

	default:
		server.WriteErr(w, "Bilinmeyen komut")
	}
}
