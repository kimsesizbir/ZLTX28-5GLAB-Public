package handlers

import (
	"context"
	"net/http"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/telemetry"
)

// InfoCollector abstracts system/device summary collection for /info.cgi.
type InfoCollector interface {
	Collect(ctx context.Context) telemetry.SystemInfo
}

// Info serves /info.cgi.
type Info struct {
	collector InfoCollector
}

// NewInfo returns an /info.cgi handler backed by collector.
func NewInfo(collector InfoCollector) *Info {
	return &Info{collector: collector}
}

func (h *Info) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	server.WriteJSON(w, h.collector.Collect(r.Context()))
}
