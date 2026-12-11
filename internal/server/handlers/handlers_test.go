package handlers_test

import (
	"bytes"
	"compress/gzip"
	"context"
	"encoding/json"
	"errors"
	"io"
	"net/http"
	"net/http/httptest"
	"os"
	"path/filepath"
	"strings"
	"sync/atomic"
	"testing"
	"testing/fstest"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/diag"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/firewall"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/geo"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/modem"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server/handlers"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/telemetry"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/xray"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/web"
)

// ---- Stubs & Mocks ----

type stubStats struct {
	snap telemetry.StatsSnapshot
}

func (s stubStats) Collect() telemetry.StatsSnapshot { return s.snap }

type stubInfo struct {
	info telemetry.SystemInfo
}

func (s stubInfo) Collect(_ context.Context) telemetry.SystemInfo { return s.info }

type stubTTL struct {
	status   firewall.TTLStatus
	setVal   int
	setErr   error
	clearErr error
	cleared  bool
}

func (s *stubTTL) GetTTLStatus() firewall.TTLStatus { return s.status }
func (s *stubTTL) SetTTL(_ context.Context, val int) error {
	if s.setErr != nil {
		return s.setErr
	}
	s.setVal = val
	s.status = firewall.TTLStatus{Active: true, Value: val}
	return nil
}
func (s *stubTTL) ClearTTL(_ context.Context) error {
	if s.clearErr != nil {
		return s.clearErr
	}
	s.cleared = true
	s.status = firewall.TTLStatus{Active: false, Raw: "off"}
	return nil
}

type stubModem struct {
	status      modem.Status
	statusErr   error
	scanRes     modem.ScanResult
	err         error
	lastAction  string
	lastArg1    string
	lastArg2    string
}

func (m *stubModem) GetStatus(_ context.Context) (modem.Status, error) {
	m.lastAction = "status"
	return m.status, m.statusErr
}
func (m *stubModem) SetLTE(_ context.Context, bands string) (string, error) {
	m.lastAction, m.lastArg1 = "set_lte", bands
	if m.err != nil {
		return "", m.err
	}
	return "LTE bantlar kilitledi: " + bands, nil
}
func (m *stubModem) SetNR(_ context.Context, nrType, bands string) (string, error) {
	m.lastAction, m.lastArg1, m.lastArg2 = "set_nr", nrType, bands
	if m.err != nil {
		return "", m.err
	}
	return "5G " + nrType + " bantlar kilitledi: " + bands, nil
}
func (m *stubModem) ResetAllBands(_ context.Context) (string, error) {
	m.lastAction = "reset"
	if m.err != nil {
		return "", m.err
	}
	return "Tum bant kilitleri kaldirildi", nil
}
func (m *stubModem) SetMode(_ context.Context, mode string) (string, error) {
	m.lastAction, m.lastArg1 = "set_mode", mode
	if m.err != nil {
		return "", m.err
	}
	return "Ag modu ayarlandi: " + mode, nil
}
func (m *stubModem) ScanNetworks(_ context.Context) (modem.ScanResult, error) {
	m.lastAction = "scan"
	return m.scanRes, m.err
}
func (m *stubModem) RegisterOperator(_ context.Context, mccMnc string) (string, error) {
	m.lastAction, m.lastArg1 = "register", mccMnc
	if m.err != nil {
		return "", m.err
	}
	return "Ag secildi: " + mccMnc, nil
}
func (m *stubModem) AutoOperator(_ context.Context) (string, error) {
	m.lastAction = "auto_op"
	if m.err != nil {
		return "", m.err
	}
	return "Sebeke secimi otomatik", nil
}
func (m *stubModem) LockCell(_ context.Context, pci, earfcn string) (string, error) {
	m.lastAction, m.lastArg1, m.lastArg2 = "lock_cell", pci, earfcn
	if m.err != nil {
		return "", m.err
	}
	return "Hucre kilitledi: PCI=" + pci + " EARFCN=" + earfcn, nil
}
func (m *stubModem) UnlockCell(_ context.Context) (string, error) {
	m.lastAction = "unlock_cell"
	if m.err != nil {
		return "", m.err
	}
	return "Hucre kilidi kaldirildi", nil
}

type stubXray struct {
	status       xray.Status
	startMsg     string
	restartMsg   string
	err          error
	tunErr       error
	tproxyErr    error
	called       []string
	rawLog       string
	sanitizedLog string
	lastTailN    int
	clearedLogs  bool
}

func (x *stubXray) StartAsync(_ context.Context) (string, error) {
	x.called = append(x.called, "start")
	return x.startMsg, x.err
}
func (x *stubXray) Stop(_ context.Context) error {
	x.called = append(x.called, "stop")
	return x.err
}
func (x *stubXray) RestartAsync(_ context.Context) (string, error) {
	x.called = append(x.called, "restart")
	return x.restartMsg, x.err
}
func (x *stubXray) GetStatus(_ context.Context) xray.Status {
	x.called = append(x.called, "status")
	return x.status
}
func (x *stubXray) StartTun(_ context.Context) error {
	x.called = append(x.called, "tun_start")
	return x.tunErr
}
func (x *stubXray) StopTun(_ context.Context) error {
	x.called = append(x.called, "tun_stop")
	return x.err
}
func (x *stubXray) EnableTProxy(_ context.Context) error {
	x.called = append(x.called, "tproxy_on")
	return x.tproxyErr
}
func (x *stubXray) DisableTProxy(_ context.Context) error {
	x.called = append(x.called, "tproxy_off")
	return x.err
}
func (x *stubXray) EnableAutostart() error {
	x.called = append(x.called, "autostart_on")
	return x.err
}
func (x *stubXray) DisableAutostart() error {
	x.called = append(x.called, "autostart_off")
	return x.err
}
func (x *stubXray) ReadTail(n int) (string, error) {
	x.lastTailN = n
	return x.rawLog, x.err
}
func (x *stubXray) ReadTailSanitized(n int) (string, error) {
	x.lastTailN = n
	return x.sanitizedLog, x.err
}
func (x *stubXray) ClearLogs() error {
	x.clearedLogs = true
	return x.err
}

