package telemetry

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"sync"
	"sync/atomic"
	"testing"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

type stubRunner struct {
	outputFn func(ctx context.Context, name string, args ...string) ([]byte, error)
}

func (s *stubRunner) Run(ctx context.Context, name string, args ...string) error { return nil }
func (s *stubRunner) Output(ctx context.Context, name string, args ...string) ([]byte, error) {
	if s.outputFn != nil {
		return s.outputFn(ctx, name, args...)
	}
	return nil, nil
}
func (s *stubRunner) CombinedOutput(ctx context.Context, name string, args ...string) ([]byte, error) {
	return nil, nil
}
func (s *stubRunner) RunWithInput(ctx context.Context, stdin []byte, env []string, replaceEnv bool, name string, args ...string) ([]byte, error) {
	return nil, nil
}
func (s *stubRunner) StartDetached(name string, args []string, opts platform.StartOptions) (int, error) {
	return 0, nil
}

func writeFile(t *testing.T, p, content string) {
	t.Helper()
	if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
		t.Fatalf("mkdir %s: %v", p, err)
	}
	if err := os.WriteFile(p, []byte(content), 0o644); err != nil {
		t.Fatalf("write %s: %v", p, err)
	}
}

func TestParseSignalParity(t *testing.T) {
	// 1. Full 5G + 4G CA sample
	d := platform.ParseDevInfo(`
PLMN: 28601
network_type_str: 5G+(NSA)
CURRENTBAND: 3+7+20
CURRENTBAND_5G: 78+1
bandwidth_5G: 100+40
bandwidth: 20+20+10
RSRP_5G: -82
RSRP: -95
SINR_5G: 18.5
SINR: 12
RSRQ_5G: -9
RSRQ: -12
nr_rank: 4
lte_rank: 2
PCI_5G: 501+502
PCI: 101+102+103
module_type: MT6890
DL_MCS_5G: 24
UL_MCS_5G: 16
download_flow: 1536.5
upload_flow: 210.2
mon_download_flow: 45120
mon_only_upload_flow: 3200
`)
	s := ParseSignal(d)
	if s.Operator != "Turkcell" || s.PLMN != "28601" || s.MCC != "286" || s.MNC != "01" {
		t.Errorf("operator/plmn mismatch: %+v", s)
	}
	if s.NetType != "5G+(NSA)" || s.RSRP != -82 || s.SINR != 18.5 || s.RSRQ != -9 {
		t.Errorf("5G signal mismatch: %+v", s)
	}
	if s.Band4G != "3+7+20" || s.Band5G != "78+1" || s.LTECA != 3 || s.NRCA != 2 {
		t.Errorf("CA mismatch: %+v", s)
	}
	if s.BW5 != "100+40" || s.BW4 != "20+20+10" || s.BW5Total != 140 {
		t.Errorf("BW mismatch: %+v", s)
	}
	if s.NRRank != 4 || s.LTERank != 2 || s.PCI5 != "501+502" || s.PCI4 != "101+102+103" {
		t.Errorf("rank/pci mismatch: %+v", s)
	}
	if s.Module != "MT6890" || s.DLMCS != "24" || s.ULMCS != "16" {
		t.Errorf("module/mcs mismatch: %+v", s)
	}
	if s.DayDLMB != 1536.5 || s.DayULMB != 210.2 || s.MonDLMB != 45120 || s.MonULMB != 3200 {
		t.Errorf("flow counters mismatch: %+v", s)
	}

	// 2. PLMN fallback to NCGI[:5] + 4G fallback when 5G absent
	d2 := platform.ParseDevInfo(`
PLMN: ?
NCGI: 2860212345678
RSRP: -98
SINR: 9.2
RSRQ: -11
DL_MCS: 15
UL_MCS: 10
`)
	s2 := ParseSignal(d2)
	if s2.Operator != "Vodafone TR" || s2.PLMN != "28602" || s2.MCC != "286" || s2.MNC != "02" {
		t.Errorf("NCGI fallback mismatch: %+v", s2)
	}
	if s2.RSRP != -98 || s2.SINR != 9.2 || s2.RSRQ != -11 || s2.DLMCS != "15" || s2.ULMCS != "10" {
		t.Errorf("4G fallback mismatch: %+v", s2)
	}

	// 3. TurkTelekom mapping
	s3 := ParseSignal(map[string]string{"PLMN": "28603"})
	if s3.Operator != "TurkTelekom" {
		t.Errorf("28603 operator = %q, want TurkTelekom", s3.Operator)
	}

	// 4. Empty map defaults
	empty := ParseSignal(map[string]string{})
	if empty.Operator != "-" || empty.NetType != "-" || empty.RSRP != -999 || empty.SINR != 0 || empty.RSRQ != -999 || empty.MCC != "???" || empty.MNC != "??" {
		t.Errorf("empty defaults mismatch: %+v", empty)
	}
}

