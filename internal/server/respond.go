package server

import (
	"encoding/json"
	"net/http"
)

type statusMsg struct {
	OK  bool   `json:"ok"`
	Msg string `json:"msg,omitempty"`
}

// SetAPIHeaders applies standard CORS and no-cache headers for panel API endpoints.
func SetAPIHeaders(w http.ResponseWriter) {
	h := w.Header()
	h.Set("Access-Control-Allow-Origin", "*")
	h.Set("Cache-Control", "no-cache")
}

// WriteJSON encodes v as JSON with HTTP 200 and standard API headers.
func WriteJSON(w http.ResponseWriter, v any) {
	WriteJSONStatus(w, http.StatusOK, v)
}

// WriteJSONStatus encodes v as JSON with the given HTTP status and standard API headers.
func WriteJSONStatus(w http.ResponseWriter, status int, v any) {
	SetAPIHeaders(w)
	w.Header().Set("Content-Type", "application/json; charset=utf-8")
	b, err := json.Marshal(v)
	if err != nil {
		w.WriteHeader(http.StatusInternalServerError)
		_, _ = w.Write([]byte(`{"ok":false,"msg":"json encode error"}`))
		return
	}
	w.WriteHeader(status)
	_, _ = w.Write(b)
}

// WriteOK writes a standard legacy-compatible success JSON response: {"ok":true,"msg":"..."}.
func WriteOK(w http.ResponseWriter, msg string) {
	WriteJSON(w, statusMsg{OK: true, Msg: msg})
}

// WriteErr writes a standard legacy-compatible error JSON response: {"ok":false,"msg":"..."}.
// Legacy CGI scripts return HTTP 200 with ok=false so browser clients parse d.msg consistently.
func WriteErr(w http.ResponseWriter, msg string) {
	WriteJSON(w, statusMsg{OK: false, Msg: msg})
}

// WriteText writes a plain text response with standard API headers.
func WriteText(w http.ResponseWriter, text string) {
	SetAPIHeaders(w)
	w.Header().Set("Content-Type", "text/plain; charset=utf-8")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write([]byte(text))
}
