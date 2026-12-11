package xray

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/firewall"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

type recordedCall struct {
	kind string
	name string
	args []string
	opts platform.StartOptions
}

type fakeRunner struct {
	mu           sync.Mutex
	calls        []recordedCall
	outputFn     func(name string, args []string) ([]byte, error)
	runFn        func(name string, args []string) error
	startFn      func(name string, args []string, opts platform.StartOptions) (int, error)
	nextPID      int
}

func newFakeRunner() *fakeRunner {
	return &fakeRunner{nextPID: 1000}
}

func (f *fakeRunner) Run(ctx context.Context, name string, args ...string) error {
	f.mu.Lock()
	f.calls = append(f.calls, recordedCall{kind: "run", name: name, args: append([]string(nil), args...)})
	fn := f.runFn
	f.mu.Unlock()
	if fn != nil {
		return fn(name, args)
	}
	return nil
}

func (f *fakeRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	f.mu.Lock()
	f.calls = append(f.calls, recordedCall{kind: "output", name: name, args: append([]string(nil), args...)})
	fn := f.outputFn
	f.mu.Unlock()
	if fn != nil {
		return fn(name, args)
	}
	return nil, nil
}

func (f *fakeRunner) CombinedOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return f.Output(ctx, name, args...)
}

func (f *fakeRunner) RunWithInput(ctx context.Context, stdin []byte, env []string, replaceEnv bool, name string, args ...string) ([]byte, error) {
	return nil, nil
}

func (f *fakeRunner) StartDetached(name string, args []string, opts platform.StartOptions) (int, error) {
	f.mu.Lock()
	f.calls = append(f.calls, recordedCall{kind: "detached", name: name, args: append([]string(nil), args...), opts: opts})
	f.nextPID++
	pid := f.nextPID
	fn := f.startFn
	f.mu.Unlock()
	if fn != nil {
		return fn(name, args, opts)
	}
	return pid, nil
}

func (f *fakeRunner) hasCall(kind, nameSub, argSub string) bool {
	f.mu.Lock()
	defer f.mu.Unlock()
	for _, c := range f.calls {
		if kind != "" && c.kind != kind {
			continue
		}
		if nameSub != "" && !strings.Contains(c.name, nameSub) {
			continue
		}
		joined := strings.Join(c.args, " ")
		if argSub == "" || strings.Contains(joined, argSub) {
			return true
		}
	}
	return false
}

func newTestPaths(t *testing.T) config.Paths {
	t.Helper()
	dir := t.TempDir()
	p := config.DefaultPaths()
	p.DocRoot = filepath.Join(dir, "www")
	p.XrayDir = filepath.Join(dir, "xray")
	p.XrayConfigJSON = filepath.Join(dir, "xray", "config.json")
	p.XrayBin = filepath.Join(dir, "xray", "bin", "xray.bin")
	p.XrayWrapper = filepath.Join(dir, "xray", "bin", "xray")
	p.GeoDir = filepath.Join(dir, "xray", "bin")
	p.HevTunBin = filepath.Join(dir, "xray", "bin", "hev-socks5-tunnel")
	p.HevTunConfig = filepath.Join(dir, "xray", "tun_config.yml")
	p.XrayErrorLog = filepath.Join(dir, "tmp", "xray-error.log")
	p.XrayLegacyErrorLog = filepath.Join(dir, "xray", "logs", "error.log")
	p.AutostartFlag = filepath.Join(dir, "xray", "autostart")
	p.TProxyOffFlag = filepath.Join(dir, "xray", "tproxy_off")
	p.TTLValueFile = filepath.Join(dir, "xray", "ttl_value")
	p.XrayStoppedFlag = filepath.Join(dir, "tmp", "xray_stopped")
	p.XrayStartLock = filepath.Join(dir, "tmp", "xray_start.lock")
	p.XrayOutIPFile = filepath.Join(dir, "tmp", "xray_out_ip")
	p.XrayLog = filepath.Join(dir, "tmp", "xray.log")
	p.HevLog = filepath.Join(dir, "tmp", "hev.log")
	p.TunLog = filepath.Join(dir, "tmp", "tun.log")
	p.WatchdogLog = filepath.Join(dir, "tmp", "watchdog.log")
	p.EtcHosts = filepath.Join(dir, "etc", "hosts")
	p.EtcTZ = filepath.Join(dir, "etc", "TZ")
	p.ProcDir = filepath.Join(dir, "proc")
	p.SysDir = filepath.Join(dir, "sys")

	_ = os.MkdirAll(filepath.Join(dir, "xray", "logs"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "tmp"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "etc"), 0o755)
	return p
}

