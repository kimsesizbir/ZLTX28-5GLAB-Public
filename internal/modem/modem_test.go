package modem

import (
	"context"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"errors"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

type mockRunner struct {
	mu             sync.Mutex
	onRunWithInput func(ctx context.Context, stdin []byte, env []string, replaceEnv bool, name string, args ...string) ([]byte, error)
	onCombined     func(ctx context.Context, name string, args ...string) ([]byte, error)
	atCalls        []string
	zltBodies      []string
}

func (m *mockRunner) Run(ctx context.Context, name string, args ...string) error { return nil }
func (m *mockRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	return nil, nil
}
func (m *mockRunner) CombinedOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	m.mu.Lock()
	if len(args) > 0 {
		m.atCalls = append(m.atCalls, args[0])
	}
	fn := m.onCombined
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, name, args...)
	}
	return []byte("OK\n"), nil
}
func (m *mockRunner) RunWithInput(ctx context.Context, stdin []byte, env []string, replaceEnv bool, name string, args ...string) ([]byte, error) {
	m.mu.Lock()
	m.zltBodies = append(m.zltBodies, string(stdin))
	fn := m.onRunWithInput
	m.mu.Unlock()
	if fn != nil {
		return fn(ctx, stdin, env, replaceEnv, name, args...)
	}
	return nil, errors.New("unexpected RunWithInput")
}
func (m *mockRunner) StartDetached(name string, args []string, opts platform.StartOptions) (int, error) {
	return 0, nil
}

func setupFakeProcUptime(t *testing.T, sec float64) (*platform.ProcFS, string) {
	t.Helper()
	dir := t.TempDir()
	uptimePath := filepath.Join(dir, "uptime")
	writeUptime(t, uptimePath, sec)
	return platform.NewProcFS(dir), uptimePath
}

func writeUptime(t *testing.T, path string, sec float64) {
	t.Helper()
	data := []byte(strings.TrimSpace(jsonFloat(sec)) + " 0.00\n")
	if err := os.WriteFile(path, data, 0o644); err != nil {
		t.Fatalf("write uptime: %v", err)
	}
}

func jsonFloat(v float64) string {
	b, _ := json.Marshal(v)
	return string(b)
}

func TestBandsToHex(t *testing.T) {
	cases := []struct {
		in      string
		want    string
		wantErr bool
	}{
		{"1", "1", false},
		{"3", "4", false},
		{"1,3,7,20", "80045", false},
		{"3,3,1", "5", false},                     // duplicate bands must OR, not add
		{"78", "20000000000000000000", false},     // bit 77 exact (awk float failed >53!)
		{"1,78", "20000000000000000001", false},   // low + high NR band
		{"77,78", "30000000000000000000", false},  // bit 76 | bit 77
		{" 1 , 3 , 28 ", "8000005", false},        // whitespace tolerant
		{"", "", true},
		{" , ", "", true},
		{"0", "", true},
		{"-1", "", true},
		{"257", "", true},
		{"3;reboot", "", true},
		{"n78", "", true},
	}

	for _, tc := range cases {
		got, err := BandsToHex(tc.in)
		if tc.wantErr {
			if err == nil {
				t.Errorf("BandsToHex(%q) expected error, got %q", tc.in, got)
			}
			continue
		}
		if err != nil {
			t.Errorf("BandsToHex(%q) unexpected error: %v", tc.in, err)
			continue
		}
		if got != tc.want {
			t.Errorf("BandsToHex(%q) = %q, want %q", tc.in, got, tc.want)
		}
	}
}