type stubGeo struct {
	info      geo.InfoResult
	sizeMB    string
	updateErr error
	deleteErr error
	lastType  string
}

func (g *stubGeo) GetInfo() geo.InfoResult { return g.info }
func (g *stubGeo) Update(_ context.Context, geoType string) (string, error) {
	g.lastType = geoType
	return g.sizeMB, g.updateErr
}
func (g *stubGeo) Delete(geoType string) error {
	g.lastType = geoType
	return g.deleteErr
}

type stubSystem struct {
	pingRes     diag.PingResult
	lastHost    string
	lastPort    string
	rebootCalls atomic.Int32
	rebootCh    chan struct{}
	lastTS      int64
	timeErr     error
}

func (s *stubSystem) TCPPing(_ context.Context, host, port string) diag.PingResult {
	s.lastHost, s.lastPort = host, port
	return s.pingRes
}
func (s *stubSystem) Reboot(_ context.Context) error {
	s.rebootCalls.Add(1)
	if s.rebootCh != nil {
		select {
		case s.rebootCh <- struct{}{}:
		default:
		}
	}
	return nil
}
func (s *stubSystem) SetSystemTime(_ context.Context, unixSec int64) error {
	s.lastTS = unixSec
	return s.timeErr
}

// ---- Test Harness ----

type testEnv struct {
	router http.Handler
	paths  config.Paths
	ttl    *stubTTL
	modem  *stubModem
	xray   *stubXray
	geo    *stubGeo
	sys    *stubSystem
}

func newTestEnv(t *testing.T) *testEnv {
	t.Helper()
	tmp := t.TempDir()
	docRoot := filepath.Join(tmp, "www")
	xrayDir := filepath.Join(tmp, "xray")
	if err := os.MkdirAll(docRoot, 0o755); err != nil {
		t.Fatal(err)
	}
	if err := os.MkdirAll(xrayDir, 0o755); err != nil {
		t.Fatal(err)
	}

	paths := config.DefaultPaths().WithDocRoot(docRoot)
	paths.XrayDir = xrayDir
	paths.XrayConfigJSON = filepath.Join(xrayDir, "config.json")

	// Seed static files for static handler and backup tests.
	_ = os.WriteFile(paths.IndexHTML, []byte("<html>original</html>"), 0o644)
	_ = os.WriteFile(paths.WWWConfigJSON, []byte(`{"inbounds":[]}`), 0o644)
	_ = os.WriteFile(paths.ProfilesJSON, []byte(`[{"name":"p1"}]`), 0o644)

	ttl := &stubTTL{status: firewall.TTLStatus{Active: true, Value: 65, Raw: "65"}}
	mdm := &stubModem{
		status: modem.Status{
			OK:      true,
			NetType: "5G-NSA",
			ActBand: "B3",
			NRBand:  "n78",
			LTEPCI:  "123",
			NetSel:  "auto_select",
		},
		scanRes: modem.ScanResult{
			OK: true,
			Networks: []modem.Network{
				{Name: "Turkcell", MCCMNC: "28601", RAT: "5G"},
			},
		},
	}
	xr := &stubXray{
		status:       xray.Status{OK: true, Xray: true, Tun: true, TProxy: true, Autostart: true},
		startMsg:     "Xray baslatildi",
		restartMsg:   "Xray yeniden baslatildi",
		rawLog:       "line1\nline2\n",
		sanitizedLog: "line1\nline2\n",
	}
	gm := &stubGeo{
		info: geo.InfoResult{
			OK:      true,
			GeoIP:   geo.FileInfo{Exists: true, Size: 16475153, Date: "2026-04-01"},
			GeoSite: geo.FileInfo{Exists: false, Size: 0, Date: "-"},
		},
		sizeMB: "15.7",
	}
	sys := &stubSystem{
		pingRes:  diag.PingResult{OK: true, MS: 28},
		rebootCh: make(chan struct{}, 1),
	}

	stats := stubStats{snap: telemetry.StatsSnapshot{
		Temp:     47,
		MemTotal: 1024,
		MemUsed:  320,
		Uptime:   3600,
		CPUPct:   12,
		DLBps:    500000,
		ULBps:    100000,
		SignalMetrics: telemetry.SignalMetrics{
			Operator: "Turkcell",
			NetType:  "5G-NSA",
			RSRP:     -85,
			SINR:     21,
			RSRQ:     -9,
			PLMN:     "28601",
			MCC:      "286",
			MNC:      "01",
		},
	}}
	info := stubInfo{info: telemetry.SystemInfo{
		Device:    "ZLT X28 5G",
		Kernel:    "4.14.180",
		Arch:      "aarch64",
		Uptime:    "1s 0dk",
		Temp:      47,
		LANIP:     "192.168.70.1/24",
		WANIP:     "10.0.0.2/32",
		Tun:       "Aktif",
		XrayVer:   "26.2.6",
		Autostart: true,
	}}

	router := server.NewRouter(server.Routes{
		Stats:      handlers.NewStats(stats),
		Info:       handlers.NewInfo(info),
		TTL:        handlers.NewTTL(ttl),
		Band:       handlers.NewBand(mdm),
		CmdService: handlers.NewCmdService(xr),
		CmdConfig:  handlers.NewCmdConfig(paths),
		CmdLogs:    handlers.NewCmdLogs(xr),
		CmdGeo:     handlers.NewCmdGeo(gm),
		CmdSystem:  handlers.NewCmdSystem(sys).WithRebootDelay(25 * time.Millisecond),
		Static:     handlers.NewStatic(docRoot),
	})

	return &testEnv{
		router: router,
		paths:  paths,
		ttl:    ttl,
		modem:  mdm,
		xray:   xr,
		geo:    gm,
		sys:    sys,
	}
}

