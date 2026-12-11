package daemon

import (
	"context"
	"io"
	"os"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

const (
	defaultRAMCleanInterval   = 60 * time.Second
	defaultLogTrimThreshold   = 204800 // 200 KB
	defaultLogTrimKeepBytes   = 102400 // 100 KB
	defaultLowMemThresholdKB  = 65536  // 64 MB
)

// UnusedKernelModules are best-effort unloaded on startup to reclaim RAM (mirrors ram_clean.sh).
var UnusedKernelModules = []string{"btmtk_uart", "bluetooth", "gps_drv"}

// RAMCleaner replaces /data/xray/ram_clean.sh with native Go log trimming and conditional page cache drops.
type RAMCleaner struct {
	paths  config.Paths
	runner platform.CmdRunner
	proc   *platform.ProcFS
	sys    *platform.SysFS

	// Configurable overrides for testing.
	Interval          time.Duration
	LogTrimThreshold  int64
	LogTrimKeepBytes  int64
	LowMemThresholdKB int64
	DropCachesFunc    func() error
}

// NewRAMCleaner creates a RAMCleaner worker.
func NewRAMCleaner(paths config.Paths, runner platform.CmdRunner, proc *platform.ProcFS, sys *platform.SysFS) *RAMCleaner {
	if runner == nil {
		runner = platform.NewOSRunner()
	}
	if proc == nil {
		proc = platform.NewProcFS(paths.ProcDir)
	}
	if sys == nil {
		sys = platform.NewSysFS(paths.SysDir, paths.ProcDir)
	}
	return &RAMCleaner{
		paths:             paths,
		runner:            runner,
		proc:              proc,
		sys:               sys,
		Interval:          defaultRAMCleanInterval,
		LogTrimThreshold:  defaultLogTrimThreshold,
		LogTrimKeepBytes:  defaultLogTrimKeepBytes,
		LowMemThresholdKB: defaultLowMemThresholdKB,
	}
}

func (r *RAMCleaner) Name() string { return "ram_cleaner" }

// Run unloads unused kernel modules once (best-effort) and executes Tick every 60s.
func (r *RAMCleaner) Run(ctx context.Context) {
	_ = platform.UnloadModules(ctx, r.runner, UnusedKernelModules...)

	interval := r.Interval
	if interval <= 0 {
		interval = defaultRAMCleanInterval
	}

	r.Tick(ctx)

	ticker := time.NewTicker(interval)
	defer ticker.Stop()

	for {
		select {
		case <-ctx.Done():
			return
		case <-ticker.C:
			r.Tick(ctx)
		}
	}
}

// Tick trims any of the 6 tracked log files exceeding 200KB down to the last 100KB,
// and drops page caches when MemAvailable < 65536 KB.
func (r *RAMCleaner) Tick(ctx context.Context) {
	if ctx.Err() != nil {
		return
	}

	threshold := r.LogTrimThreshold
	if threshold <= 0 {
		threshold = defaultLogTrimThreshold
	}
	keep := r.LogTrimKeepBytes
	if keep <= 0 {
		keep = defaultLogTrimKeepBytes
	}

	for _, logPath := range r.paths.TrimLogFiles() {
		if logPath == "" {
			continue
		}
		_ = trimLogFile(logPath, threshold, keep)
	}

	lowMem := r.LowMemThresholdKB
	if lowMem <= 0 {
		lowMem = defaultLowMemThresholdKB
	}

	if mi, err := r.proc.ReadMemInfo(); err == nil && mi.AvailableKB > 0 && mi.AvailableKB < lowMem {
		if r.DropCachesFunc != nil {
			_ = r.DropCachesFunc()
		} else if r.sys != nil {
			_ = r.sys.DropPageCaches()
		}
	}
}

func trimLogFile(path string, threshold, keep int64) error {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() || st.Size() <= threshold {
		return nil
	}
	f, err := os.Open(path)
	if err != nil {
		return err
	}
	offset := st.Size() - keep
	if offset < 0 {
		offset = 0
	}
	if _, err := f.Seek(offset, io.SeekStart); err != nil {
		_ = f.Close()
		return err
	}
	tailBytes, err := io.ReadAll(f)
	_ = f.Close()
	if err != nil {
		return err
	}
	return config.AtomicFileWrite(path, tailBytes, 0o644)
}
