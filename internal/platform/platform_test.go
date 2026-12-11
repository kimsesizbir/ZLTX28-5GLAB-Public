package platform

import (
	"context"
	"os"
	"path/filepath"
	"reflect"
	"strings"
	"testing"
	"time"
)

type stubRunner struct {
	calls [][]string
	out   map[string][]byte
	err   map[string]error
}

func (s *stubRunner) record(name string, args ...string) {
	call := append([]string{name}, args...)
	s.calls = append(s.calls, call)
}

func (s *stubRunner) key(name string, args ...string) string {
	return strings.Join(append([]string{name}, args...), " ")
}

func (s *stubRunner) Run(_ context.Context, name string, args ...string) error {
	s.record(name, args...)
	return s.err[s.key(name, args...)]
}

func (s *stubRunner) Output(_ context.Context, name string, args ...string) ([]byte, error) {
	s.record(name, args...)
	k := s.key(name, args...)
	return s.out[k], s.err[k]
}

func (s *stubRunner) CombinedOutput(_ context.Context, name string, args ...string) ([]byte, error) {
	s.record(name, args...)
	k := s.key(name, args...)
	return s.out[k], s.err[k]
}

func (s *stubRunner) RunWithInput(_ context.Context, _ []byte, _ []string, _ bool, name string, args ...string) ([]byte, error) {
	s.record(name, args...)
	k := s.key(name, args...)
	return s.out[k], s.err[k]
}

func (s *stubRunner) StartDetached(name string, args []string, _ StartOptions) (int, error) {
	s.record(name, args...)
	return 4242, nil
}

func TestParseMemInfoAndProcFS(t *testing.T) {
	memRaw := `MemTotal:         524288 kB
MemFree:          102400 kB
MemAvailable:     204800 kB
Buffers:           20480 kB
Cached:            81920 kB
SwapTotal:        131072 kB
SwapFree:          65536 kB
`
	mi := ParseMemInfo(memRaw)
	if mi.TotalMB() != 512 {
		t.Fatalf("TotalMB = %d, want 512", mi.TotalMB())
	}
	if mi.AvailableMB() != 200 {
		t.Fatalf("AvailableMB = %d, want 200", mi.AvailableMB())
	}
	// (524288 - 102400 - 20480 - 81920) / 1024 = 319488 / 1024 = 312
	if mi.UsedMB() != 312 {
		t.Fatalf("UsedMB = %d, want 312", mi.UsedMB())
	}
	if mi.SwapTotalMB() != 128 || mi.SwapUsedMB() != 64 {
		t.Fatalf("Swap = %d/%d, want 64/128", mi.SwapUsedMB(), mi.SwapTotalMB())
	}

	// Fake /proc directory test
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "meminfo"), []byte(memRaw), 0o644)
	_ = os.WriteFile(filepath.Join(root, "stat"), []byte("cpu  100 20 30 400 50 0 0 0\ncpu0 50 10 15 200 25\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "uptime"), []byte("12345.67 45678.90\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "loadavg"), []byte("0.15 0.25 0.35 1/120 999\n"), 0o644)

	// Fake PID 1234 (xray.bin) and PID 5678 (hev-socks5-tunnel)
	pid1 := filepath.Join(root, "1234")
	_ = os.MkdirAll(filepath.Join(pid1, "fd"), 0o755)
	_ = os.WriteFile(filepath.Join(pid1, "cmdline"), []byte("/data/xray/bin/xray.bin\x00-config\x00/data/xray/config.json\x00"), 0o644)
	_ = os.WriteFile(filepath.Join(pid1, "status"), []byte("Name:\txray.bin\nVmRSS:\t   20480 kB\n"), 0o644)
	_ = os.WriteFile(filepath.Join(pid1, "limits"), []byte("Limit Soft Limit Hard Limit Units\nMax open files            32768                32768                files\n"), 0o644)
	_ = os.WriteFile(filepath.Join(pid1, "fd", "0"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(pid1, "fd", "1"), nil, 0o644)
	_ = os.WriteFile(filepath.Join(pid1, "fd", "2"), nil, 0o644)

	pid2 := filepath.Join(root, "5678")
	_ = os.MkdirAll(pid2, 0o755)
	_ = os.WriteFile(filepath.Join(pid2, "cmdline"), []byte("/data/xray/bin/hev-socks5-tunnel\x00/data/xray/tun_config.yml\x00"), 0o644)

	pfs := NewProcFS(root)
	cpu, err := pfs.ReadCPUStat()
	if err != nil {
		t.Fatalf("ReadCPUStat: %v", err)
	}
	if cpu.Fields() != [5]int64{100, 20, 30, 400, 50} {
		t.Fatalf("CPU fields = %v", cpu.Fields())
	}
	up, err := pfs.ReadUptime()
	if err != nil || up < 12345.6 || up > 12345.7 {
		t.Fatalf("ReadUptime = %v, err=%v", up, err)
	}
	load, err := pfs.ReadLoadAvg()
	if err != nil || load != "0.15 0.25 0.35" {
		t.Fatalf("ReadLoadAvg = %q, err=%v", load, err)
	}

	pids, err := pfs.FindPIDsBySubstrings("xray", "-config")
	if err != nil || !reflect.DeepEqual(pids, []int{1234}) {
		t.Fatalf("FindPIDsBySubstrings(xray, -config) = %v, err=%v", pids, err)
	}
	xrayBinPids, err := pfs.FindPIDsByCmdline("xray.bin")
	if err != nil || !reflect.DeepEqual(xrayBinPids, []int{1234}) {
		t.Fatalf("FindPIDsByCmdline(xray.bin) = %v, err=%v", xrayBinPids, err)
	}
	hevPids, err := pfs.FindPIDsByCmdline("hev-socks5")
	if err != nil || !reflect.DeepEqual(hevPids, []int{5678}) {
		t.Fatalf("FindPIDsByCmdline(hev-socks5) = %v, err=%v", hevPids, err)
	}

	ps, err := pfs.ReadProcStats(1234)
	if err != nil {
		t.Fatalf("ReadProcStats: %v", err)
	}
	if ps.VmRSSKB != 20480 || ps.VmRSSMB != 20.0 || ps.FDCount != 3 || ps.FDLimit != 32768 {
		t.Fatalf("ProcStats = %+v", ps)
	}
}

