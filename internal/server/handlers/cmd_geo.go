package handlers

import (
	"context"
	"errors"
	"fmt"
	"net/http"
	"os"
	"strings"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/geo"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
)

// GeoService abstracts geoip.dat and geosite.dat inspection, download, and deletion.
type GeoService interface {
	GetInfo() geo.InfoResult
	Update(ctx context.Context, geoType string) (string, error)
	Delete(geoType string) error
}

// CmdGeo serves /cmd.cgi?a=geoinfo|updgeo|delgeo.
type CmdGeo struct {
	svc GeoService
}

// NewCmdGeo returns a handler for geo database management actions.
func NewCmdGeo(svc GeoService) *CmdGeo {
	return &CmdGeo{svc: svc}
}

func (h *CmdGeo) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	q := r.URL.Query()
	switch q.Get("a") {
	case "geoinfo":
		server.WriteJSON(w, h.svc.GetInfo())

	case "updgeo":
		geoType := strings.ToLower(strings.TrimSpace(q.Get("type")))
		if geoType == "" {
			geoType = "geoip"
		}
		sizeMB, err := h.svc.Update(r.Context(), geoType)
		if err != nil {
			if errors.Is(err, geo.ErrUnknownGeoType) {
				server.WriteErr(w, "Bilinmeyen geo tipi")
				return
			}
			server.WriteErr(w, "Indirme basarisiz")
			return
		}
		server.WriteOK(w, fmt.Sprintf("%s.dat guncellendi (%s MB)", geoType, sizeMB))

	case "delgeo":
		geoType := strings.ToLower(strings.TrimSpace(q.Get("type")))
		if geoType == "" {
			server.WriteErr(w, "Tip belirtin")
			return
		}
		if err := h.svc.Delete(geoType); err != nil {
			switch {
			case errors.Is(err, geo.ErrMissingGeoType):
				server.WriteErr(w, "Tip belirtin")
			case errors.Is(err, geo.ErrUnknownGeoType):
				server.WriteErr(w, "Bilinmeyen geo tipi")
			case errors.Is(err, os.ErrNotExist):
				server.WriteErr(w, fmt.Sprintf("%s.dat bulunamadi", geoType))
			default:
				server.WriteErr(w, "Silme hatasi: "+err.Error())
			}
			return
		}
		server.WriteOK(w, fmt.Sprintf("%s.dat silindi", geoType))

	default:
		server.WriteErr(w, "Bilinmeyen komut")
	}
}
