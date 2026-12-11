package daemon

import (
	"bytes"
	"context"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/firewall"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/xray"
)

type stubRunner struct {
	mu      sync.Mutex
	calls   []string
	runFn   func(name string, args []string) error
	startFn func(name string, args []string, opts platform.StartOptions) (int, error)
}

func (s *stubRunner) Run(ctx context.Context, name string, args ...string) error {
	s.mu.Lock()
	s.calls = append(s.calls, name+" "+strings.Join(args, " "))
	fn := s.runFn
	s.mu.Unlock()
	if fn != nil {
		return fn(name, args)
	}
	return nil
}

func (s *stubRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	s.mu.Lock()
	s.calls = append(s.calls, name+" "+strings.Join(args, " "))
	s.mu.Unlock()
	return nil, nil
}

func (s *stubRunner) CombinedOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return s.Output(ctx, name, args...)
}

func (s *stubRunner) RunWithInput(ctx context.Context, stdin []byte, env []string, replaceEnv bool, name string, args ...string) ([]byte, error) {
	return nil, nil
}

func (s *stubRunner) StartDetached(name string, args []string, opts platform.StartOptions) (int, error) {
	s.mu.Lock()
	s.calls = append(s.calls, "DETACHED "+name+" "+strings.Join(args, " "))
	fn := s.startFn
	s.mu.Unlock()
	if fn != nil {
		return fn(name, args, opts)
	}
	return 999, nil
}

func (s *stubRunner) hasCall(sub string) bool {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, c := range s.calls {
		if strings.Contains(c, sub) {
			return true
		}
	}
	return false
}

func makeDaemonPaths(t *testing.T) config.Paths {
	t.Helper()
	dir := t.TempDir()
	p := config.DefaultPaths()
	p.XrayConfigJSON = filepath.Join(dir, "xray", "config.json")
	p.XrayErrorLog = filepath.Join(dir, "xray", "logs", "error.log")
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
	p.PanelLog = filepath.Join(dir, "tmp", "x28panel.log")
	p.EtcHosts = filepath.Join(dir, "etc", "hosts")
	p.EtcTZ = filepath.Join(dir, "etc", "TZ")
	p.ProcDir = filepath.Join(dir, "proc")
	p.SysDir = filepath.Join(dir, "sys")

	_ = os.MkdirAll(filepath.Join(dir, "xray", "logs"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "tmp"), 0o755)
	_ = os.MkdirAll(filepath.Join(dir, "etc"), 0o755)
	_ = os.MkdirAll(p.ProcDir, 0o755)
	_ = os.MkdirAll(p.SysDir, 0o755)
	return p
}

func TestSupervisor_PanicRecoveryAndCancel(t *testing.T) {
	var runs atomic.Int32
	sup := NewSupervisor(func(format string, args ...any) {})
	sup.panicBackoff = 10 * time.Millisecond
	sup.maxPanicRestarts = 3

	sup.Add(WorkerFunc{
		WorkerName: "panicker",
		Fn: func(ctx context.Context) {
			n := runs.Add(1)
			if n == 1 {
				panic("boom")
			}
			<-ctx.Done()
		},
	})

	ctx, cancel := context.WithCancel(context.Background())
	sup.Start(ctx)

	deadline := time.Now().Add(500 * time.Millisecond)
	for runs.Load() < 2 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	if runs.Load() < 2 {
		t.Fatalf("expected worker restarted after panic, runs=%d", runs.Load())
	}

	cancel()
	sup.Wait()
}

