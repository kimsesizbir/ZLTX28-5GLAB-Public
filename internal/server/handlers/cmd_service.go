package handlers

import (
	"context"
	"net/http"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/xray"
)

// XrayService abstracts xray/tun/tproxy/autostart lifecycle operations.
type XrayService interface {
	StartAsync(ctx context.Context) (string, error)
	Stop(ctx context.Context) error
	RestartAsync(ctx context.Context) (string, error)
	GetStatus(ctx context.Context) xray.Status
	StartTun(ctx context.Context) error
	StopTun(ctx context.Context) error
	EnableTProxy(ctx context.Context) error
	DisableTProxy(ctx context.Context) error
	EnableAutostart() error
	DisableAutostart() error
}

// CmdService serves /cmd.cgi service control actions (start, stop, restart, status, tun_*, tproxy_*, autostart_*).
type CmdService struct {
	svc XrayService
}

// NewCmdService returns a handler for xray/tun/tproxy/autostart actions.
func NewCmdService(svc XrayService) *CmdService {
	return &CmdService{svc: svc}
}

func (h *CmdService) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	switch r.URL.Query().Get("a") {
	case "start":
		msg, err := h.svc.StartAsync(ctx)
		if err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, msg)

	case "stop":
		if err := h.svc.Stop(ctx); err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, "Xray durduruldu")

	case "restart":
		msg, err := h.svc.RestartAsync(ctx)
		if err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, msg)

	case "status":
		server.WriteJSON(w, h.svc.GetStatus(ctx))

	case "tun_start":
		if err := h.svc.StartTun(ctx); err != nil {
			server.WriteErr(w, "TUN baslamiyor")
			return
		}
		server.WriteOK(w, "TUN acildi (tun0)")

	case "tun_stop":
		if err := h.svc.StopTun(ctx); err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, "TUN kapatildi")

	case "tproxy_on":
		if err := h.svc.EnableTProxy(ctx); err != nil {
			server.WriteErr(w, "TProxy eklenemedi")
			return
		}
		server.WriteOK(w, "TProxy aktif")

	case "tproxy_off":
		if err := h.svc.DisableTProxy(ctx); err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, "TProxy devre disi")

	case "autostart_on":
		if err := h.svc.EnableAutostart(); err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, "Oto baslat acildi")

	case "autostart_off":
		if err := h.svc.DisableAutostart(); err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, "Oto baslat kapatildi")

	default:
		server.WriteErr(w, "Bilinmeyen komut")
	}
}