func TestCooldownEnforcementAndCrossProcessFile(t *testing.T) {
	proc, upPath := setupFakeProcUptime(t, 100.5)
	stampFile := filepath.Join(t.TempDir(), "band_cgi.last")

	cd := NewCooldown(stampFile, proc, 20)

	// First acquire must succeed
	if err := cd.Acquire(); err != nil {
		t.Fatalf("first Acquire failed: %v", err)
	}

	// Verify stamp file written with "100"
	raw, err := os.ReadFile(stampFile)
	if err != nil {
		t.Fatalf("read stamp file: %v", err)
	}
	if strings.TrimSpace(string(raw)) != "100" {
		t.Fatalf("stamp file = %q, want %q", strings.TrimSpace(string(raw)), "100")
	}

	// Advance 5 seconds -> blocked with exact Turkish message
	writeUptime(t, upPath, 105.9)
	err = cd.Acquire()
	if err == nil {
		t.Fatalf("expected cooldown error at +5s")
	}
	var ce *CooldownError
	if !errors.As(err, &ce) {
		t.Fatalf("expected *CooldownError, got %T: %v", err, err)
	}
	if ce.Remaining != 15 {
		t.Errorf("Remaining = %d, want 15", ce.Remaining)
	}
	if got, want := ce.Error(), "Modem yeniden baglaniyor, 15 sn sonra tekrar deneyin"; got != want {
		t.Errorf("error message = %q, want %q", got, want)
	}

	// Cross-process check: brand new Cooldown instance reads stampFile and also blocks
	cd2 := NewCooldown(stampFile, proc, 20)
	err = cd2.Acquire()
	if err == nil || err.Error() != "Modem yeniden baglaniyor, 15 sn sonra tekrar deneyin" {
		t.Fatalf("cross-process Acquire = %v, want 15s cooldown error", err)
	}

	// Advance to +20s -> succeeds
	writeUptime(t, upPath, 120.1)
	if err := cd.Acquire(); err != nil {
		t.Fatalf("Acquire at +20s failed: %v", err)
	}

	// Concurrency safety: 10 goroutines racing at +20s -> exactly 1 succeeds
	writeUptime(t, upPath, 150.0)
	var okCount int32
	var wg sync.WaitGroup
	for i := 0; i < 10; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			if cd.Acquire() == nil {
				atomic.AddInt32(&okCount, 1)
			}
		}()
	}
	wg.Wait()
	if okCount != 1 {
		t.Fatalf("concurrent Acquire succeeded %d times, want exactly 1", okCount)
	}
}

func TestIsRadioResetAction(t *testing.T) {
	resetActions := []string{"set_lte", "set_nr", "set_mode", "reset", "register", "lock_cell", "unlock_cell", "auto_op"}
	for _, a := range resetActions {
		if !IsRadioResetAction(a) {
			t.Errorf("IsRadioResetAction(%q) = false, want true", a)
		}
	}
	for _, a := range []string{"status", "scan", "", "unknown"} {
		if IsRadioResetAction(a) {
			t.Errorf("IsRadioResetAction(%q) = true, want false", a)
		}
	}
}