func TestBootAutostart(t *testing.T) {
	// Case 1: autostart disabled -> creates /tmp/xray_stopped
	paths := makeDaemonPaths(t)
	runner := &stubRunner{}
	fw := firewall.New(runner, paths)
	xm := xray.NewManager(paths, runner, nil, nil, fw)
	xm.IsXrayRunningFunc = func() bool { return false }

	ba := NewBootAutostart(paths, nil, xm)
	ba.GraceSeconds = 0.05
	ba.ReadUptime = func() (float64, error) { return 0.04, nil }
	ba.Run(context.Background())

	if !config.FileExists(paths.XrayStoppedFlag) {
		t.Fatal("expected xray_stopped created when autostart flag absent")
	}

	// Case 2: autostart enabled & xray not running -> calls StartSync
	paths2 := makeDaemonPaths(t)
	_ = config.TouchFile(paths2.AutostartFlag)
	runner2 := &stubRunner{
		runFn: func(name string, args []string) error {
			for _, a := range args {
				if a == "-D" || a == "-C" || a == "del" {
					return os.ErrNotExist
				}
			}
			return nil
		},
	}
	fw2 := firewall.New(runner2, paths2)
	xm2 := xray.NewManager(paths2, runner2, nil, nil, fw2)
	xm2.DefaultRouteWait = 10 * time.Millisecond
	xm2.XrayBootDelay = 5 * time.Millisecond
	xm2.TunWaitTimeout = 10 * time.Millisecond
	xm2.TunWaitInterval = 5 * time.Millisecond
	xm2.StopKillDelay = 5 * time.Millisecond
	xm2.HasDefaultRoute = func(ctx context.Context) bool { return true }
	xm2.KillByMatch = func(substrings ...string) (int, error) { return 0, nil }
	xm2.InterfaceExists = func(iface string) bool { return true }
	xm2.IsXrayRunningFunc = func() bool { return false }

	ba2 := NewBootAutostart(paths2, nil, xm2)
	ba2.GraceSeconds = 25
	ba2.ReadUptime = func() (float64, error) { return 30.0, nil } // past grace
	ba2.Run(context.Background())

	if !runner2.hasCall("DETACHED " + paths2.XrayBin) {
		t.Fatal("expected xray started by BootAutostart")
	}
}

func TestWatchdog_TickScenarios(t *testing.T) {
	paths := makeDaemonPaths(t)
	_ = os.WriteFile(paths.TTLValueFile, []byte("65"), 0o644)

	runner := &stubRunner{
		runFn: func(name string, args []string) error {
			// Pretend chains exist (-S succeeds), rules missing (-C fails), delete stops (-D fails)
			for _, a := range args {
				if a == "-C" || a == "-D" || a == "del" {
					return os.ErrNotExist
				}
			}
			return nil
		},
	}
	fw := firewall.New(runner, paths)
	xm := xray.NewManager(paths, runner, nil, nil, fw)
	xm.DefaultRouteWait = 10 * time.Millisecond
	xm.XrayBootDelay = 5 * time.Millisecond
	xm.TunWaitTimeout = 10 * time.Millisecond
	xm.TunWaitInterval = 5 * time.Millisecond
	xm.StopKillDelay = 5 * time.Millisecond
	xm.HasDefaultRoute = func(ctx context.Context) bool { return true }
	xm.KillByMatch = func(substrings ...string) (int, error) { return 0, nil }

	xrayAlive := true
	tunUp := true
	xm.IsXrayRunningFunc = func() bool { return xrayAlive }
	xm.InterfaceExists = func(iface string) bool { return tunUp }

	wd := NewWatchdog(paths, nil, fw, xm)
	wd.RestartPostDelay = 5 * time.Millisecond
	wd.InterfaceExists = func(iface string) bool { return tunUp }

	// Scenario 1: /tmp/xray_stopped exists -> detaches OUTPUT rules and skips restart
	_ = config.TouchFile(paths.XrayStoppedFlag)
	xrayAlive = false
	wd.Tick(context.Background())
	if runner.hasCall("DETACHED " + paths.XrayBin) {
		t.Fatal("watchdog must not restart xray when xray_stopped exists")
	}
	if !runner.hasCall("-t mangle -D OUTPUT -j XRAYOUT") {
		t.Fatal("watchdog must detach XRAYOUT when xray_stopped exists")
	}

	// Scenario 2: xray_stopped removed, xray alive, tun0 up -> ensures TTL, TProxy, XRAYOUT, XRAYDNS
	_ = config.RemoveFile(paths.XrayStoppedFlag)
	xrayAlive = true
	tunUp = true
	wd.Tick(context.Background())
	if !runner.hasCall("--ttl-set 65") {
		t.Fatal("watchdog must ensure TTL rule")
	}
	if !runner.hasCall("-t nat -I PREROUTING 1 -j XRAY") {
		t.Fatal("watchdog must re-add TProxy rule")
	}
	if !runner.hasCall("-t mangle -I OUTPUT 1 -j XRAYOUT") {
		t.Fatal("watchdog must re-add XRAYOUT when tun0 is up")
	}
	if !runner.hasCall("-t nat -I OUTPUT 1 -j XRAYDNS") {
		t.Fatal("watchdog must re-add XRAYDNS when tun0 is up")
	}

	// Scenario 3: xray dead -> restarts xray & logs to watchdog.log
	xrayAlive = false
	wd.Tick(context.Background())
	if !runner.hasCall("DETACHED " + paths.XrayBin) {
		t.Fatal("watchdog must restart dead xray")
	}
	wlog, _ := os.ReadFile(paths.WatchdogLog)
	if !strings.Contains(string(wlog), "Xray oldu, yeniden baslatiliyor") {
		t.Fatalf("expected restart logged in watchdog.log, got %q", string(wlog))
	}
}

