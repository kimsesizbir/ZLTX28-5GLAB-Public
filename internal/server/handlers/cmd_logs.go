package handlers

import (
	"net/http"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
)

const (
	readLogTailLines = 150
	getLogTailLines  = 120
)

// LogService abstracts Xray log reading and truncation.
type LogService interface {
	ReadTail(n int) (string, error)
	ReadTailSanitized(n int) (string, error)
	ClearLogs() error
}

// CmdLogs serves /cmd.cgi?a=read_log|getlog|clearlog.
type CmdLogs struct {
	svc LogService
}

// NewCmdLogs creates a handler for Xray log actions.
func NewCmdLogs(svc LogService) *CmdLogs {
	return &CmdLogs{svc: svc}
}

func (h *CmdLogs) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("a") {
	case "read_log":
		text, err := h.svc.ReadTail(readLogTailLines)
		if err != nil {
			server.WriteText(w, "")
			return
		}
		server.WriteText(w, text)

	case "getlog":
		text, err := h.svc.ReadTailSanitized(getLogTailLines)
		if err != nil {
			text = ""
		}
		server.WriteJSON(w, struct {
			OK  bool   `json:"ok"`
			Log string `json:"log"`
		}{
			OK:  true,
			Log: text,
		})

	case "clearlog":
		if err := h.svc.ClearLogs(); err != nil {
			server.WriteErr(w, "Log temizlenemedi: "+err.Error())
			return
		}
		server.WriteOK(w, "temizlendi")

	default:
		server.WriteErr(w, "Bilinmeyen komut")
	}
}