func TestZLTClientLogin(t *testing.T) {
	token := "zlt-test-token-42"
	expectedHashBytes := sha256.Sum256([]byte(token + "admin"))
	expectedHash := hex.EncodeToString(expectedHashBytes[:])

	var calls int
	runner := &mockRunner{
		onRunWithInput: func(ctx context.Context, stdin []byte, env []string, replaceEnv bool, name string, args ...string) ([]byte, error) {
			calls++
			if !replaceEnv {
				t.Errorf("expected replaceEnv=true (env -i)")
			}
			envMap := map[string]string{}
			for _, e := range env {
				parts := strings.SplitN(e, "=", 2)
				if len(parts) == 2 {
					envMap[parts[0]] = parts[1]
				}
			}
			if envMap["REQUEST_METHOD"] != "POST" || envMap["CONTENT_TYPE"] != "application/json" {
				t.Errorf("unexpected CGI env: %v", envMap)
			}
			if envMap["CONTENT_LENGTH"] != strings.TrimSpace(jsonFloat(float64(len(stdin)))) {
				t.Errorf("CONTENT_LENGTH = %s, want %d", envMap["CONTENT_LENGTH"], len(stdin))
			}

			var req map[string]any
			if err := json.Unmarshal(stdin, &req); err != nil {
				t.Fatalf("invalid json request: %v", err)
			}
			cmd := int(req["cmd"].(float64))
			switch cmd {
			case 232:
				return []byte("Content-Type: application/json\r\n\r\n{\"token\":\"" + token + "\"}\n"), nil
			case 100:
				if req["passwd"] != expectedHash {
					t.Errorf("passwd hash = %v, want %s", req["passwd"], expectedHash)
				}
				sid, _ := req["sessionId"].(string)
				if len(sid) != 32 {
					t.Errorf("client sessionId len = %d, want 32", len(sid))
				}
				if req["username"] != "admin" || req["isAutoUpgrade"] != "0" {
					t.Errorf("unexpected login payload: %v", req)
				}
				return []byte("Content-Type: application/json\r\n\r\n{\"sessionId\":\"auth-sid-999\"}\n"), nil
			default:
				t.Fatalf("unexpected cmd %d", cmd)
				return nil, nil
			}
		},
	}

	client := NewZLTClient(runner, "/tzwww/cgi-bin/http.cgi")
	sid, err := client.Login(context.Background())
	if err != nil {
		t.Fatalf("Login failed: %v", err)
	}
	if sid != "auth-sid-999" {
		t.Errorf("sid = %q, want %q", sid, "auth-sid-999")
	}
	if calls != 2 {
		t.Errorf("expected 2 CGI calls, got %d", calls)
	}
}

func makeZLTStubRunner(handler func(cmd int, method string, req map[string]any) ([]byte, error)) *mockRunner {
	return &mockRunner{
		onRunWithInput: func(ctx context.Context, stdin []byte, env []string, replaceEnv bool, name string, args ...string) ([]byte, error) {
			var req map[string]any
			if err := json.Unmarshal(stdin, &req); err != nil {
				return nil, err
			}
			cmd := int(req["cmd"].(float64))
			method, _ := req["method"].(string)
			switch cmd {
			case 232:
				return []byte("Content-Type: application/json\r\n\r\n{\"token\":\"tok123\"}\n"), nil
			case 100:
				return []byte("Content-Type: application/json\r\n\r\n{\"sessionId\":\"sid-ok\"}\n"), nil
			default:
				return handler(cmd, method, req)
			}
		},
	}
}

func TestBandLockSetLTESetNRResetAndCooldown(t *testing.T) {
	proc, upPath := setupFakeProcUptime(t, 200.0)
	paths := config.DefaultPaths()
	paths.BandCooldownFile = filepath.Join(t.TempDir(), "band_cgi.last")

	var lastPost map[string]any
	runner := makeZLTStubRunner(func(cmd int, method string, req map[string]any) ([]byte, error) {
		if cmd == 161 && method == "GET" {
			return []byte(`{"band_4g_mask":"80045","band_4g_switch":"1","band_5g_mask":"20000000000000000000","band_5g_switch":"1","all_band_4g":"1a08a0e00d5","all_band_5g":"a0000000000000000000"}` + "\n"), nil
		}
		if cmd == 161 && method == "POST" {
			lastPost = req
			return []byte(`{"success":true}` + "\n"), nil
		}
		return nil, errors.New("unexpected cmd")
	})

	svc := NewService(runner, paths, proc)

	// 1. SetLTE
	msg, err := svc.SetLTE(context.Background(), "1,3,7,20")
	if err != nil {
		t.Fatalf("SetLTE failed: %v", err)
	}
	if msg != "LTE bantlar kilitledi: 1,3,7,20" {
		t.Errorf("SetLTE msg = %q", msg)
	}
	if lastPost["band4gRadio"] != "1" || lastPost["lock4gBand"] != "80045" ||
		lastPost["band5gRadio"] != "1" || lastPost["lock5gBand"] != "20000000000000000000" {
		t.Errorf("SetLTE POST payload did not preserve 5G lock properly: %v", lastPost)
	}

	// 2. Immediate SetNR within 20s must hit cooldown
	writeUptime(t, upPath, 208.0)
	_, err = svc.SetNR(context.Background(), "NSA", "78")
	if err == nil || !strings.Contains(err.Error(), "Modem yeniden baglaniyor, 12 sn sonra tekrar deneyin") {
		t.Fatalf("expected 12s cooldown error, got: %v", err)
	}

	// 3. Advance >= 20s -> SetNR succeeds with exact n78 bitmask
	writeUptime(t, upPath, 225.0)
	msg, err = svc.SetNR(context.Background(), "NSA", "78")
	if err != nil {
		t.Fatalf("SetNR failed: %v", err)
	}
	if msg != "5G NSA bantlar kilitledi: 78" {
		t.Errorf("SetNR msg = %q", msg)
	}
	if lastPost["band5gRadio"] != "1" || lastPost["lock5gBand"] != "20000000000000000000" ||
		lastPost["band4gRadio"] != "1" || lastPost["lock4gBand"] != "80045" {
		t.Errorf("SetNR POST payload did not preserve 4G lock properly: %v", lastPost)
	}

	// 4. Advance >= 20s -> ResetAllBands
	writeUptime(t, upPath, 250.0)
	msg, err = svc.ResetAllBands(context.Background())
	if err != nil {
		t.Fatalf("ResetAllBands failed: %v", err)
	}
	if msg != "Tum bant kilitleri kaldirildi" {
		t.Errorf("ResetAllBands msg = %q", msg)
	}
	if lastPost["band4gRadio"] != "0" || lastPost["band5gRadio"] != "0" ||
		lastPost["lock4gBand"] != "1a08a0e00d5" || lastPost["lock5gBand"] != "a0000000000000000000" {
		t.Errorf("ResetAllBands POST payload mismatch: %v", lastPost)
	}
}