func TestExtractProxyHostAndPin(t *testing.T) {
	// Placeholder should be ignored
	placeholderCfg := `{"outbounds":[{"protocol":"vless","settings":{"vnext":[{"address":"__SERVER_ADDRESS__"}]}}]}`
	h, err := ExtractProxyHostFromBytes([]byte(placeholderCfg))
	if err != nil || h != "" {
		t.Fatalf("expected empty host for placeholder, got %q err=%v", h, err)
	}

	// Servers (trojan/ss) extraction
	serversCfg := `{"outbounds":[{"protocol":"freedom"},{"protocol":"trojan","settings":{"servers":[{"address":"vpn.example.com"}]}}]}`
	h, err = ExtractProxyHostFromBytes([]byte(serversCfg))
	if err != nil || h != "vpn.example.com" {
		t.Fatalf("expected vpn.example.com, got %q err=%v", h, err)
	}

	// PinProxyHost cleans stale /etc/hosts entry, appends new one, writes /tmp/xray_out_ip
	paths := newTestPaths(t)
	vlessCfg := `{"outbounds":[{"protocol":"vless","settings":{"vnext":[{"address":"edge.example.org","port":443}]}}]}`
	if err := os.WriteFile(paths.XrayConfigJSON, []byte(vlessCfg), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.EtcHosts, []byte("127.0.0.1 localhost\n9.9.9.9 edge.example.org\n1.1.1.1 other.edge.example.org\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	runner := newFakeRunner()
	mgr := NewManager(paths, runner, nil, nil, firewall.New(runner, paths))
	mgr.ResolveHost = func(ctx context.Context, host string) (string, error) {
		if host != "edge.example.org" {
			t.Fatalf("unexpected resolve host: %q", host)
		}
		return "203.0.113.42", nil
	}

	gotHost, gotIP, err := mgr.PinProxyHost(context.Background())
	if err != nil {
		t.Fatalf("PinProxyHost failed: %v", err)
	}
	if gotHost != "edge.example.org" || gotIP != "203.0.113.42" {
		t.Fatalf("got (%q, %q)", gotHost, gotIP)
	}

	hostsBytes, err := os.ReadFile(paths.EtcHosts)
	if err != nil {
		t.Fatal(err)
	}
	hostsStr := string(hostsBytes)
	if strings.Contains(hostsStr, "9.9.9.9 edge.example.org") {
		t.Fatalf("stale entry not removed:\n%s", hostsStr)
	}
	if !strings.Contains(hostsStr, "1.1.1.1 other.edge.example.org") {
		t.Fatalf("unrelated host entry was removed:\n%s", hostsStr)
	}
	if !strings.Contains(hostsStr, "203.0.113.42 edge.example.org") {
		t.Fatalf("new entry missing:\n%s", hostsStr)
	}

	outIP, err := os.ReadFile(paths.XrayOutIPFile)
	if err != nil || strings.TrimSpace(string(outIP)) != "203.0.113.42" {
		t.Fatalf("unexpected xray_out_ip: %q err=%v", string(outIP), err)
	}
}

func TestAutostartAndLogs(t *testing.T) {
	paths := newTestPaths(t)
	runner := newFakeRunner()
	mgr := NewManager(paths, runner, nil, nil, firewall.New(runner, paths))

	if mgr.IsAutostartEnabled() {
		t.Fatal("expected autostart disabled initially")
	}
	if err := mgr.EnableAutostart(); err != nil {
		t.Fatal(err)
	}
	if !mgr.IsAutostartEnabled() {
		t.Fatal("expected autostart enabled")
	}
	if err := mgr.DisableAutostart(); err != nil {
		t.Fatal(err)
	}
	if mgr.IsAutostartEnabled() {
		t.Fatal("expected autostart disabled after disable")
	}

	// Missing log returns empty string
	if txt, err := mgr.ReadTail(150); err != nil || txt != "" {
		t.Fatalf("expected empty tail for missing file, got %q err=%v", txt, err)
	}

	var b strings.Builder
	for i := 1; i <= 200; i++ {
		b.WriteString("line-" + strconv.Itoa(i) + "\r\n")
	}
	if err := os.WriteFile(paths.XrayErrorLog, []byte(b.String()), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.XrayLog, []byte("tmp log"), 0o644); err != nil {
		t.Fatal(err)
	}

	tail150, err := mgr.ReadTail(150)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(tail150, "line-50\r\n") || !strings.Contains(tail150, "line-51") || !strings.Contains(tail150, "line-200") {
		t.Fatalf("unexpected tail 150 boundaries")
	}

	tail120, err := mgr.ReadTailSanitized(120)
	if err != nil {
		t.Fatal(err)
	}
	if strings.Contains(tail120, "\r") || !strings.Contains(tail120, "line-81") {
		t.Fatalf("unexpected sanitized tail 120")
	}

	if err := mgr.ClearLogs(); err != nil {
		t.Fatal(err)
	}
	st1, _ := os.Stat(paths.XrayErrorLog)
	st2, _ := os.Stat(paths.XrayLog)
	if st1.Size() != 0 || st2.Size() != 0 {
		t.Fatalf("expected both logs truncated, got sizes %d, %d", st1.Size(), st2.Size())
	}

	// Legacy fallback: when /tmp/xray-error.log is absent, ReadTail falls back to /data/xray/logs/error.log
	_ = os.Remove(paths.XrayErrorLog)
	if err := os.WriteFile(paths.XrayLegacyErrorLog, []byte("legacy-line-1\nlegacy-line-2\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	legacyTail, err := mgr.ReadTail(10)
	if err != nil || !strings.Contains(legacyTail, "legacy-line-2") {
		t.Fatalf("expected legacy fallback log, got %q err=%v", legacyTail, err)
	}

	// Config override: active log.error in XrayConfigJSON takes priority
	customLog := filepath.Join(filepath.Dir(paths.XrayLog), "custom-xray.log")
	if err := os.WriteFile(customLog, []byte("custom-config-log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(paths.XrayErrorLog, []byte("default-tmp-log\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgWithLog := `{"log":{"error":` + strconv.Quote(customLog) + `}}`
	if err := os.WriteFile(paths.XrayConfigJSON, []byte(cfgWithLog), 0o644); err != nil {
		t.Fatal(err)
	}
	cfgTail, err := mgr.ReadTail(10)
	if err != nil || strings.TrimSpace(cfgTail) != "custom-config-log" {
		t.Fatalf("expected config log.error priority, got %q err=%v", cfgTail, err)
	}

	// ClearLogs truncates config log.error, tmp error log, legacy error log, and xray.log
	_ = os.WriteFile(paths.XrayLog, []byte("xray-std-log"), 0o644)
	if err := mgr.ClearLogs(); err != nil {
		t.Fatal(err)
	}
	for _, p := range []string{customLog, paths.XrayErrorLog, paths.XrayLegacyErrorLog, paths.XrayLog} {
		st, err := os.Stat(p)
		if err != nil || st.Size() != 0 {
			t.Fatalf("expected %s truncated to 0, st=%v err=%v", p, st, err)
		}
	}
}

func TestStartSync_FullSuccessAndTunFailure(t *testing.T) {
	paths := newTestPaths(t)
	vlessCfg := `{"outbounds":[{"protocol":"vless","settings":{"vnext":[{"address":"proxy.test","port":443}]}}]}`
	_ = os.WriteFile(paths.XrayConfigJSON, []byte(vlessCfg), 0o644)
	_ = os.WriteFile(paths.TTLValueFile, []byte("65"), 0o644)
	_ = config.TouchFile(paths.XrayStoppedFlag)

	runner := newFakeRunner()
	// Make iptables -D fail on second call so deleteRuleLoop exits cleanly, and -C fail so rules get added.
	runner.runFn = func(name string, args []string) error {
		for _, a := range args {
			if a == "-D" || a == "-C" || a == "del" {
				return os.ErrNotExist
			}
		}
		return nil
	}

	mgr := NewManager(paths, runner, nil, nil, firewall.New(runner, paths))
	mgr.DefaultRouteWait = 50 * time.Millisecond
	mgr.XrayBootDelay = 10 * time.Millisecond
	mgr.TunWaitTimeout = 50 * time.Millisecond
	mgr.TunWaitInterval = 10 * time.Millisecond
	mgr.StopKillDelay = 5 * time.Millisecond
	mgr.HasDefaultRoute = func(ctx context.Context) bool { return true }
	mgr.ResolveHost = func(ctx context.Context, host string) (string, error) { return "198.51.100.7", nil }
	mgr.KillByMatch = func(substrings ...string) (int, error) { return 0, nil }
	mgr.InterfaceExists = func(iface string) bool { return iface == "tun0" }

	if err := mgr.StartSync(context.Background()); err != nil {
		t.Fatalf("StartSync failed: %v", err)
	}

	// /tmp/xray_stopped must be removed
	if config.FileExists(paths.XrayStoppedFlag) {
		t.Fatal("expected xray_stopped removed")
	}
	// Lock directory must be cleaned up after StartSync finishes
	if config.FileExists(paths.XrayStartLock) {
		t.Fatal("expected xray_start.lock cleaned up")
	}

	// Verify xray.bin launched with RLIMIT_NOFILE=32768, GOGC=25, GOMEMLIMIT=72MiB
	var foundXray, foundHev bool
	for _, c := range runner.calls {
		if c.kind == "detached" && c.name == paths.XrayBin {
			foundXray = true
			if c.opts.NoFileLimit != 32768 {
				t.Fatalf("expected NoFileLimit=32768, got %d", c.opts.NoFileLimit)
			}
			envJoined := strings.Join(c.opts.Env, ";")
			if !strings.Contains(envJoined, "GOGC=25") || !strings.Contains(envJoined, "GOMEMLIMIT=72MiB") {
				t.Fatalf("expected GOGC=25 and GOMEMLIMIT=72MiB in env, got %q", envJoined)
			}
		}
		if c.kind == "detached" && c.name == paths.HevTunBin {
			foundHev = true
			if c.opts.StdoutPath != paths.HevLog || !c.opts.AppendOutput {
				t.Fatalf("expected hev logging append to %s, got %+v", paths.HevLog, c.opts)
			}
		}
	}
	if !foundXray || !foundHev {
		t.Fatalf("expected both xray (%v) and hev (%v) detached starts", foundXray, foundHev)
	}

	// Verify XRAYOUT bypass rule for resolved proxy IP and TTL rule applied
	if !runner.hasCall("run", "iptables", "-A XRAYOUT -d 198.51.100.7 -j RETURN") {
		t.Fatal("expected XRAYOUT proxy IP RETURN rule")
	}
	if !runner.hasCall("run", "iptables", "--ttl-set 65") {
		t.Fatal("expected TTL 65 rule applied")
	}

	wlog, _ := os.ReadFile(paths.WatchdogLog)
	if !strings.Contains(string(wlog), "OUTPUT + XRAYDNS AKTIF (proxy=198.51.100.7)") {
		t.Fatalf("expected watchdog log entry, got %q", string(wlog))
	}

	// Now test tun0 failure path: should clean XRAYOUT & XRAYDNS and log error
	runner2 := newFakeRunner()
	runner2.runFn = runner.runFn
	mgr2 := NewManager(paths, runner2, nil, nil, firewall.New(runner2, paths))
	mgr2.DefaultRouteWait = 20 * time.Millisecond
	mgr2.XrayBootDelay = 5 * time.Millisecond
	mgr2.TunWaitTimeout = 30 * time.Millisecond
	mgr2.TunWaitInterval = 10 * time.Millisecond
	mgr2.StopKillDelay = 5 * time.Millisecond
	mgr2.HasDefaultRoute = func(ctx context.Context) bool { return true }
	mgr2.ResolveHost = func(ctx context.Context, host string) (string, error) { return "198.51.100.7", nil }
	mgr2.KillByMatch = func(substrings ...string) (int, error) { return 0, nil }
	mgr2.InterfaceExists = func(iface string) bool { return false }

	if err := mgr2.StartSync(context.Background()); err != nil {
		t.Fatalf("StartSync (tun fail) returned unexpected error: %v", err)
	}
	if !runner2.hasCall("run", "iptables", "-t mangle -X XRAYOUT") {
		t.Fatal("expected XRAYOUT cleaned when tun0 fails")
	}
	wlog2, _ := os.ReadFile(paths.WatchdogLog)
	if !strings.Contains(string(wlog2), "tun0 kalkmadi") {
		t.Fatalf("expected tun0 failure logged, got %q", string(wlog2))
	}
}

func TestStartLock_LiveVsStale(t *testing.T) {
	paths := newTestPaths(t)
	runner := newFakeRunner()
	mgr := NewManager(paths, runner, nil, nil, firewall.New(runner, paths))

	// Simulate live lock held by another PID
	if err := os.MkdirAll(paths.XrayStartLock, 0o755); err != nil {
		t.Fatal(err)
	}
	_ = os.WriteFile(filepath.Join(paths.XrayStartLock, "pid"), []byte("4242\n"), 0o644)

	alive := true
	mgr.IsPIDAliveFunc = func(pid int) bool { return alive && pid == 4242 }

	if !mgr.IsStartLocked() {
		t.Fatal("expected IsStartLocked=true for live PID")
	}
	if _, ok := mgr.acquireStartLock(); ok {
		t.Fatal("expected acquireStartLock=false while live PID holds lock")
	}

	// Simulate stale lock (PID dead) -> should reclaim cleanly
	alive = false
	if mgr.IsStartLocked() {
		t.Fatal("expected IsStartLocked=false for dead PID")
	}
	release, ok := mgr.acquireStartLock()
	if !ok {
		t.Fatal("expected acquireStartLock=true after stale lock")
	}
	if !mgr.IsStartLocked() {
		t.Fatal("expected IsStartLocked=true while held in-process")
	}
	release()
	if mgr.IsStartLocked() {
		t.Fatal("expected IsStartLocked=false after release")
	}
}

func TestStartAsyncRestartStopAndStatus(t *testing.T) {
	paths := newTestPaths(t)
	runner := newFakeRunner()
	runner.outputFn = func(name string, args []string) ([]byte, error) {
		return []byte("-A PREROUTING -j XRAY\n"), nil
	}

	mgr := NewManager(paths, runner, nil, nil, firewall.New(runner, paths))
	mgr.HTTPStartWait = 50 * time.Millisecond
	mgr.DefaultRouteWait = 10 * time.Millisecond
	mgr.XrayBootDelay = 5 * time.Millisecond
	mgr.TunWaitTimeout = 20 * time.Millisecond
	mgr.TunWaitInterval = 5 * time.Millisecond
	mgr.StopKillDelay = 5 * time.Millisecond
	mgr.HasDefaultRoute = func(ctx context.Context) bool { return true }
	mgr.KillByMatch = func(substrings ...string) (int, error) { return 1, nil }

	var xrayUp, hevUp, tunUp bool
	var stateMu sync.Mutex
	mgr.IsXrayRunningFunc = func() bool { stateMu.Lock(); defer stateMu.Unlock(); return xrayUp }
	mgr.IsHevRunningFunc = func() bool { stateMu.Lock(); defer stateMu.Unlock(); return hevUp }
	mgr.InterfaceExists = func(iface string) bool { stateMu.Lock(); defer stateMu.Unlock(); return tunUp }

	// Already running -> immediate "Xray baslatildi"
	stateMu.Lock()
	xrayUp, hevUp, tunUp = true, true, true
	stateMu.Unlock()
	_ = mgr.EnableAutostart()

	msg, err := mgr.StartAsync(context.Background())
	if err != nil || msg != "Xray baslatildi" {
		t.Fatalf("expected 'Xray baslatildi', got %q err=%v", msg, err)
	}

	// Status JSON schema check
	st := mgr.GetStatus(context.Background())
	raw, _ := json.Marshal(st)
	if string(raw) != `{"ok":true,"xray":true,"tun":true,"tproxy":true,"autostart":true}` {
		t.Fatalf("unexpected status JSON: %s", string(raw))
	}

	// Stop sets xray_stopped, flushes XRAY, deletes tun0
	if err := mgr.Stop(context.Background()); err != nil {
		t.Fatalf("Stop failed: %v", err)
	}
	if !config.FileExists(paths.XrayStoppedFlag) {
		t.Fatal("expected xray_stopped touched on Stop")
	}
	if !runner.hasCall("run", "iptables", "-t nat -F XRAY") {
		t.Fatal("expected nat XRAY flushed on Stop")
	}

	// StartTun & StopTun
	stateMu.Lock()
	hevUp, tunUp = true, true
	stateMu.Unlock()
	if err := mgr.StartTun(context.Background()); err != nil {
		t.Fatalf("StartTun failed: %v", err)
	}
	if !runner.hasCall("run", "ip", "route replace default dev tun0 table 100") {
		t.Fatal("expected table 100 route restored on StartTun")
	}
	if err := mgr.StopTun(context.Background()); err != nil {
		t.Fatalf("StopTun failed: %v", err)
	}

	// RestartAsync when xray stays down during wait -> "Xray baslatiliyor..."
	stateMu.Lock()
	xrayUp = false
	stateMu.Unlock()
	msg, err = mgr.RestartAsync(context.Background())
	if err != nil || msg != "Xray baslatiliyor..." {
		t.Fatalf("expected 'Xray baslatiliyor...', got %q err=%v", msg, err)
	}
	// Give background goroutine a moment to exit before TempDir cleanup
	time.Sleep(100 * time.Millisecond)
}

func TestGetStatus_SinglePassProcScan(t *testing.T) {
	paths := newTestPaths(t)
	runner := newFakeRunner()
	runner.outputFn = func(name string, args []string) ([]byte, error) {
		return []byte("-A PREROUTING -j XRAY\n"), nil
	}

	// Populate fake /proc with xray.bin and hev-socks5-tunnel (no test hooks on IsXrayRunningFunc/IsHevRunningFunc)
	_ = os.MkdirAll(filepath.Join(paths.ProcDir, "2001"), 0o755)
	_ = os.WriteFile(filepath.Join(paths.ProcDir, "2001", "cmdline"),
		[]byte("/data/xray/bin/xray.bin\x00-config\x00/data/xray/config.json\x00"), 0o644)
	_ = os.MkdirAll(filepath.Join(paths.ProcDir, "2002"), 0o755)
	_ = os.WriteFile(filepath.Join(paths.ProcDir, "2002", "cmdline"),
		[]byte("/data/xray/bin/hev-socks5-tunnel\x00/data/xray/tun_config.yml\x00"), 0o644)

	mgr := NewManager(paths, runner, platform.NewProcFS(paths.ProcDir), nil, firewall.New(runner, paths))
	tunExists := true
	mgr.InterfaceExists = func(iface string) bool { return tunExists && iface == "tun0" }
	_ = mgr.EnableAutostart()

	st := mgr.GetStatus(context.Background())
	if !st.OK || !st.Xray || !st.Tun || !st.TProxy || !st.Autostart {
		t.Fatalf("expected all true in single-pass GetStatus, got %+v", st)
	}

	// Remove xray PID; hev-socks5-tunnel with /data/xray/tun_config.yml must NOT trigger Xray=true
	_ = os.RemoveAll(filepath.Join(paths.ProcDir, "2001"))
	st2 := mgr.GetStatus(context.Background())
	if st2.Xray || !st2.Tun {
		t.Fatalf("expected xray=false tun=true when only hev runs, got %+v", st2)
	}

	// Interface tun0 down -> Tun=false even though hev process exists
	tunExists = false
	st3 := mgr.GetStatus(context.Background())
	if st3.Tun {
		t.Fatalf("expected tun=false when tun0 absent, got %+v", st3)
	}
}