func doReq(t *testing.T, h http.Handler, method, target, body string) *httptest.ResponseRecorder {
	t.Helper()
	var rBody io.Reader
	if body != "" {
		rBody = strings.NewReader(body)
	}
	req := httptest.NewRequest(method, target, rBody)
	rec := httptest.NewRecorder()
	h.ServeHTTP(rec, req)
	return rec
}

func assertAPIHeaders(t *testing.T, rec *httptest.ResponseRecorder) {
	t.Helper()
	if got := rec.Header().Get("Access-Control-Allow-Origin"); got != "*" {
		t.Errorf("CORS header = %q, want *", got)
	}
	if got := rec.Header().Get("Cache-Control"); got != "no-cache" {
		t.Errorf("Cache-Control = %q, want no-cache", got)
	}
}

func decodeMap(t *testing.T, rec *httptest.ResponseRecorder) map[string]any {
	t.Helper()
	var m map[string]any
	if err := json.Unmarshal(rec.Body.Bytes(), &m); err != nil {
		t.Fatalf("invalid JSON %q: %v", rec.Body.String(), err)
	}
	return m
}

// ---- Endpoint Tests ----

func TestStatsAndInfoEndpoints(t *testing.T) {
	env := newTestEnv(t)

	rec := doReq(t, env.router, http.MethodGet, "/stats.cgi?_=123", "")
	assertAPIHeaders(t, rec)
	m := decodeMap(t, rec)
	if m["operator"] != "Turkcell" || m["temp"] != float64(47) || m["dl_bps"] != float64(500000) {
		t.Fatalf("unexpected stats payload: %v", m)
	}

	rec = doReq(t, env.router, http.MethodGet, "/info.cgi?t=999", "")
	assertAPIHeaders(t, rec)
	m = decodeMap(t, rec)
	if m["device"] != "ZLT X28 5G" || m["tun"] != "Aktif" || m["xray_ver"] != "26.2.6" {
		t.Fatalf("unexpected info payload: %v", m)
	}

	// OPTIONS preflight
	rec = doReq(t, env.router, http.MethodOptions, "/stats.cgi", "")
	if rec.Code != http.StatusNoContent {
		t.Fatalf("OPTIONS status = %d, want 204", rec.Code)
	}
	assertAPIHeaders(t, rec)
}

func TestTTLEndpoint(t *testing.T) {
	env := newTestEnv(t)

	// status (active)
	rec := doReq(t, env.router, http.MethodGet, "/ttl.cgi?a=status", "")
	assertAPIHeaders(t, rec)
	m := decodeMap(t, rec)
	if m["ok"] != true || m["active"] != true || m["ttl"] != "65" {
		t.Fatalf("unexpected ttl status: %v", m)
	}

	// set valid
	rec = doReq(t, env.router, http.MethodGet, "/ttl.cgi?a=set&v=64", "")
	m = decodeMap(t, rec)
	if m["ok"] != true || m["active"] != true || m["ttl"] != float64(64) || env.ttl.setVal != 64 {
		t.Fatalf("unexpected ttl set: %v", m)
	}

	// set invalid
	for _, q := range []string{"/ttl.cgi?a=set&v=0", "/ttl.cgi?a=set&v=256", "/ttl.cgi?a=set&v=abc"} {
		rec = doReq(t, env.router, http.MethodGet, q, "")
		m = decodeMap(t, rec)
		if m["ok"] != false || m["msg"] != "Gecersiz TTL: 1-255" {
			t.Fatalf("query %s: unexpected response %v", q, m)
		}
	}

	// off
	rec = doReq(t, env.router, http.MethodGet, "/ttl.cgi?a=off", "")
	m = decodeMap(t, rec)
	if m["ok"] != true || m["active"] != false || !env.ttl.cleared {
		t.Fatalf("unexpected ttl off: %v", m)
	}

	// status after off
	rec = doReq(t, env.router, http.MethodGet, "/ttl.cgi?a=status", "")
	m = decodeMap(t, rec)
	if m["ok"] != true || m["active"] != false || m["ttl"] != "off" {
		t.Fatalf("unexpected ttl off status: %v", m)
	}

	// unknown action
	rec = doReq(t, env.router, http.MethodGet, "/ttl.cgi?a=nope", "")
	m = decodeMap(t, rec)
	if m["ok"] != false || m["msg"] != "Bilinmeyen komut" {
		t.Fatalf("unexpected unknown ttl response: %v", m)
	}
}

