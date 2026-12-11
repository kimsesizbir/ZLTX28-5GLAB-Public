package handlers

import (
	"context"
	"errors"
	"net/http"
	"strconv"
	"strings"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/firewall"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
)

// TTLService abstracts firewall TTL operations for thin HTTP handling and testability.
type TTLService interface {
	GetTTLStatus() firewall.TTLStatus
	SetTTL(ctx context.Context, val int) error
	ClearTTL(ctx context.Context) error
}

// TTL serves /ttl.cgi (set, off, status).
type TTL struct {
	svc TTLService
}

// NewTTL returns a /ttl.cgi handler backed by svc.
func NewTTL(svc TTLService) *TTL {
	return &TTL{svc: svc}
}

func (h *TTL) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch q.Get("a") {
	case "set":
		raw := strings.TrimSpace(q.Get("v"))
		v, err := strconv.Atoi(raw)
		if err != nil || v < 1 || v > 255 {
			server.WriteErr(w, "Gecersiz TTL: 1-255")
			return
		}
		if err := h.svc.SetTTL(r.Context(), v); err != nil {
			if errors.Is(err, firewall.ErrInvalidTTL) {
				server.WriteErr(w, "Gecersiz TTL: 1-255")
				return
			}
			server.WriteErr(w, "TTL ayarlanamadi: "+err.Error())
			return
		}
		server.WriteJSON(w, struct {
			OK     bool `json:"ok"`
			TTL    int  `json:"ttl"`
			Active bool `json:"active"`
		}{
			OK:     true,
			TTL:    v,
			Active: true,
		})

	case "off":
		if err := h.svc.ClearTTL(r.Context()); err != nil {
			server.WriteErr(w, "TTL kaldirilamadi: "+err.Error())
			return
		}
		server.WriteJSON(w, struct {
			OK     bool `json:"ok"`
			Active bool `json:"active"`
		}{
			OK:     true,
			Active: false,
		})

	case "status":
		st := h.svc.GetTTLStatus()
		ttlStr := st.Raw
		if !st.Active || ttlStr == "" {
			ttlStr = "off"
		}
		server.WriteJSON(w, struct {
			OK     bool   `json:"ok"`
			Active bool   `json:"active"`
			TTL    string `json:"ttl"`
		}{
			OK:     true,
			Active: st.Active,
			TTL:    ttlStr,
		})

	default:
		server.WriteErr(w, "Bilinmeyen komut")
	}
}