func TestStatsCollectorDeltasAndJSONKeys(t *testing.T) {
	root := t.TempDir()
	procRoot := filepath.Join(root, "proc")
	sysRoot := filepath.Join(root, "sys")
	devInfo := filepath.Join(root, ".devinfo_module_data")

	writeFile(t, filepath.Join(sysRoot, "class/thermal/thermal_zone0/temp"), "48200\n")
	writeFile(t, filepath.Join(procRoot, "meminfo"),
		"MemTotal:       512000 kB\nMemFree:        102400 kB\nMemAvailable:   256000 kB\nBuffers:         20480 kB\nCached:          81920 kB\n")
	writeFile(t, filepath.Join(procRoot, "uptime"), "100.00 50.00\n")
	writeFile(t, filepath.Join(procRoot, "stat"), "cpu  1000 100 500 8000 400 0 0 0 0 0\n")
	writeFile(t, filepath.Join(sysRoot, "class/net/ccmni1/statistics/rx_bytes"), "1000000\n")
	writeFile(t, filepath.Join(sysRoot, "class/net/ccmni1/statistics/tx_bytes"), "200000\n")
	writeFile(t, devInfo, "PLMN: 28601\nCURRENTBAND_5G: 78\nbandwidth_5G: 100\nRSRP_5G: -80\n")

	paths := config.DefaultPaths()
	paths.ProcDir = procRoot
	paths.SysDir = sysRoot
	paths.DevInfoFile = devInfo

	col := NewStatsCollector(paths, platform.NewProcFS(procRoot), platform.NewSysFS(sysRoot, procRoot))

	// First sample: deltas must be 0
	s1 := col.Collect()
	if s1.Temp != 48 {
		t.Errorf("temp = %d, want 48", s1.Temp)
	}
	// Total = 512000/1024 = 500 MB; Used = (512000 - 102400 - 20480 - 81920)/1024 = 307200/1024 = 300 MB
	if s1.MemTotal != 500 || s1.MemUsed != 300 {
		t.Errorf("mem = %d/%d, want 300/500", s1.MemUsed, s1.MemTotal)
	}
	if s1.Uptime != 100 || s1.CPUPct != 0 || s1.DLBps != 0 || s1.ULBps != 0 {
		t.Errorf("first sample deltas should be 0: %+v", s1)
	}

	// Second sample 2 seconds later:
	// CPU delta: total +200 (user +50, sys +50, idle +100) => busy 100 / 200 = 50%
	// RX delta: +204800 bytes in 2000ms => 102400 B/s
	// TX delta: +40960 bytes in 2000ms => 20480 B/s
	writeFile(t, filepath.Join(procRoot, "uptime"), "102.00 51.00\n")
	writeFile(t, filepath.Join(procRoot, "stat"), "cpu  1050 100 550 8100 400 0 0 0 0 0\n")
	writeFile(t, filepath.Join(sysRoot, "class/net/ccmni1/statistics/rx_bytes"), "1204800\n")
	writeFile(t, filepath.Join(sysRoot, "class/net/ccmni1/statistics/tx_bytes"), "240960\n")

	s2 := col.Collect()
	if s2.CPUPct != 50 {
		t.Errorf("cpu_pct = %d, want 50", s2.CPUPct)
	}
	if s2.DLBps != 102400 || s2.ULBps != 20480 {
		t.Errorf("dl/ul = %d/%d, want 102400/20480", s2.DLBps, s2.ULBps)
	}

	// Verify exact JSON keys expected by UI
	raw, err := json.Marshal(s2)
	if err != nil {
		t.Fatalf("marshal stats: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal stats: %v", err)
	}
	expectedKeys := []string{
		"temp", "mem_total", "mem_used", "uptime", "cpu_pct", "dl_bps", "ul_bps",
		"operator", "net_type", "rsrp", "sinr", "rsrq", "plmn", "mcc", "mnc",
		"band_4g", "band_5g", "bw5", "bw4", "bw5_total", "nr_ca", "lte_ca",
		"nr_rank", "lte_rank", "pci5", "pci4", "module", "dl_mcs", "ul_mcs",
		"day_dl_mb", "day_ul_mb", "mon_dl_mb", "mon_ul_mb",
	}
	for _, k := range expectedKeys {
		if _, ok := m[k]; !ok {
			t.Errorf("missing JSON key %q in stats output: %s", k, string(raw))
		}
	}

	// Concurrent Collect calls must be race-free
	var wg sync.WaitGroup
	for i := 0; i < 8; i++ {
		wg.Add(1)
		go func() {
			defer wg.Done()
			_ = col.Collect()
		}()
	}
	wg.Wait()
}