func TestBandEndpointAllActions(t *testing.T) {
	env := newTestEnv(t)

	// status
	rec := doReq(t, env.router, http.MethodGet, "/band.cgi?a=status", "")
	assertAPIHeaders(t, rec)
	m := decodeMap(t, rec)
	if m["ok"] != true || m["act_band"] != "B3" || m["nr_band"] != "n78" || m["net_sel"] != "auto_select" {
		t.Fatalf("unexpected band status: %v", m)
	}

	// scan
	rec = doReq(t, env.router, http.MethodGet, "/band.cgi?a=scan", "")
	m = decodeMap(t, rec)
	if m["ok"] != true {
		t.Fatalf("unexpected band scan: %v", m)
	}
	nets, _ := m["networks"].([]any)
	if len(nets) != 1 {
		t.Fatalf("expected 1 scanned network, got %v", m["networks"])
	}

	// All mutating actions
	cases := []struct {
		url        string
		wantAction string
		wantArg1   string
		wantArg2   string
	}{
		{"/band.cgi?a=set_lte&bands=1,3,7", "set_lte", "1,3,7", ""},
		{"/band.cgi?a=set_nr&type=NSA&bands=78", "set_nr", "NSA", "78"},
		{"/band.cgi?a=reset", "reset", "", ""},
		{"/band.cgi?a=set_mode&mode=WL_AND_NSA", "set_mode", "WL_AND_NSA", ""},
		{"/band.cgi?a=register&mcc_mnc=28601&rat=5G", "register", "28601", ""},
		{"/band.cgi?a=auto_op", "auto_op", "", ""},
		{"/band.cgi?a=lock_cell&pci=123&earfcn=1850", "lock_cell", "123", "1850"},
		{"/band.cgi?a=unlock_cell", "unlock_cell", "", ""},
	}
	for _, tc := range cases {
		env.modem.lastArg1, env.modem.lastArg2 = "", ""
		rec = doReq(t, env.router, http.MethodGet, tc.url, "")
		m = decodeMap(t, rec)
		if m["ok"] != true {
			t.Fatalf("%s failed: %v", tc.url, m)
		}
		if env.modem.lastAction != tc.wantAction || env.modem.lastArg1 != tc.wantArg1 || env.modem.lastArg2 != tc.wantArg2 {
			t.Fatalf("%s called (%s,%s,%s), want (%s,%s,%s)",
				tc.url, env.modem.lastAction, env.modem.lastArg1, env.modem.lastArg2,
				tc.wantAction, tc.wantArg1, tc.wantArg2)
		}
	}

	// Cooldown error passthrough
	env.modem.err = &modem.CooldownError{Remaining: 14}
	rec = doReq(t, env.router, http.MethodGet, "/band.cgi?a=reset", "")
	m = decodeMap(t, rec)
	if m["ok"] != false || m["msg"] != "Modem yeniden baglaniyor, 14 sn sonra tekrar deneyin" {
		t.Fatalf("unexpected cooldown error: %v", m)
	}
	env.modem.err = nil

	// Unknown action
	rec = doReq(t, env.router, http.MethodGet, "/band.cgi?a=bogus", "")
	m = decodeMap(t, rec)
	if m["ok"] != false || m["msg"] != "Bilinmeyen action: bogus" {
		t.Fatalf("unexpected unknown band action: %v", m)
	}
}

func TestCmdServiceActions(t *testing.T) {
	env := newTestEnv(t)

	// status
	rec := doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=status", "")
	assertAPIHeaders(t, rec)
	m := decodeMap(t, rec)
	if m["ok"] != true || m["xray"] != true || m["tun"] != true || m["tproxy"] != true || m["autostart"] != true {
		t.Fatalf("unexpected status: %v", m)
	}

	actions := []struct {
		action  string
		wantMsg string
	}{
		{"start", "Xray baslatildi"},
		{"stop", "Xray durduruldu"},
		{"restart", "Xray yeniden baslatildi"},
		{"tun_start", "TUN acildi (tun0)"},
		{"tun_stop", "TUN kapatildi"},
		{"tproxy_on", "TProxy aktif"},
		{"tproxy_off", "TProxy devre disi"},
		{"autostart_on", "Oto baslat acildi"},
		{"autostart_off", "Oto baslat kapatildi"},
	}
	for _, tc := range actions {
		rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a="+tc.action, "")
		m = decodeMap(t, rec)
		if m["ok"] != true || m["msg"] != tc.wantMsg {
			t.Fatalf("action %s: got %v, want msg=%q", tc.action, m, tc.wantMsg)
		}
	}

	// Failure cases for tun_start & tproxy_on
	env.xray.tunErr = xray.ErrTunStartFailed
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=tun_start", "")
	m = decodeMap(t, rec)
	if m["ok"] != false || m["msg"] != "TUN baslamiyor" {
		t.Fatalf("unexpected tun_start err: %v", m)
	}

	env.xray.tproxyErr = errors.New("iptables error")
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=tproxy_on", "")
	m = decodeMap(t, rec)
	if m["ok"] != false || m["msg"] != "TProxy eklenemedi" {
		t.Fatalf("unexpected tproxy_on err: %v", m)
	}
}

func TestCmdConfigActions(t *testing.T) {
	env := newTestEnv(t)

	// save_profiles valid
	profBody := `[{"name":"Main","addr":"1.2.3.4:443"}]`
	rec := doReq(t, env.router, http.MethodPost, "/cmd.cgi?a=save_profiles", profBody)
	m := decodeMap(t, rec)
	if m["ok"] != true || m["msg"] != "Profiller kaydedildi" {
		t.Fatalf("save_profiles failed: %v", m)
	}
	got, _ := os.ReadFile(env.paths.ProfilesJSON)
	if string(got) != profBody {
		t.Fatalf("profiles.json = %q, want %q", got, profBody)
	}

	// save_profiles invalid JSON
	rec = doReq(t, env.router, http.MethodPost, "/cmd.cgi?a=save_profiles", "{broken")
	m = decodeMap(t, rec)
	if m["ok"] != false {
		t.Fatalf("expected error for invalid profiles JSON, got %v", m)
	}

	// save_config valid -> writes BOTH xray and www config.json
	cfgBody := `{"log":{"loglevel":"warning"},"outbounds":[]}`
	rec = doReq(t, env.router, http.MethodPost, "/cmd.cgi?a=save_config", cfgBody)
	m = decodeMap(t, rec)
	if m["ok"] != true || m["msg"] != "Config kaydedildi" {
		t.Fatalf("save_config failed: %v", m)
	}
	gotXray, _ := os.ReadFile(env.paths.XrayConfigJSON)
	gotWWW, _ := os.ReadFile(env.paths.WWWConfigJSON)
	if string(gotXray) != cfgBody || string(gotWWW) != cfgBody {
		t.Fatalf("config mismatch xray=%q www=%q", gotXray, gotWWW)
	}

	// save_config invalid JSON -> rejected without overwriting
	rec = doReq(t, env.router, http.MethodPost, "/cmd.cgi?a=save_config", "not json")
	m = decodeMap(t, rec)
	if m["ok"] != false {
		t.Fatalf("expected invalid config rejection, got %v", m)
	}
	gotXrayAfter, _ := os.ReadFile(env.paths.XrayConfigJSON)
	if string(gotXrayAfter) != cfgBody {
		t.Fatalf("invalid save_config clobbered existing config")
	}

	// save_html -> backs up index.html.bak then atomic write
	newHTML := "<html>updated</html>"
	rec = doReq(t, env.router, http.MethodPost, "/cmd.cgi?a=save_html", newHTML)
	m = decodeMap(t, rec)
	if m["ok"] != true || m["msg"] != "Panel guncellendi" {
		t.Fatalf("save_html failed: %v", m)
	}
	gotHTML, _ := os.ReadFile(env.paths.IndexHTML)
	gotBak, _ := os.ReadFile(env.paths.IndexHTMLBak)
	if string(gotHTML) != newHTML || string(gotBak) != "<html>original</html>" {
		t.Fatalf("save_html mismatch html=%q bak=%q", gotHTML, gotBak)
	}
}

