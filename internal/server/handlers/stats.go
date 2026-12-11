package handlers

import (
	"net/http"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/telemetry"
)

// StatsCollector abstracts live system and modem telemetry sampling.
type StatsCollector interface {
	Collect() telemetry.StatsSnapshot
}

// Stats serves /stats.cgi.
type Stats struct {
	collector StatsCollector
}

// NewStats returns a /stats.cgi handler backed by collector.
func NewStats(collector StatsCollector) *Stats {
	return &Stats{collector: collector}
}

func (h *Stats) ServeHTTP(w http.ResponseWriter, _ *http.Request) {
	server.WriteJSON(w, h.collector.Collect())
}