func TestNetworkModeStatusAndSetMode(t *testing.T) {
	// Verify all mode mappings
	zltCases := map[string]string{
		"1C": "auto_select", "F": "auto_select", "1F": "auto_select",
		"4": "LTE_ONLY", "20": "LTE_ONLY", "40": "LTE_ONLY",
		"C": "WL_AND_NSA", "E": "WL_AND_NSA",
		"10": "NR5G_SA_ONLY", "1E": "NR5G_SA_ONLY",
		"2": "GW_ONLY", "3": "GW_ONLY",
		"ZZ": "auto_select",
	}
	for in, want := range zltCases {
		if got := MapZLTModeToPanel(in); got != want {
			t.Errorf("MapZLTModeToPanel(%q) = %q, want %q", in, got, want)
		}
	}

	proc, upPath := setupFakeProcUptime(t, 300.0)
	tmpDir := t.TempDir()
	devInfoFile := filepath.Join(tmpDir, ".devinfo_module_data")
	devContent := "network_type_str: 5G NSA\nCURRENTBAND: 3+7\nCURRENTBAND_5G: 78\nPCI: 145\n"
	if err := os.WriteFile(devInfoFile, []byte(devContent), 0o644); err != nil {
		t.Fatal(err)
	}

	paths := config.DefaultPaths()
	paths.DevInfoFile = devInfoFile
	paths.BandCooldownFile = filepath.Join(tmpDir, "band_cgi.last")

	var unlockCalled bool
	var setModeVal string
	runner := makeZLTStubRunner(func(cmd int, method string, req map[string]any) ([]byte, error) {
		switch {
		case cmd == 256 && method == "GET":
			return []byte(`{"networkMode":"C"}` + "\n"), nil
		case cmd == 256 && method == "POST":
			setModeVal, _ = req["networkMode"].(string)
			return []byte(`{"success":true}` + "\n"), nil
		case cmd == 161 && method == "GET":
			return []byte(`{"all_band_4g":"fff","all_band_5g":"eee"}` + "\n"), nil
		case cmd == 161 && method == "POST":
			unlockCalled = true
			return []byte(`{"success":true}` + "\n"), nil
		default:
			return nil, errors.New("unexpected")
		}
	})

	svc := NewService(runner, paths, proc)

	st, err := svc.GetStatus(context.Background())
	if err != nil {
		t.Fatalf("GetStatus error: %v", err)
	}
	if !st.OK || st.NetType != "5GNSA" || st.ActBand != "B3+7" || st.NRBand != "n78" || st.LTEPCI != "145" || st.NetSel != "WL_AND_NSA" {
		t.Errorf("unexpected status: %+v", st)
	}

	// SetMode LTE_ONLY -> no band unlock
	msg, err := svc.SetMode(context.Background(), "LTE_ONLY")
	if err != nil {
		t.Fatalf("SetMode LTE_ONLY error: %v", err)
	}
	if setModeVal != "4" || unlockCalled || msg != "Ag modu ayarlandi: LTE_ONLY" {
		t.Errorf("LTE_ONLY result: mode=%s unlock=%v msg=%q", setModeVal, unlockCalled, msg)
	}

	// SetMode auto_select -> sets 1C AND unlocks all bands
	writeUptime(t, upPath, 330.0)
	msg, err = svc.SetMode(context.Background(), "auto_select")
	if err != nil {
		t.Fatalf("SetMode auto_select error: %v", err)
	}
	if setModeVal != "1C" || !unlockCalled || msg != "Ag modu otomatik, tum bantlar acik" {
		t.Errorf("auto_select result: mode=%s unlock=%v msg=%q", setModeVal, unlockCalled, msg)
	}
}

