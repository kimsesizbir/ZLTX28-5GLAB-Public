package telemetry

import (
	"sync"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

// StatsSnapshot is the exact JSON payload returned by `/stats.cgi`.
type StatsSnapshot struct {
	Temp     int64 `json:"temp"`
	MemTotal int64 `json:"mem_total"`
	MemUsed  int64 `json:"mem_used"`
	Uptime   int64 `json:"uptime"`
	CPUPct   int64 `json:"cpu_pct"`
	DLBps    int64 `json:"dl_bps"`
	ULBps    int64 `json:"ul_bps"`
	SignalMetrics
}

// StatsCollector safely collects CPU usage %, WAN RX/TX throughput deltas,
// thermal/RAM/uptime metrics, and cellular SignalMetrics across concurrent HTTP requests.
type StatsCollector struct {
	paths config.Paths
	proc  *platform.ProcFS
	sys   *platform.SysFS

	mu       sync.Mutex
	prevRX   int64
	prevTX   int64
	prevMS   int64
	prevCPU  [5]int64
	havePrev bool
}

// NewStatsCollector constructs a StatsCollector wired to paths, ProcFS, and SysFS.
func NewStatsCollector(paths config.Paths, proc *platform.ProcFS, sys *platform.SysFS) *StatsCollector {
	if proc == nil {
		proc = platform.NewProcFS(paths.ProcDir)
	}
	if sys == nil {
		sys = platform.NewSysFS(paths.SysDir, paths.ProcDir)
	}
	if paths.WANIface == "" {
		paths.WANIface = config.DefaultPaths().WANIface
	}
	return &StatsCollector{
		paths: paths,
		proc:  proc,
		sys:   sys,
	}
}

// Collect reads current system and modem counters and computes CPU% and
// WAN interface (ccmni1) dl_bps/ul_bps deltas relative to the previous sample.
func (c *StatsCollector) Collect() StatsSnapshot {
	temp, _ := c.sys.ReadThermalTempC()
	mi, _ := c.proc.ReadMemInfo()
	up, _ := c.proc.ReadUptime()
	cpuStat, _ := c.proc.ReadCPUStat()
	rx, tx, _ := c.sys.ReadNetBytes(c.paths.WANIface)

	cpu := cpuStat.Fields()
	nowMS := int64(up * 1000)

	c.mu.Lock()
	var cpuPct, dl, ul int64
	if c.havePrev {
		var dt, oldT int64
		for i := 0; i < 5; i++ {
			dt += cpu[i]
			oldT += c.prevCPU[i]
		}
		dt -= oldT
		di := (cpu[3] - c.prevCPU[3]) + (cpu[4] - c.prevCPU[4])
		if dt > 0 {
			cpuPct = (dt - di) * 100 / dt
		}
		if cpuPct < 0 {
			cpuPct = 0
		}
		if cpuPct > 100 {
			cpuPct = 100
		}
		if d := nowMS - c.prevMS; d > 100 {
			dl = (rx - c.prevRX) * 1000 / d
			ul = (tx - c.prevTX) * 1000 / d
			if dl < 0 {
				dl = 0
			}
			if ul < 0 {
				ul = 0
			}
		}
	}
	c.prevRX, c.prevTX, c.prevMS, c.prevCPU, c.havePrev = rx, tx, nowMS, cpu, true
	c.mu.Unlock()

	return StatsSnapshot{
		Temp:          temp,
		MemTotal:      mi.TotalMB(),
		MemUsed:       mi.UsedMB(),
		Uptime:        int64(up),
		CPUPct:        cpuPct,
		DLBps:         dl,
		ULBps:         ul,
		SignalMetrics: ReadSignal(c.paths.DevInfoFile),
	}
}