func TestSysFS(t *testing.T) {
	sysRoot := t.TempDir()
	procRoot := t.TempDir()

	thermDir := filepath.Join(sysRoot, "class", "thermal", "thermal_zone0")
	_ = os.MkdirAll(thermDir, 0o755)
	_ = os.WriteFile(filepath.Join(thermDir, "temp"), []byte("47500\n"), 0o644)

	netDir := filepath.Join(sysRoot, "class", "net", "ccmni1", "statistics")
	_ = os.MkdirAll(netDir, 0o755)
	_ = os.WriteFile(filepath.Join(netDir, "rx_bytes"), []byte("12345678\n"), 0o644)
	_ = os.WriteFile(filepath.Join(netDir, "tx_bytes"), []byte("87654321\n"), 0o644)

	thpDir := filepath.Join(sysRoot, "kernel", "mm", "transparent_hugepage")
	_ = os.MkdirAll(thpDir, 0o755)

	vmDir := filepath.Join(procRoot, "sys", "vm")
	_ = os.MkdirAll(vmDir, 0o755)

	sfs := NewSysFS(sysRoot, procRoot)
	temp, err := sfs.ReadThermalTempC()
	if err != nil || temp != 47 {
		t.Fatalf("ReadThermalTempC = %d, err=%v", temp, err)
	}
	rx, tx, err := sfs.ReadNetBytes("ccmni1")
	if err != nil || rx != 12345678 || tx != 87654321 {
		t.Fatalf("ReadNetBytes = %d, %d, err=%v", rx, tx, err)
	}
	if err := sfs.SetTHPMadvise(); err != nil {
		t.Fatalf("SetTHPMadvise: %v", err)
	}
	thpData, _ := os.ReadFile(filepath.Join(thpDir, "enabled"))
	if strings.TrimSpace(string(thpData)) != "madvise" {
		t.Fatalf("THP = %q", string(thpData))
	}
	if err := sfs.DropPageCaches(); err != nil {
		t.Fatalf("DropPageCaches: %v", err)
	}
	dcData, _ := os.ReadFile(filepath.Join(vmDir, "drop_caches"))
	if strings.TrimSpace(string(dcData)) != "1" {
		t.Fatalf("drop_caches = %q", string(dcData))
	}
}

