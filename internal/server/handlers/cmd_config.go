package handlers

import (
	"bytes"
	"encoding/json"
	"errors"
	"io"
	"net/http"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/profiles"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
)

const (
	maxJSONBodyBytes = 4 << 20 // 4 MiB
	maxHTMLBodyBytes = 8 << 20 // 8 MiB
)

// CmdConfig serves /cmd.cgi?a=save_profiles|save_config|save_html.
type CmdConfig struct {
	paths    config.Paths
	profiles *profiles.Store
}

// NewCmdConfig creates a handler for config/profile/HTML persistence actions.
func NewCmdConfig(paths config.Paths) *CmdConfig {
	return &CmdConfig{paths: paths, profiles: profiles.NewStore(paths.ProfilesJSON)}
}

func (h *CmdConfig) ServeHTTP(w http.ResponseWriter, r *http.Request) {
	switch r.URL.Query().Get("a") {
	case "save_profiles":
		body, ok := readLimitedBody(w, r, maxJSONBodyBytes)
		if !ok {
			return
		}
		if len(bytes.TrimSpace(body)) == 0 || !json.Valid(body) {
			server.WriteErr(w, "Gecersiz JSON")
			return
		}
		if err := h.profiles.Save(body); err != nil {
			if errors.Is(err, profiles.ErrInvalidJSON) {
				server.WriteErr(w, "Gecersiz JSON")
				return
			}
			server.WriteErr(w, "Profiller kaydedilemedi: "+err.Error())
			return
		}
		server.WriteOK(w, "Profiller kaydedildi")

	case "save_config":
		body, ok := readLimitedBody(w, r, maxJSONBodyBytes)
		if !ok {
			return
		}
		if len(bytes.TrimSpace(body)) == 0 || !json.Valid(body) {
			server.WriteErr(w, "Gecersiz JSON")
			return
		}
		if err := config.AtomicFileWrite(h.paths.XrayConfigJSON, body, 0o644); err != nil {
			server.WriteErr(w, "Config kaydedilemedi: "+err.Error())
			return
		}
		if err := config.AtomicFileWrite(h.paths.WWWConfigJSON, body, 0o644); err != nil {
			server.WriteErr(w, "WWW config kaydedilemedi: "+err.Error())
			return
		}
		server.WriteOK(w, "Config kaydedildi")

	case "save_html":
		body, ok := readLimitedBody(w, r, maxHTMLBodyBytes)
		if !ok {
			return
		}
		if len(bytes.TrimSpace(body)) == 0 {
			server.WriteErr(w, "Bos icerik")
			return
		}
		if config.FileExists(h.paths.IndexHTML) {
			_ = config.BackupFile(h.paths.IndexHTML, h.paths.IndexHTMLBak)
		}
		if err := config.AtomicFileWrite(h.paths.IndexHTML, body, 0o644); err != nil {
			server.WriteErr(w, "Panel guncellenemedi: "+err.Error())
			return
		}
		server.WriteOK(w, "Panel guncellendi")

	default:
		server.WriteErr(w, "Bilinmeyen komut")
	}
}

func readLimitedBody(w http.ResponseWriter, r *http.Request, limit int64) ([]byte, bool) {
	if r.Body == nil {
		server.WriteErr(w, "Bos istek")
		return nil, false
	}
	defer r.Body.Close()
	data, err := io.ReadAll(io.LimitReader(r.Body, limit+1))
	if err != nil {
		server.WriteErr(w, "Istek okunamadi: "+err.Error())
		return nil, false
	}
	if int64(len(data)) > limit {
		server.WriteErr(w, "Icerik cok buyuk")
		return nil, false
	}
	return data, true
}
