package handlers

import (
	"encoding/json"
	"net/http"
	"strings"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/license"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
)

// License serves /cmd.cgi?a=license_status|license_activate|license_refresh.
// It is the only API surface reachable while unlicensed (see router gate).
type License struct {
	mgr         *license.Manager
	onActivated func()
	onInvalid   func()
}

// NewLicense creates the license handler. onActivated runs after a
// successful activation (wire code starts supervisor/Xray there);
// onInvalid runs when a refresh loses validity.
func NewLicense(mgr *license.Manager, onActivated, onInvalid func()) *License {
	return &License{mgr: mgr, onActivated: onActivated, onInvalid: onInvalid}
}

func (h *License) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("a") {
	case "license_status":
		server.WriteJSON(w, h.mgr.Status())

	case "license_activate":
		key := strings.TrimSpace(r.URL.Query().Get("key"))
		if body, ok := readLimitedBody(w, r, maxJSONBodyBytes); ok && len(body) > 0 {
			var in struct {
				Key string `json:"key"`
			}
			if json.Unmarshal(body, &in) == nil && strings.TrimSpace(in.Key) != "" {
				key = strings.TrimSpace(in.Key)
			}
		}
		if key == "" {
			server.WriteErr(w, "Lisans anahtari girin")
			return
		}
		if err := h.mgr.Activate(r.Context(), key); err != nil {
			server.WriteErr(w, err.Error())
			return
		}
		if h.onActivated != nil {
			h.onActivated()
		}
		server.WriteJSON(w, h.mgr.Status())

	case "license_refresh":
		if err := h.mgr.Refresh(r.Context()); err != nil {
			if h.onInvalid != nil {
				h.onInvalid()
			}
			server.WriteErr(w, err.Error())
			return
		}
		server.WriteJSON(w, h.mgr.Status())

	default:
		server.WriteErr(w, "Bilinmeyen komut")
	}
}