func TestParseDevInfoParity(t *testing.T) {
	sample := strings.Join([]string{
		"PLMN: 28601 \r",
		"PLMN: 99999\r", // duplicate key must be ignored (first line wins!)
		"CURRENTBAND: 3 + 7\r",
		"CURRENTBAND_5G: 78\r",
		"RSRP_5G: -85 \r",
		"network_type_str: 5G NSA\r",
		"colon_val: a:b : c\r",
		"malformed_line_without_colon",
		":leading_colon_ignored",
	}, "\n")

	m := ParseDevInfo(sample)
	if m["PLMN"] != "28601" {
		t.Fatalf("PLMN = %q, want 28601", m["PLMN"])
	}
	if m["CURRENTBAND"] != "3+7" {
		t.Fatalf("CURRENTBAND = %q, want 3+7", m["CURRENTBAND"])
	}
	if m["network_type_str"] != "5GNSA" {
		t.Fatalf("network_type_str = %q, want 5GNSA (spaces stripped like getsig.sh)", m["network_type_str"])
	}
	if m["colon_val"] != "a:b:c" {
		t.Fatalf("colon_val = %q, want a:b:c", m["colon_val"])
	}
	if _, ok := m[""]; ok {
		t.Fatalf("leading colon line should be ignored")
	}
}

func TestRouteParsingAndWait(t *testing.T) {
	routeWithDefault := "Iface\tDestination\tGateway\tFlags\tRefCnt\tUse\tMetric\tMask\tMTU\tWindow\tIRTT\n" +
		"ccmni1\t00000000\t0100A8C0\t0003\t0\t0\t0\t00000000\t0\t0\t0\n"
	if !ParseHasDefaultRoute(routeWithDefault) {
		t.Fatalf("expected default route detected")
	}

	routeNoDefault := "Iface\tDestination\tGateway\tFlags\n" +
		"br0\t0046A8C0\t00000000\t0001\n"
	if ParseHasDefaultRoute(routeNoDefault) {
		t.Fatalf("expected no default route")
	}

	if !ParseIPRouteHasDefault("default via 10.0.0.1 dev ccmni1\n192.168.70.0/24 dev br0\n") {
		t.Fatalf("ParseIPRouteHasDefault should be true")
	}

	calls := 0
	ok := waitDefaultRouteWithCheck(context.Background(), 200*time.Millisecond, 10*time.Millisecond, func(context.Context) bool {
		calls++
		return calls >= 3
	})
	if !ok || calls < 3 {
		t.Fatalf("waitDefaultRouteWithCheck ok=%v calls=%d", ok, calls)
	}
}