func TestCmdLogsActions(t *testing.T) {
	env := newTestEnv(t)

	// read_log -> text/plain tail 150
	rec := doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=read_log", "")
	assertAPIHeaders(t, rec)
	if ct := rec.Header().Get("Content-Type"); !strings.HasPrefix(ct, "text/plain") {
		t.Fatalf("read_log Content-Type = %q, want text/plain", ct)
	}
	if rec.Body.String() != "line1\nline2\n" || env.xray.lastTailN != 150 {
		t.Fatalf("read_log body=%q n=%d", rec.Body.String(), env.xray.lastTailN)
	}

	// getlog -> JSON {ok:true, log:...} tail 120
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=getlog", "")
	m := decodeMap(t, rec)
	if m["ok"] != true || m["log"] != "line1\nline2\n" || env.xray.lastTailN != 120 {
		t.Fatalf("getlog resp=%v n=%d", m, env.xray.lastTailN)
	}

	// clearlog
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=clearlog", "")
	m = decodeMap(t, rec)
	if m["ok"] != true || m["msg"] != "temizlendi" || !env.xray.clearedLogs {
		t.Fatalf("clearlog resp=%v cleared=%v", m, env.xray.clearedLogs)
	}
}

func TestCmdGeoActions(t *testing.T) {
	env := newTestEnv(t)

	// geoinfo
	rec := doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=geoinfo", "")
	m := decodeMap(t, rec)
	if m["ok"] != true {
		t.Fatalf("geoinfo failed: %v", m)
	}
	gi, _ := m["geoip"].(map[string]any)
	if gi["exists"] != true || gi["date"] != "2026-04-01" {
		t.Fatalf("unexpected geoip: %v", gi)
	}

	// updgeo (default geoip)
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=updgeo", "")
	m = decodeMap(t, rec)
	if m["ok"] != true || m["msg"] != "geoip.dat guncellendi (15.7 MB)" || env.geo.lastType != "geoip" {
		t.Fatalf("updgeo default failed: %v", m)
	}

	// updgeo unknown type
	env.geo.updateErr = geo.ErrUnknownGeoType
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=updgeo&type=evil", "")
	m = decodeMap(t, rec)
	if m["ok"] != false || m["msg"] != "Bilinmeyen geo tipi" {
		t.Fatalf("updgeo unknown failed: %v", m)
	}
	env.geo.updateErr = nil

	// delgeo ok
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=delgeo&type=geosite", "")
	m = decodeMap(t, rec)
	if m["ok"] != true || m["msg"] != "geosite.dat silindi" {
		t.Fatalf("delgeo failed: %v", m)
	}

	// delgeo missing type
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=delgeo", "")
	m = decodeMap(t, rec)
	if m["ok"] != false || m["msg"] != "Tip belirtin" {
		t.Fatalf("delgeo missing type failed: %v", m)
	}

	// delgeo not exist
	env.geo.deleteErr = os.ErrNotExist
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=delgeo&type=geoip", "")
	m = decodeMap(t, rec)
	if m["ok"] != false || m["msg"] != "geoip.dat bulunamadi" {
		t.Fatalf("delgeo not exist failed: %v", m)
	}
}

func TestCmdSystemActions(t *testing.T) {
	env := newTestEnv(t)

	// tcpping
	rec := doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=tcpping&host=1.1.1.1&port=443", "")
	m := decodeMap(t, rec)
	if m["ok"] != true || m["ms"] != float64(28) || env.sys.lastHost != "1.1.1.1" || env.sys.lastPort != "443" {
		t.Fatalf("tcpping failed: %v host=%q port=%q", m, env.sys.lastHost, env.sys.lastPort)
	}

	// time_sync valid
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=time_sync&ts=1700000000", "")
	m = decodeMap(t, rec)
	if m["ok"] != true || env.sys.lastTS != 1700000000 || !strings.HasPrefix(m["msg"].(string), "Saat ayarlandi: ") {
		t.Fatalf("time_sync failed: %v", m)
	}

	// time_sync missing
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=time_sync", "")
	m = decodeMap(t, rec)
	if m["ok"] != false || m["msg"] != "ts gerekli" {
		t.Fatalf("time_sync missing failed: %v", m)
	}

	// reboot: responds ok FIRST, then triggers delayed reboot
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=reboot", "")
	m = decodeMap(t, rec)
	if m["ok"] != true || m["msg"] != "Modem yeniden basliyor" {
		t.Fatalf("reboot resp failed: %v", m)
	}
	if env.sys.rebootCalls.Load() != 0 {
		t.Fatalf("reboot fired synchronously before delay!")
	}
	select {
	case <-env.sys.rebootCh:
	case <-time.After(500 * time.Millisecond):
		t.Fatal("delayed reboot did not fire")
	}

	// unknown cmd action
	rec = doReq(t, env.router, http.MethodGet, "/cmd.cgi?a=does_not_exist", "")
	m = decodeMap(t, rec)
	if m["ok"] != false || m["msg"] != "Bilinmeyen komut" {
		t.Fatalf("unknown cmd failed: %v", m)
	}
}