func TestRAMCleaner_TrimAndDropCaches(t *testing.T) {
	paths := makeDaemonPaths(t)

	// Create 250KB error.log (should trim to 100KB) and 50KB hev.log (should remain untouched)
	bigPayload := append(bytes.Repeat([]byte("A"), 150*1024), bytes.Repeat([]byte("B"), 100*1024)...)
	if err := os.WriteFile(paths.XrayErrorLog, bigPayload, 0o644); err != nil {
		t.Fatal(err)
	}
	smallPayload := bytes.Repeat([]byte("S"), 50*1024)
	if err := os.WriteFile(paths.HevLog, smallPayload, 0o644); err != nil {
		t.Fatal(err)
	}

	// Fake /proc/meminfo with MemAvailable < 65536 KB
	meminfo := "MemTotal:       262144 kB\nMemFree:         12000 kB\nMemAvailable:    40000 kB\n"
	if err := os.WriteFile(filepath.Join(paths.ProcDir, "meminfo"), []byte(meminfo), 0o644); err != nil {
		t.Fatal(err)
	}

	runner := &stubRunner{}
	proc := platform.NewProcFS(paths.ProcDir)
	sys := platform.NewSysFS(paths.SysDir, paths.ProcDir)

	var dropped atomic.Int32
	rc := NewRAMCleaner(paths, runner, proc, sys)
	rc.DropCachesFunc = func() error {
		dropped.Add(1)
		return nil
	}
	rc.Interval = time.Hour

	ctx, cancel := context.WithCancel(context.Background())
	done := make(chan struct{})
	go func() {
		rc.Run(ctx)
		close(done)
	}()

	// Wait briefly for initial Run() unload + Tick()
	deadline := time.Now().Add(500 * time.Millisecond)
	for dropped.Load() == 0 && time.Now().Before(deadline) {
		time.Sleep(10 * time.Millisecond)
	}
	cancel()
	<-done

	// Verify kernel modules unloaded
	if !runner.hasCall("rmmod btmtk_uart") || !runner.hasCall("rmmod bluetooth") || !runner.hasCall("rmmod gps_drv") {
		t.Fatalf("expected unused modules unloaded, calls=%v", runner.calls)
	}

	// Verify big log trimmed to exactly 100KB containing the tail 'B' bytes
	trimmed, err := os.ReadFile(paths.XrayErrorLog)
	if err != nil {
		t.Fatal(err)
	}
	if len(trimmed) != defaultLogTrimKeepBytes {
		t.Fatalf("expected trimmed size %d, got %d", defaultLogTrimKeepBytes, len(trimmed))
	}
	if !bytes.Equal(trimmed, bytes.Repeat([]byte("B"), defaultLogTrimKeepBytes)) {
		t.Fatal("expected last 100KB tail preserved")
	}

	// Verify small log untouched
	stSmall, _ := os.Stat(paths.HevLog)
	if stSmall.Size() != int64(len(smallPayload)) {
		t.Fatalf("expected small log untouched, got %d", stSmall.Size())
	}

	// Verify DropPageCaches was triggered when MemAvailable < 65536
	if dropped.Load() == 0 {
		t.Fatal("expected DropPageCaches called for low MemAvailable")
	}

	// Now raise MemAvailable >= 65536 -> DropPageCaches must NOT trigger
	highMem := "MemTotal:       262144 kB\nMemFree:        100000 kB\nMemAvailable:   120000 kB\n"
	_ = os.WriteFile(filepath.Join(paths.ProcDir, "meminfo"), []byte(highMem), 0o644)
	before := dropped.Load()
	rc.Tick(context.Background())
	if dropped.Load() != before {
		t.Fatal("DropPageCaches must NOT run when MemAvailable >= 65536")
	}
}
