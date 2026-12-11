package handlers

import (
	"context"
	"net/http"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/modem"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
)

// ModemService abstracts ZLT X28 band lock, network mode, operator, and cell lock operations.
type ModemService interface {
	GetStatus(ctx context.Context) (modem.Status, error)
	SetLTE(ctx context.Context, bands string) (string, error)
	SetNR(ctx context.Context, nrType, bands string) (string, error)
	ResetAllBands(ctx context.Context) (string, error)
	SetMode(ctx context.Context, mode string) (string, error)
	ScanNetworks(ctx context.Context) (modem.ScanResult, error)
	RegisterOperator(ctx context.Context, mccMnc string) (string, error)
	AutoOperator(ctx context.Context) (string, error)
	LockCell(ctx context.Context, pci, earfcn string) (string, error)
	UnlockCell(ctx context.Context) (string, error)
}

// Band serves /band.cgi (all 10 legacy actions).
type Band struct {
	svc ModemService
}

// NewBand returns a /band.cgi handler backed by svc.
func NewBand(svc ModemService) *Band {
	return &Band{svc: svc}
}

func (h *Band) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	ctx := r.Context()
	q := r.URL.Query()
	action := q.Get("a")

	switch action {
	case "status":
		st, err := h.svc.GetStatus(ctx)
		if err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteJSON(w, st)

	case "set_lte":
		msg, err := h.svc.SetLTE(ctx, q.Get("bands"))
		if err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, msg)

	case "set_nr":
		msg, err := h.svc.SetNR(ctx, q.Get("type"), q.Get("bands"))
		if err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, msg)

	case "reset":
		msg, err := h.svc.ResetAllBands(ctx)
		if err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, msg)

	case "set_mode":
		msg, err := h.svc.SetMode(ctx, q.Get("mode"))
		if err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, msg)

	case "scan":
		res, err := h.svc.ScanNetworks(ctx)
		if err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteJSON(w, res)

	case "register":
		msg, err := h.svc.RegisterOperator(ctx, q.Get("mcc_mnc"))
		if err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, msg)

	case "auto_op":
		msg, err := h.svc.AutoOperator(ctx)
		if err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, msg)

	case "lock_cell":
		msg, err := h.svc.LockCell(ctx, q.Get("pci"), q.Get("earfcn"))
		if err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, msg)

	case "unlock_cell":
		msg, err := h.svc.UnlockCell(ctx)
		if err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteOK(w, msg)

	default:
		server.WriteErr(w, "Bilinmeyen action: "+action)
	}
}