func TestStaticServingAndPathNormalization(t *testing.T) {
	env := newTestEnv(t)

	rec := doReq(t, env.router, http.MethodGet, "/", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "original") {
		t.Fatalf("GET / failed: code=%d body=%q", rec.Code, rec.Body.String())
	}

	rec = doReq(t, env.router, http.MethodGet, "/config.json?_=123", "")
	if rec.Code != http.StatusOK || rec.Body.String() != `{"inbounds":[]}` {
		t.Fatalf("GET /config.json failed: code=%d body=%q", rec.Code, rec.Body.String())
	}

	rec = doReq(t, env.router, http.MethodGet, "/profiles.json?_=456", "")
	if rec.Code != http.StatusOK || rec.Body.String() != `[{"name":"p1"}]` {
		t.Fatalf("GET /profiles.json failed: code=%d body=%q", rec.Code, rec.Body.String())
	}

	// Path traversal attempt is cleaned and cannot escape docRoot
	rec = doReq(t, env.router, http.MethodGet, "/../../etc/passwd", "")
	if rec.Code != http.StatusNotFound {
		t.Fatalf("traversal status = %d, want 404", rec.Code)
	}
}

func TestServerMultiAddrShutdownAndPanicRecovery(t *testing.T) {
	panicky := http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path == "/panic" {
			panic("boom")
		}
		server.WriteOK(w, "alive")
	})

	srv := server.New([]string{"127.0.0.1:0", "127.0.0.1:0"}, panicky)
	ctx, cancel := context.WithCancel(context.Background())

	errCh := make(chan error, 1)
	go func() {
		errCh <- srv.ListenAndServe(ctx)
	}()

	// Give server a moment to start, then verify clean context shutdown.
	time.Sleep(50 * time.Millisecond)
	cancel()

	select {
	case err := <-errCh:
		if err != nil {
			t.Fatalf("ListenAndServe returned unexpected error: %v", err)
		}
	case <-time.After(2 * time.Second):
		t.Fatal("server did not shut down cleanly")
	}

	// Verify panic recovery middleware directly using httptest.
	ts := httptest.NewServer(server.NewRouter(server.Routes{
		Stats: http.HandlerFunc(func(http.ResponseWriter, *http.Request) {
			panic("stats boom")
		}),
	}))
	ts.Config.Handler = server.New([]string{":0"}, ts.Config.Handler).Handler()
	defer ts.Close()

	resp, err := http.Get(ts.URL + "/stats.cgi")
	if err != nil {
		t.Fatalf("GET /stats.cgi error: %v", err)
	}
	defer resp.Body.Close()
	if resp.StatusCode != http.StatusInternalServerError {
		t.Fatalf("panic status = %d, want 500", resp.StatusCode)
	}
}

func gunzipBytes(t *testing.T, data []byte) string {
	t.Helper()
	gr, err := gzip.NewReader(bytes.NewReader(data))
	if err != nil {
		t.Fatalf("gzip.NewReader failed: %v", err)
	}
	defer gr.Close()
	out, err := io.ReadAll(gr)
	if err != nil {
		t.Fatalf("gzip read failed: %v", err)
	}
	return string(out)
}

func sampleEmbedFS() fstest.MapFS {
	return fstest.MapFS{
		"index.html":     {Data: []byte("<!doctype html><html><body>EMBEDDED-UI</body></html>")},
		"css/tokens.css": {Data: []byte(":root { --bg: #0b0f14; --accent: #d4a574; }")},
		"js/core.js":     {Data: []byte("window.x28Core = function(){ return 'embedded-js'; };")},
		"config.json":    {Data: []byte(`{"should_never_serve_from_embed":true}`)},
	}
}

func TestStaticDiskOverrideAndEmbedFallback(t *testing.T) {
	docRoot := t.TempDir()
	diskIndex := "<!doctype html><html><body>DISK-OVERRIDE-UI</body></html>"
	if err := os.WriteFile(filepath.Join(docRoot, "index.html"), []byte(diskIndex), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docRoot, "config.json"), []byte(`{"disk":true}`), 0o644); err != nil {
		t.Fatal(err)
	}

	h := handlers.NewStaticWithEmbed(docRoot, sampleEmbedFS(), false)

	// 1. Disk override wins for index.html (with no-cache + ETag).
	rec := doReq(t, h, http.MethodGet, "/", "")
	if rec.Code != http.StatusOK || rec.Body.String() != diskIndex {
		t.Fatalf("GET / = (%d, %q), want disk override", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("index.html Cache-Control = %q, want no-cache", cc)
	}
	diskETag := rec.Header().Get("ETag")
	if diskETag == "" {
		t.Fatal("expected ETag for disk index.html")
	}

	// If-None-Match on disk file -> 304 Not Modified.
	req304 := httptest.NewRequest(http.MethodGet, "/", nil)
	req304.Header.Set("If-None-Match", diskETag)
	rec304 := httptest.NewRecorder()
	h.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 {
		t.Fatalf("disk 304 = (%d, len=%d), want (304, 0)", rec304.Code, rec304.Body.Len())
	}

	// 2. Missing on disk -> falls back to embedded css/js with max-age=300, SHA-256 ETag, and pre-compressed gzip.
	reqCSS := httptest.NewRequest(http.MethodGet, "/css/tokens.css", nil)
	reqCSS.Header.Set("Accept-Encoding", "gzip, deflate")
	recCSS := httptest.NewRecorder()
	h.ServeHTTP(recCSS, reqCSS)
	if recCSS.Code != http.StatusOK {
		t.Fatalf("GET /css/tokens.css status = %d", recCSS.Code)
	}
	if ce := recCSS.Header().Get("Content-Encoding"); ce != "gzip" {
		t.Fatalf("css Content-Encoding = %q, want gzip", ce)
	}
	if cc := recCSS.Header().Get("Cache-Control"); cc != "public, max-age=300" {
		t.Fatalf("css Cache-Control = %q, want public, max-age=300", cc)
	}
	cssETag := recCSS.Header().Get("ETag")
	if cssETag == "" {
		t.Fatal("expected ETag for embedded css")
	}
	if got := gunzipBytes(t, recCSS.Body.Bytes()); !strings.Contains(got, "--accent") {
		t.Fatalf("gunzipped css = %q", got)
	}

	// If-None-Match on embedded asset -> 304 Not Modified (no body, no Content-Encoding).
	reqCSS304 := httptest.NewRequest(http.MethodGet, "/css/tokens.css", nil)
	reqCSS304.Header.Set("Accept-Encoding", "gzip")
	reqCSS304.Header.Set("If-None-Match", cssETag)
	recCSS304 := httptest.NewRecorder()
	h.ServeHTTP(recCSS304, reqCSS304)
	if recCSS304.Code != http.StatusNotModified || recCSS304.Body.Len() != 0 {
		t.Fatalf("embed 304 = (%d, len=%d), want (304, 0)", recCSS304.Code, recCSS304.Body.Len())
	}
}