func TestOperatorScanJSONFixAndSanitization(t *testing.T) {
	proc, upPath := setupFakeProcUptime(t, 400.0)
	paths := config.DefaultPaths()
	paths.BandCooldownFile = filepath.Join(t.TempDir(), "band_cgi.last")

	// Case 1: ZLT cmd 116 returns valid plmn_list -> clean JSON array!
	runner := makeZLTStubRunner(func(cmd int, method string, req map[string]any) ([]byte, error) {
		if cmd == 116 && method == "POST" {
			return []byte(`{"success":true,"plmn_list":[{"name":"Turkcell","mcc_mnc":"28601","rat":"5G"},{"name":"Vodafone TR","mcc_mnc":"28602","rat":"4G"}]}` + "\n"), nil
		}
		return nil, errors.New("unexpected")
	})

	svc := NewService(runner, paths, proc)
	res, err := svc.ScanNetworks(context.Background())
	if err != nil {
		t.Fatalf("ScanNetworks failed: %v", err)
	}
	if !res.OK || len(res.Networks) != 2 {
		t.Fatalf("unexpected ScanResult: %+v", res)
	}
	if res.Networks[0].Name != "Turkcell" || res.Networks[0].MCCMNC != "28601" || res.Networks[0].RAT != "5G" {
		t.Errorf("network[0] = %+v", res.Networks[0])
	}
	// Verify JSON serialization produces valid JSON with `"networks":[...]`
	rawJSON, err := json.Marshal(res)
	if err != nil {
		t.Fatalf("json.Marshal ScanResult: %v", err)
	}
	var roundTrip map[string]any
	if err := json.Unmarshal(rawJSON, &roundTrip); err != nil {
		t.Fatalf("ScanResult JSON invalid: %v (%s)", err, string(rawJSON))
	}

	// Case 2: ZLT cmd 116 fails -> falls back to AT+COPS=?
	fallbackRunner := makeZLTStubRunner(func(cmd int, method string, req map[string]any) ([]byte, error) {
		return []byte(`{"success":false}` + "\n"), nil
	})
	fallbackRunner.onCombined = func(ctx context.Context, name string, args ...string) ([]byte, error) {
		return []byte("+COPS: (2,\"Turkcell\",\"TCELL\",\"28601\",7),(1,\"TurkTelekom\",\"TT\",\"28603\",11),,(0-4),(0-2)\nOK\n"), nil
	}
	svcFallback := NewService(fallbackRunner, paths, proc)
	res2, err := svcFallback.ScanNetworks(context.Background())
	if err != nil {
		t.Fatalf("fallback ScanNetworks error: %v", err)
	}
	if !res2.OK || len(res2.Networks) != 2 || res2.Networks[1].RAT != "5G" {
		t.Errorf("fallback ScanResult = %+v", res2)
	}

	// Case 3: RegisterOperator rejects command injection without touching atcmd or cooldown
	for _, bad := range []string{"", "28601\";reboot", "28601\r\nAT+CFUN=1", "abcde", "1234", "1234567"} {
		if _, err := svc.RegisterOperator(context.Background(), bad); err == nil {
			t.Errorf("RegisterOperator(%q) should fail sanitization", bad)
		}
	}
	if len(runner.atCalls) != 0 {
		t.Errorf("sanitization failures must not call atcmd, got: %v", runner.atCalls)
	}

	// Case 4: Valid RegisterOperator and AutoOperator
	msg, err := svc.RegisterOperator(context.Background(), "28601")
	if err != nil || msg != "Ag secildi: 28601" {
		t.Fatalf("RegisterOperator valid: msg=%q err=%v", msg, err)
	}
	if len(runner.atCalls) != 1 || runner.atCalls[0] != `AT+COPS=1,2,"28601"` {
		t.Errorf("unexpected AT command: %v", runner.atCalls)
	}

	writeUptime(t, upPath, 425.0)
	msg, err = svc.AutoOperator(context.Background())
	if err != nil || msg != "Sebeke secimi otomatik" {
		t.Fatalf("AutoOperator: msg=%q err=%v", msg, err)
	}
	if runner.atCalls[len(runner.atCalls)-1] != "AT+COPS=0" {
		t.Errorf("unexpected AT command for AutoOperator: %v", runner.atCalls)
	}
}