func TestFormatUptime(t *testing.T) {
	cases := []struct {
		sec  int64
		want string
	}{
		{0, "0dk"},
		{59, "0dk"},
		{600, "10dk"},
		{3600, "1s 0dk"},
		{3*3600 + 15*60 + 20, "3s 15dk"},
		{2*86400 + 4*3600 + 5*60, "2g 4s 5dk"},
	}
	for _, tc := range cases {
		if got := FormatUptime(tc.sec); got != tc.want {
			t.Errorf("FormatUptime(%d) = %q, want %q", tc.sec, got, tc.want)
		}
	}
}

func TestInfoCollectorParityAndVersionCache(t *testing.T) {
	root := t.TempDir()
	procRoot := filepath.Join(root, "proc")
	sysRoot := filepath.Join(root, "sys")
	xrayBin := filepath.Join(root, "xray.bin")
	autostartFlag := filepath.Join(root, "autostart")

	writeFile(t, xrayBin, "binary-v1")
	writeFile(t, autostartFlag, "")
	writeFile(t, filepath.Join(sysRoot, "class/thermal/thermal_zone0/temp"), "51900\n")
	writeFile(t, filepath.Join(procRoot, "uptime"), "90125.50 100.00\n") // 1g 1s 2dk
	writeFile(t, filepath.Join(procRoot, "loadavg"), "0.42 0.35 0.28 1/95 1234\n")
	writeFile(t, filepath.Join(procRoot, "meminfo"),
		"MemTotal:       512000 kB\nMemFree:        102400 kB\nMemAvailable:   262144 kB\nBuffers:         10240 kB\nCached:          92160 kB\nSwapTotal:      131072 kB\nSwapFree:        98304 kB\n")

	// Fake xray.bin process at PID 2345
	writeFile(t, filepath.Join(procRoot, "2345/cmdline"), "/data/xray/bin/xray.bin\x00run\x00-config\x00/data/xray/config.json\x00")
	writeFile(t, filepath.Join(procRoot, "2345/status"), "Name:\txray.bin\nVmRSS:\t   25600 kB\n")
	writeFile(t, filepath.Join(procRoot, "2345/limits"), "Limit                     Soft Limit           Hard Limit           Units\nMax open files            32768                32768                files\n")
	writeFile(t, filepath.Join(procRoot, "2345/fd/0"), "")
	writeFile(t, filepath.Join(procRoot, "2345/fd/1"), "")
	writeFile(t, filepath.Join(procRoot, "2345/fd/2"), "")

	// Fake x28panel process at PID 1111
	writeFile(t, filepath.Join(procRoot, "1111/cmdline"), "/data/x28panel/x28panel\x00-addr\x00:5000,:2017\x00")
	writeFile(t, filepath.Join(procRoot, "1111/status"), "Name:\tx28panel\nVmRSS:\t    8704 kB\n")

	var verCalls int32
	verOutput := "Xray 25.1.30 (Xray, Penetrates Everything.) Custom\n"
	runner := &stubRunner{
		outputFn: func(ctx context.Context, name string, args ...string) ([]byte, error) {
			atomic.AddInt32(&verCalls, 1)
			return []byte(verOutput), nil
		},
	}

	paths := config.DefaultPaths()
	paths.ProcDir = procRoot
	paths.SysDir = sysRoot
	paths.XrayBin = xrayBin
	paths.AutostartFlag = autostartFlag

	col := NewInfoCollector(paths, platform.NewProcFS(procRoot), platform.NewSysFS(sysRoot, procRoot), runner)
	col.kernelInfoFn = func() (string, string) { return "4.14.186", "aarch64" }
	col.diskUsageFn = func(p string) (platform.DiskStat, error) {
		if p == paths.DataMount {
			return platform.DiskStat{TotalBytes: 200 << 20, UsedBytes: 50 << 20, FreeBytes: 150 << 20, UsedPct: 25}, nil
		}
		return platform.DiskStat{TotalBytes: 256 << 20, UsedBytes: 12 << 20, FreeBytes: 244 << 20, UsedPct: 5}, nil
	}
	col.getIPv4CIDRFn = func(iface string) (string, error) {
		if iface == "br0" {
			return "192.168.70.1/24", nil
		}
		return "10.20.30.40/32", nil
	}
	col.ifaceExistsFn = func(iface string) bool { return iface == "tun0" }

	info := col.Collect(context.Background())

	if info.Device != "ZLT X28 5G" || info.Kernel != "4.14.186" || info.Arch != "aarch64" {
		t.Errorf("device/kernel/arch mismatch: %+v", info)
	}
	if info.Uptime != "1g 1s 2dk" || info.Temp != 51 || info.Load != "0.42 0.35 0.28" {
		t.Errorf("uptime/temp/load mismatch: %+v", info)
	}
	if info.MemTotal != 500 || info.MemUsed != 300 || info.MemAvail != 256 || info.SwapTotal != 128 || info.SwapUsed != 32 {
		t.Errorf("memory mismatch: %+v", info)
	}
	if info.DiskData != "50.0M / 200.0M (25%)" || info.DiskTmp != "12.0M / 256.0M (5%)" {
		t.Errorf("disk mismatch: data=%q tmp=%q", info.DiskData, info.DiskTmp)
	}
	if info.LANIP != "192.168.70.1/24" || info.WANIP != "10.20.30.40/32" || info.Tun != "Aktif" {
		t.Errorf("network mismatch: %+v", info)
	}
	if info.XrayVer != "25.1.30" || info.XrayPID != "2345" || info.XrayRSS != 25.0 || info.XrayFDs != 3 || info.XrayFDLimit != 32768 {
		t.Errorf("xray proc mismatch: %+v", info)
	}
	if info.PanelRSS != 8.5 || !info.Autostart {
		t.Errorf("panel/autostart mismatch: %+v", info)
	}

	// Verify xray_ver is cached across repeated Collect calls
	for i := 0; i < 4; i++ {
		again := col.Collect(context.Background())
		if again.XrayVer != "25.1.30" {
			t.Fatalf("cached xray_ver = %q, want 25.1.30", again.XrayVer)
		}
	}
	if got := atomic.LoadInt32(&verCalls); got != 1 {
		t.Fatalf("xray.bin version called %d times, want 1 (cached)", got)
	}

	// Replace xray.bin (different size/mtime) -> cache invalidates automatically
	verOutput = "Xray 25.3.1 (Xray, Penetrates Everything.)\n"
	writeFile(t, xrayBin, "binary-v2-larger")
	future := time.Now().Add(2 * time.Second)
	_ = os.Chtimes(xrayBin, future, future)

	refreshed := col.Collect(context.Background())
	if refreshed.XrayVer != "25.3.1" {
		t.Errorf("refreshed xray_ver = %q, want 25.3.1", refreshed.XrayVer)
	}
	if got := atomic.LoadInt32(&verCalls); got != 2 {
		t.Errorf("xray.bin version calls after upgrade = %d, want 2", got)
	}

	// Verify all 23 JSON keys exist
	raw, err := json.Marshal(info)
	if err != nil {
		t.Fatalf("marshal SystemInfo: %v", err)
	}
	var m map[string]any
	if err := json.Unmarshal(raw, &m); err != nil {
		t.Fatalf("unmarshal SystemInfo: %v", err)
	}
	expectedKeys := []string{
		"device", "kernel", "arch", "uptime", "temp", "load",
		"mem_total", "mem_used", "mem_avail", "swap_used", "swap_total",
		"disk_data", "disk_tmp", "lan_ip", "wan_ip", "tun",
		"xray_ver", "xray_pid", "xray_rss", "xray_fds", "xray_fd_limit",
		"panel_rss", "autostart",
	}
	for _, k := range expectedKeys {
		if _, ok := m[k]; !ok {
			t.Errorf("missing JSON key %q in info output: %s", k, string(raw))
		}
	}
}