func TestStaticEmbedUIModeAndAlwaysDiskJSON(t *testing.T) {
	docRoot := t.TempDir()
	if err := os.WriteFile(filepath.Join(docRoot, "index.html"), []byte("<html>LEGACY-DISK</html>"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docRoot, "config.json"), []byte(`{"from":"disk-config"}`), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(docRoot, "profiles.json"), []byte(`[{"name":"disk-prof"}]`), 0o644); err != nil {
		t.Fatal(err)
	}

	h := handlers.NewStaticWithEmbed(docRoot, sampleEmbedFS(), true)

	// 1. In -embed-ui mode, / serves embedded index.html (NOT legacy disk index.html).
	rec := doReq(t, h, http.MethodGet, "/", "")
	if rec.Code != http.StatusOK || !strings.Contains(rec.Body.String(), "EMBEDDED-UI") {
		t.Fatalf("embed-ui GET / = (%d, %q), want EMBEDDED-UI", rec.Code, rec.Body.String())
	}
	if cc := rec.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("embed-ui index.html Cache-Control = %q, want no-cache", cc)
	}

	// 2. Runtime JSON files (/config.json, /profiles.json) MUST still come from disk with no-cache!
	recCfg := doReq(t, h, http.MethodGet, "/config.json?_=1", "")
	if recCfg.Code != http.StatusOK || recCfg.Body.String() != `{"from":"disk-config"}` {
		t.Fatalf("GET /config.json = (%d, %q), want disk-config", recCfg.Code, recCfg.Body.String())
	}
	if cc := recCfg.Header().Get("Cache-Control"); cc != "no-cache" {
		t.Fatalf("config.json Cache-Control = %q, want no-cache", cc)
	}

	recProf := doReq(t, h, http.MethodGet, "/profiles.json?_=2", "")
	if recProf.Code != http.StatusOK || recProf.Body.String() != `[{"name":"disk-prof"}]` {
		t.Fatalf("GET /profiles.json = (%d, %q), want disk-prof", recProf.Code, recProf.Body.String())
	}

	// 3. Even if config.json exists in embedFS, a missing disk JSON MUST return 404 (never leak embed JSON).
	_ = os.Remove(filepath.Join(docRoot, "config.json"))
	recMissing := doReq(t, h, http.MethodGet, "/config.json", "")
	if recMissing.Code != http.StatusNotFound {
		t.Fatalf("missing disk config.json status = %d, want 404", recMissing.Code)
	}
}