func TestCellLockAndSanitization(t *testing.T) {
	proc, upPath := setupFakeProcUptime(t, 500.0)
	paths := config.DefaultPaths()
	paths.BandCooldownFile = filepath.Join(t.TempDir(), "band_cgi.last")

	runner := &mockRunner{
		onCombined: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			return []byte("OK\n"), nil
		},
	}
	svc := NewService(runner, paths, proc)

	// Reject injection and out-of-range inputs before hitting cooldown or atcmd
	if _, err := svc.LockCell(context.Background(), "", "1500"); err == nil {
		t.Errorf("empty PCI should fail")
	}
	if _, err := svc.LockCell(context.Background(), "123", ""); err == nil {
		t.Errorf("empty EARFCN should fail")
	}
	if _, err := svc.LockCell(context.Background(), "123;reboot", "1500"); err == nil {
		t.Errorf("PCI injection should fail")
	}
	if _, err := svc.LockCell(context.Background(), "123", "1500\nAT"); err == nil {
		t.Errorf("EARFCN injection should fail")
	}
	if _, err := svc.LockCell(context.Background(), "2000", "1500"); err == nil {
		t.Errorf("out-of-range PCI should fail")
	}
	if len(runner.atCalls) != 0 {
		t.Fatalf("invalid cell lock inputs called atcmd: %v", runner.atCalls)
	}

	// Valid LockCell
	msg, err := svc.LockCell(context.Background(), "123", "1500")
	if err != nil || msg != "Hucre kilitledi: PCI=123 EARFCN=1500" {
		t.Fatalf("LockCell: msg=%q err=%v", msg, err)
	}
	if runner.atCalls[0] != `AT+QNWLOCK="common/4g",2,1500,123` {
		t.Errorf("unexpected LockCell AT command: %q", runner.atCalls[0])
	}

	// Valid UnlockCell after cooldown
	writeUptime(t, upPath, 525.0)
	msg, err = svc.UnlockCell(context.Background())
	if err != nil || msg != "Hucre kilidi kaldirildi" {
		t.Fatalf("UnlockCell: msg=%q err=%v", msg, err)
	}
	if runner.atCalls[1] != `AT+QNWLOCK="common/4g",0` {
		t.Errorf("unexpected UnlockCell AT command: %q", runner.atCalls[1])
	}
}