func TestSystemHelpers(t *testing.T) {
	ds := DiskStat{
		TotalBytes: 64 * 1024 * 1024,
		UsedBytes:  16 * 1024 * 1024,
		FreeBytes:  48 * 1024 * 1024,
		UsedPct:    25,
	}
	if got := ds.FormatDF(); got != "16.0M / 64.0M (25%)" {
		t.Fatalf("FormatDF = %q", got)
	}

	r := &stubRunner{out: map[string][]byte{}, err: map[string]error{}}
	if err := UnloadModules(context.Background(), r); err != nil {
		t.Fatalf("UnloadModules: %v", err)
	}
	wantCalls := [][]string{
		{"rmmod", "btmtk_uart"},
		{"rmmod", "bluetooth"},
		{"rmmod", "gps_drv"},
	}
	if !reflect.DeepEqual(r.calls, wantCalls) {
		t.Fatalf("UnloadModules calls = %v, want %v", r.calls, wantCalls)
	}

	if err := Reboot(context.Background(), r); err != nil {
		t.Fatalf("Reboot: %v", err)
	}
	if !reflect.DeepEqual(r.calls[len(r.calls)-1], []string{"reboot"}) {
		t.Fatalf("last call = %v, want [reboot]", r.calls[len(r.calls)-1])
	}

	rel, arch := KernelInfo()
	if rel == "" || arch == "" {
		t.Fatalf("KernelInfo = (%q, %q)", rel, arch)
	}
}

func TestFindPIDsMulti(t *testing.T) {
	root := t.TempDir()

	// Non-PID entries and edge-case names that must be skipped quickly
	_ = os.WriteFile(filepath.Join(root, "meminfo"), []byte("MemTotal: 1024 kB\n"), 0o644)
	_ = os.MkdirAll(filepath.Join(root, "self"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "0"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "0123"), 0o755)
	_ = os.MkdirAll(filepath.Join(root, "12abc"), 0o755)
	// PID with empty cmdline (kernel thread)
	_ = os.MkdirAll(filepath.Join(root, "2"), 0o755)
	_ = os.WriteFile(filepath.Join(root, "2", "cmdline"), nil, 0o644)

	mkProc := func(pid, cmdline string) {
		dir := filepath.Join(root, pid)
		_ = os.MkdirAll(dir, 0o755)
		_ = os.WriteFile(filepath.Join(dir, "cmdline"), []byte(cmdline), 0o644)
	}
	mkProc("500", "/data/xray/bin/xray.bin\x00-config\x00/data/xray/config.json\x00")
	mkProc("120", "/data/xray/bin/xray.bin\x00-config\x00/data/xray/config.json\x00")
	mkProc("310", "/data/xray/bin/hev-socks5-tunnel\x00/data/xray/tun_config.yml\x00")
	mkProc("77", "/data/x28panel/x28panel\x00-addr\x00:5000,:2017\x00")
	mkProc("88", "/tmp/x28panel-v2\x00-addr\x00:5050\x00")

	pfs := NewProcFS(root)
	got, err := pfs.FindPIDsMulti(map[string][]string{
		"xray":        {"xray", "-config"},
		"hev":         {"hev-socks5"},
		"panel_exact": {"x28panel/x28panel"},
		"panel_any":   {"x28panel"},
		"missing":     {"nonexistent-binary"},
		"empty":       {},
	})
	if err != nil {
		t.Fatalf("FindPIDsMulti: %v", err)
	}

	if !reflect.DeepEqual(got["xray"], []int{120, 500}) {
		t.Fatalf("xray PIDs = %v, want [120 500]", got["xray"])
	}
	if !reflect.DeepEqual(got["hev"], []int{310}) {
		t.Fatalf("hev PIDs = %v, want [310]", got["hev"])
	}
	if !reflect.DeepEqual(got["panel_exact"], []int{77}) {
		t.Fatalf("panel_exact PIDs = %v, want [77]", got["panel_exact"])
	}
	if !reflect.DeepEqual(got["panel_any"], []int{77, 88}) {
		t.Fatalf("panel_any PIDs = %v, want [77 88]", got["panel_any"])
	}
	if len(got["missing"]) != 0 {
		t.Fatalf("missing PIDs = %v, want empty", got["missing"])
	}
	if len(got["empty"]) != 0 {
		t.Fatalf("empty matcher PIDs = %v, want empty", got["empty"])
	}

	// Empty matcher map returns empty map cleanly
	emptyRes, err := pfs.FindPIDsMulti(nil)
	if err != nil || len(emptyRes) != 0 {
		t.Fatalf("FindPIDsMulti(nil) = %v, err=%v", emptyRes, err)
	}
}
