package server

import (
	"net/http"
	"path"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/auth"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/license"
)

// Routes holds the HTTP handlers for each legacy endpoint and /cmd.cgi feature group.
type Routes struct {
	// AuthFile optionally enables HTTP Basic auth (see internal/auth).
	// Empty or pointing at a missing file means auth is disabled.
	AuthFile   string
	// License, when non-nil, gates every route until online verification
	// succeeds. LicensePage is served at /license while unlicensed;
	// CmdLicense handles license_status|license_activate|license_refresh.
	License     *license.Manager
	LicensePage http.Handler
	CmdLicense  http.Handler
	Stats       http.Handler
	Info       http.Handler
	TTL        http.Handler
	Band       http.Handler
	CmdService http.Handler
	CmdConfig  http.Handler
	CmdLogs    http.Handler
	CmdGeo     http.Handler
	CmdSystem  http.Handler
	Static     http.Handler
}

// NewRouter builds the HTTP router preserving exact legacy CGI endpoint paths and /cmd.cgi dispatch.
// When Routes.AuthFile enables Basic auth, every route (including static
// config/profiles JSON) requires valid credentials; CORS preflight passes.
func NewRouter(r Routes) http.Handler {
	var handler http.Handler = http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		p := path.Clean("/" + req.URL.Path)

		switch p {
		case "/stats.cgi":
			serveAPI(w, req, r.Stats)
		case "/info.cgi":
			serveAPI(w, req, r.Info)
		case "/ttl.cgi":
			serveAPI(w, req, r.TTL)
		case "/band.cgi":
			serveAPI(w, req, r.Band)
		case "/cmd.cgi":
			serveAPI(w, req, http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
				dispatchCmd(w, req, r)
			}))
		default:
			if r.Static != nil {
				r.Static.ServeHTTP(w, req)
				return
			}
			http.NotFound(w, req)
		}
	})

	if r.License != nil {
		handler = licenseGate(handler, r)
	}

	if r.AuthFile == "" {
		return handler
	}
	store := auth.NewStore(r.AuthFile)
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodOptions {
			handler.ServeHTTP(w, req)
			return
		}
		if store.Enabled() {
			user, pass, ok := req.BasicAuth()
			if !ok || !store.Check(user, pass) {
				w.Header().Set("WWW-Authenticate", `Basic realm="x28panel"`)
				http.Error(w, "Unauthorized", http.StatusUnauthorized)
				return
			}
		}
		handler.ServeHTTP(w, req)
	})
}

func serveAPI(w http.ResponseWriter, req *http.Request, h http.Handler) {
	SetAPIHeaders(w)
	if req.Method == http.MethodOptions {
		w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
		w.Header().Set("Access-Control-Allow-Headers", "Content-Type")
		w.WriteHeader(http.StatusNoContent)
		return
	}
	if h == nil {
		WriteErr(w, "Servis hazir degil")
		return
	}
	h.ServeHTTP(w, req)
}

func dispatchCmd(w http.ResponseWriter, req *http.Request, r Routes) {
	action := req.URL.Query().Get("a")
	var target http.Handler

	switch action {
	case "start", "stop", "restart", "status",
		"tun_start", "tun_stop",
		"tproxy_on", "tproxy_off",
		"autostart_on", "autostart_off":
		target = r.CmdService
	case "save_profiles", "save_config", "save_html":
		target = r.CmdConfig
	case "read_log", "getlog", "clearlog":
		target = r.CmdLogs
	case "geoinfo", "updgeo", "delgeo":
		target = r.CmdGeo
	case "tcpping", "reboot", "time_sync":
		target = r.CmdSystem
	case "license_status", "license_activate", "license_refresh":
		target = r.CmdLicense
	default:
		WriteErr(w, "Bilinmeyen komut")
		return
	}

	if target == nil {
		WriteErr(w, "Servis hazir degil")
		return
	}
	target.ServeHTTP(w, req)
}

// licenseGate blocks every route while the license is unverified.
// Only the license page, license status/activate/refresh actions and
// CORS preflight pass; "/" redirects to the gate page.
func licenseGate(next http.Handler, r Routes) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, req *http.Request) {
		if req.Method == http.MethodOptions || r.License.Valid() {
			next.ServeHTTP(w, req)
			return
		}
		p := path.Clean("/" + req.URL.Path)
		switch {
		case p == "/license":
			if r.LicensePage != nil {
				r.LicensePage.ServeHTTP(w, req)
				return
			}
			http.NotFound(w, req)
		case p == "/":
			http.Redirect(w, req, "/license", http.StatusFound)
		case p == "/cmd.cgi" && r.CmdLicense != nil && isLicenseAction(req.URL.Query().Get("a")):
			r.CmdLicense.ServeHTTP(w, req)
		default:
			WriteJSONStatus(w, http.StatusForbidden, statusMsg{OK: false, Msg: "Lisans dogrulanmadi"})
		}
	})
}

func isLicenseAction(a string) bool {
	switch a {
	case "license_status", "license_activate", "license_refresh":
		return true
	}
	return false
}
