package telemetry

import (
	"context"
	"fmt"
	"math"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

// DeviceName is the static CPE model identifier reported by /info.cgi.
const DeviceName = "ZLT X28 5G"

// SystemInfo is the exact JSON payload returned by `/info.cgi` and `x28panel info`.
type SystemInfo struct {
	Device      string  `json:"device"`
	Kernel      string  `json:"kernel"`
	Arch        string  `json:"arch"`
	Uptime      string  `json:"uptime"`
	Temp        int64   `json:"temp"`
	Load        string  `json:"load"`
	MemTotal    int64   `json:"mem_total"`
	MemUsed     int64   `json:"mem_used"`
	MemAvail    int64   `json:"mem_avail"`
	SwapUsed    int64   `json:"swap_used"`
	SwapTotal   int64   `json:"swap_total"`
	DiskData    string  `json:"disk_data"`
	DiskTmp     string  `json:"disk_tmp"`
	LANIP       string  `json:"lan_ip"`
	WANIP       string  `json:"wan_ip"`
	Tun         string  `json:"tun"`
	XrayVer     string  `json:"xray_ver"`
	XrayPID     string  `json:"xray_pid"`
	XrayRSS     float64 `json:"xray_rss"`
	XrayFDs     int     `json:"xray_fds"`
	XrayFDLimit int64   `json:"xray_fd_limit"`
	PanelRSS    float64 `json:"panel_rss"`
	Autostart   bool    `json:"autostart"`
}

// InfoCollector collects ZLT X28 system, storage, network, and process metadata
// matching legacy /info.cgi 100%, while caching `xray.bin version` to avoid
// spawning xray on every request.
type InfoCollector struct {
	paths  config.Paths
	proc   *platform.ProcFS
	sys    *platform.SysFS
	runner platform.CmdRunner

	// Platform lookup hooks (defaulting to platform.* functions; overridable in tests).
	diskUsageFn   func(string) (platform.DiskStat, error)
	getIPv4CIDRFn func(string) (string, error)
	ifaceExistsFn func(string) bool
	kernelInfoFn  func() (string, string)
	selfPIDFn     func() int

	verMu       sync.Mutex
	cachedVer   string
	verCached   bool
	verModTime  time.Time
	verFileSize int64
}

// NewInfoCollector constructs an InfoCollector wired to paths, ProcFS, SysFS, and CmdRunner.
func NewInfoCollector(paths config.Paths, proc *platform.ProcFS, sys *platform.SysFS, runner platform.CmdRunner) *InfoCollector {
	def := config.DefaultPaths()
	if paths.LANIface == "" {
		paths.LANIface = def.LANIface
	}
	if paths.WANIface == "" {
		paths.WANIface = def.WANIface
	}
	if paths.TUNIface == "" {
		paths.TUNIface = def.TUNIface
	}
	if paths.DataMount == "" {
		paths.DataMount = def.DataMount
	}
	if paths.TmpMount == "" {
		paths.TmpMount = def.TmpMount
	}
	if paths.XrayBin == "" {
		paths.XrayBin = def.XrayBin
	}
	if proc == nil {
		proc = platform.NewProcFS(paths.ProcDir)
	}
	if sys == nil {
		sys = platform.NewSysFS(paths.SysDir, paths.ProcDir)
	}
	if runner == nil {
		runner = platform.NewOSRunner()
	}
	return &InfoCollector{
		paths:         paths,
		proc:          proc,
		sys:           sys,
		runner:        runner,
		diskUsageFn:   platform.DiskUsage,
		getIPv4CIDRFn: platform.GetIPv4CIDR,
		ifaceExistsFn: platform.InterfaceExists,
		kernelInfoFn:  platform.KernelInfo,
		selfPIDFn:     os.Getpid,
	}
}

// Collect gathers a complete SystemInfo snapshot.
func (c *InfoCollector) Collect(ctx context.Context) SystemInfo {
	kernel, arch := c.kernelInfoFn()
	up, _ := c.proc.ReadUptime()
	temp, _ := c.sys.ReadThermalTempC()
	load, _ := c.proc.ReadLoadAvg()
	mi, _ := c.proc.ReadMemInfo()

	var diskData, diskTmp string
	if ds, err := c.diskUsageFn(c.paths.DataMount); err == nil {
		diskData = ds.FormatDF()
	}
	if ds, err := c.diskUsageFn(c.paths.TmpMount); err == nil {
		diskTmp = ds.FormatDF()
	}

	lanIP := "-"
	if ip, err := c.getIPv4CIDRFn(c.paths.LANIface); err == nil && ip != "" {
		lanIP = ip
	}
	wanIP := "-"
	if ip, err := c.getIPv4CIDRFn(c.paths.WANIface); err == nil && ip != "" {
		wanIP = ip
	}

	tunStatus := "Kapali"
	if c.ifaceExistsFn(c.paths.TUNIface) {
		tunStatus = "Aktif"
	}

	xrayVer := c.getXrayVersion(ctx)

	foundPIDs, _ := c.proc.FindPIDsMulti(map[string][]string{
		"xray":        {"xray.bin"},
		"panel_exact": {"x28panel/x28panel"},
		"panel_any":   {"x28panel"},
	})

	xrayPID := "-"
	var xrayRSS float64
	var xrayFDs int
	var xrayFDLimit int64
	if pids := foundPIDs["xray"]; len(pids) > 0 {
		pid := pids[0]
		if ps, err := c.proc.ReadProcStats(pid); err == nil {
			xrayPID = strconv.Itoa(pid)
			xrayRSS = roundOneDecimal(ps.VmRSSMB)
			xrayFDs = ps.FDCount
			xrayFDLimit = ps.FDLimit
		}
	}

	var panelRSS float64
	if ps, ok := c.readPanelProcStats(foundPIDs); ok {
		panelRSS = roundOneDecimal(ps.VmRSSMB)
	}

	return SystemInfo{
		Device:      DeviceName,
		Kernel:      kernel,
		Arch:        arch,
		Uptime:      FormatUptime(int64(up)),
		Temp:        temp,
		Load:        load,
		MemTotal:    mi.TotalMB(),
		MemUsed:     mi.UsedMB(),
		MemAvail:    mi.AvailableMB(),
		SwapUsed:    mi.SwapUsedMB(),
		SwapTotal:   mi.SwapTotalMB(),
		DiskData:    diskData,
		DiskTmp:     diskTmp,
		LANIP:       lanIP,
		WANIP:       wanIP,
		Tun:         tunStatus,
		XrayVer:     xrayVer,
		XrayPID:     xrayPID,
		XrayRSS:     xrayRSS,
		XrayFDs:     xrayFDs,
		XrayFDLimit: xrayFDLimit,
		PanelRSS:    panelRSS,
		Autostart:   config.FileExists(c.paths.AutostartFlag),
	}
}

// FormatUptime formats uptime seconds into the exact Turkish shorthand used by
// legacy info.cgi: "Xg Ys Zdk", "Ys Zdk", or "Zdk".
func FormatUptime(sec int64) string {
	if sec < 0 {
		sec = 0
	}
	days := sec / 86400
	hours := (sec % 86400) / 3600
	mins := (sec % 3600) / 60
	switch {
	case days > 0:
		return fmt.Sprintf("%dg %ds %ddk", days, hours, mins)
	case hours > 0:
		return fmt.Sprintf("%ds %ddk", hours, mins)
	default:
		return fmt.Sprintf("%ddk", mins)
	}
}

func (c *InfoCollector) readPanelProcStats(foundPIDs map[string][]int) (platform.ProcStats, bool) {
	for _, key := range []string{"panel_exact", "panel_any"} {
		if pids := foundPIDs[key]; len(pids) > 0 {
			if ps, err := c.proc.ReadProcStats(pids[0]); err == nil {
				return ps, true
			}
		}
	}
	if c.selfPIDFn != nil {
		if pid := c.selfPIDFn(); pid > 0 {
			if ps, err := c.proc.ReadProcStats(pid); err == nil {
				return ps, true
			}
		}
	}
	return platform.ProcStats{}, false
}

func (c *InfoCollector) getXrayVersion(ctx context.Context) string {
	st, statErr := os.Stat(c.paths.XrayBin)

	c.verMu.Lock()
	if c.verCached {
		if statErr != nil {
			ver := c.cachedVer
			c.verMu.Unlock()
			return ver
		}
		if st.ModTime().Equal(c.verModTime) && st.Size() == c.verFileSize {
			ver := c.cachedVer
			c.verMu.Unlock()
			return ver
		}
	}
	c.verMu.Unlock()

	out, err := c.runner.Output(ctx, c.paths.XrayBin, "version")
	if err != nil {
		return "-"
	}
	ver := parseXrayVersion(string(out))
	if ver == "" {
		return "-"
	}

	c.verMu.Lock()
	c.cachedVer = ver
	c.verCached = true
	if statErr == nil {
		c.verModTime = st.ModTime()
		c.verFileSize = st.Size()
	}
	c.verMu.Unlock()
	return ver
}

// parseXrayVersion extracts the second whitespace-separated token from the first
// line of `xray.bin version` output (matching `awk 'NR==1{print $2}'`).
func parseXrayVersion(out string) string {
	firstLine := out
	if idx := strings.IndexByte(firstLine, '\n'); idx >= 0 {
		firstLine = firstLine[:idx]
	}
	fields := strings.Fields(firstLine)
	if len(fields) >= 2 {
		return fields[1]
	}
	return ""
}

func roundOneDecimal(v float64) float64 {
	return math.Round(v*10) / 10
}