func TestInfoCollectorSinglePassPanelFallback(t *testing.T) {
	root := t.TempDir()
	procRoot := filepath.Join(root, "proc")
	sysRoot := filepath.Join(root, "sys")

	writeFile(t, filepath.Join(procRoot, "uptime"), "60.00 10.00\n")
	writeFile(t, filepath.Join(procRoot, "loadavg"), "0.10 0.10 0.10 1/20 10\n")
	writeFile(t, filepath.Join(procRoot, "meminfo"), "MemTotal: 102400 kB\nMemFree: 51200 kB\n")
	// Only panel_any ("/tmp/x28panel-v2") exists, no "x28panel/x28panel" and no xray.bin
	writeFile(t, filepath.Join(procRoot, "900/cmdline"), "/tmp/x28panel-v2\x00-addr\x00:5050\x00")
	writeFile(t, filepath.Join(procRoot, "900/status"), "Name:\tx28panel-v2\nVmRSS:\t   10240 kB\n")

	paths := config.DefaultPaths()
	paths.ProcDir = procRoot
	paths.SysDir = sysRoot
	paths.XrayBin = filepath.Join(root, "missing-xray")
	paths.AutostartFlag = filepath.Join(root, "missing-autostart")

	col := NewInfoCollector(paths, platform.NewProcFS(procRoot), platform.NewSysFS(sysRoot, procRoot), &stubRunner{})
	col.kernelInfoFn = func() (string, string) { return "4.19.205", "aarch64" }
	col.diskUsageFn = func(p string) (platform.DiskStat, error) { return platform.DiskStat{}, os.ErrNotExist }
	col.getIPv4CIDRFn = func(iface string) (string, error) { return "", os.ErrNotExist }
	col.ifaceExistsFn = func(iface string) bool { return false }

	info := col.Collect(context.Background())
	if info.XrayPID != "-" || info.XrayRSS != 0 {
		t.Fatalf("expected absent xray, got pid=%q rss=%v", info.XrayPID, info.XrayRSS)
	}
	if info.PanelRSS != 10.0 {
		t.Fatalf("PanelRSS = %v, want 10.0 from panel_any fallback", info.PanelRSS)
	}
}