func TestGzipMiddlewareDynamicAPIAndNoDoubleGzip(t *testing.T) {
	env := newTestEnv(t)
	docRoot := filepath.Dir(env.paths.IndexHTML)
	if err := os.WriteFile(filepath.Join(docRoot, "disk_only.txt"), []byte(strings.Repeat("hello-disk-", 40)), 0o644); err != nil {
		t.Fatal(err)
	}

	router := server.NewRouter(server.Routes{
		Stats:  handlers.NewStats(stubStats{snap: telemetry.StatsSnapshot{Temp: 48, CPUPct: 15}}),
		Info:   handlers.NewInfo(stubInfo{info: telemetry.SystemInfo{Device: "ZLT X28 5G"}}),
		Static: handlers.NewStaticWithEmbed(docRoot, sampleEmbedFS(), true),
	})
	fullHandler := server.New([]string{":0"}, router).Handler()

	// 1. Dynamic API endpoint with Accept-Encoding: gzip -> compressed + Vary + CORS + no-cache.
	req := httptest.NewRequest(http.MethodGet, "/stats.cgi", nil)
	req.Header.Set("Accept-Encoding", "gzip")
	rec := httptest.NewRecorder()
	fullHandler.ServeHTTP(rec, req)
	if rec.Code != http.StatusOK {
		t.Fatalf("GET /stats.cgi status = %d", rec.Code)
	}
	if ce := rec.Header().Get("Content-Encoding"); ce != "gzip" {
		t.Fatalf("API Content-Encoding = %q, want gzip", ce)
	}
	if vary := rec.Header().Get("Vary"); !strings.Contains(vary, "Accept-Encoding") {
		t.Fatalf("Vary = %q, want Accept-Encoding", vary)
	}
	assertAPIHeaders(t, rec)
	plain := gunzipBytes(t, rec.Body.Bytes())
	var m map[string]any
	if err := json.Unmarshal([]byte(plain), &m); err != nil || m["temp"] != float64(48) {
		t.Fatalf("gunzipped stats JSON invalid: %q (%v)", plain, err)
	}

	// 2. Dynamic API without Accept-Encoding: gzip (or q=0) -> plain JSON, still sets Vary.
	reqNoGz := httptest.NewRequest(http.MethodGet, "/info.cgi", nil)
	reqNoGz.Header.Set("Accept-Encoding", "gzip;q=0")
	recNoGz := httptest.NewRecorder()
	fullHandler.ServeHTTP(recNoGz, reqNoGz)
	if ce := recNoGz.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("q=0 Content-Encoding = %q, want empty", ce)
	}
	if !strings.Contains(recNoGz.Body.String(), "ZLT X28 5G") {
		t.Fatalf("plain info body = %q", recNoGz.Body.String())
	}

	// 3. Pre-compressed embedded JS through GzipMiddleware -> single gzip layer (NO double-gzip!).
	reqJS := httptest.NewRequest(http.MethodGet, "/js/core.js", nil)
	reqJS.Header.Set("Accept-Encoding", "gzip")
	recJS := httptest.NewRecorder()
	fullHandler.ServeHTTP(recJS, reqJS)
	if ce := recJS.Header().Get("Content-Encoding"); ce != "gzip" {
		t.Fatalf("embedded js Content-Encoding = %q, want gzip", ce)
	}
	if got := gunzipBytes(t, recJS.Body.Bytes()); !strings.Contains(got, "embedded-js") {
		t.Fatalf("embedded js was corrupted or double-gzipped: %q", got)
	}
	jsETag := recJS.Header().Get("ETag")

	// 4. 304 Not Modified through GzipMiddleware -> NO Content-Encoding and empty body.
	req304 := httptest.NewRequest(http.MethodGet, "/js/core.js", nil)
	req304.Header.Set("Accept-Encoding", "gzip")
	req304.Header.Set("If-None-Match", jsETag)
	rec304 := httptest.NewRecorder()
	fullHandler.ServeHTTP(rec304, req304)
	if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 {
		t.Fatalf("middleware 304 = (%d, len=%d), want (304, 0)", rec304.Code, rec304.Body.Len())
	}
	if ce := rec304.Header().Get("Content-Encoding"); ce != "" {
		t.Fatalf("304 Content-Encoding = %q, want empty", ce)
	}

	// 5. Disk static JSON through GzipMiddleware -> dynamically gzipped.
	reqCfg := httptest.NewRequest(http.MethodGet, "/config.json", nil)
	reqCfg.Header.Set("Accept-Encoding", "gzip")
	recCfg := httptest.NewRecorder()
	fullHandler.ServeHTTP(recCfg, reqCfg)
	if ce := recCfg.Header().Get("Content-Encoding"); ce != "gzip" {
		t.Fatalf("disk config.json Content-Encoding = %q, want gzip", ce)
	}
	if got := gunzipBytes(t, recCfg.Body.Bytes()); got != `{"inbounds":[]}` {
		t.Fatalf("gunzipped disk config.json = %q", got)
	}

	// 6. OPTIONS 204 through GzipMiddleware -> NO Content-Encoding and empty body.
	reqOpt := httptest.NewRequest(http.MethodOptions, "/stats.cgi", nil)
	reqOpt.Header.Set("Accept-Encoding", "gzip")
	recOpt := httptest.NewRecorder()
	fullHandler.ServeHTTP(recOpt, reqOpt)
	if recOpt.Code != http.StatusNoContent || recOpt.Header().Get("Content-Encoding") != "" || recOpt.Body.Len() != 0 {
		t.Fatalf("OPTIONS 204 failed: code=%d ce=%q len=%d", recOpt.Code, recOpt.Header().Get("Content-Encoding"), recOpt.Body.Len())
	}
}

func TestStaticRealWebFSPrecompressedAndETag(t *testing.T) {
	docRoot := t.TempDir()
	h := handlers.NewStaticWithEmbed(docRoot, web.FS, true)
	full := server.New([]string{":0"}, server.NewRouter(server.Routes{Static: h})).Handler()

	for _, assetPath := range []string{"/", "/css/tokens.css", "/js/core.js", "/js/boot.js"} {
		req := httptest.NewRequest(http.MethodGet, assetPath, nil)
		req.Header.Set("Accept-Encoding", "gzip")
		rec := httptest.NewRecorder()
		full.ServeHTTP(rec, req)
		if rec.Code != http.StatusOK {
			t.Fatalf("GET %s status = %d, want 200", assetPath, rec.Code)
		}
		if ce := rec.Header().Get("Content-Encoding"); ce != "gzip" {
			t.Fatalf("GET %s Content-Encoding = %q, want gzip", assetPath, ce)
		}
		etag := rec.Header().Get("ETag")
		if etag == "" {
			t.Fatalf("GET %s missing ETag", assetPath)
		}
		if plain := gunzipBytes(t, rec.Body.Bytes()); len(plain) == 0 {
			t.Fatalf("GET %s gunzipped body is empty", assetPath)
		}

		// Conditional request -> 304 Not Modified
		req304 := httptest.NewRequest(http.MethodGet, assetPath, nil)
		req304.Header.Set("Accept-Encoding", "gzip")
		req304.Header.Set("If-None-Match", etag)
		rec304 := httptest.NewRecorder()
		full.ServeHTTP(rec304, req304)
		if rec304.Code != http.StatusNotModified || rec304.Body.Len() != 0 {
			t.Fatalf("GET %s 304 = (%d, len=%d), want (304, 0)", assetPath, rec304.Code, rec304.Body.Len())
		}
	}

	// embed.go must never be served.
	recGo := doReq(t, full, http.MethodGet, "/embed.go", "")
	if recGo.Code != http.StatusNotFound {
		t.Fatalf("GET /embed.go status = %d, want 404", recGo.Code)
	}
}
