package daemon

import (
	"context"
	"log"
	"runtime/debug"
	"sync"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/firewall"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/xray"
)

// Worker represents a background daemon task managed by Supervisor.
type Worker interface {
	Name() string
	Run(ctx context.Context)
}

// WorkerFunc adapts a plain function into a Worker.
type WorkerFunc struct {
	WorkerName string
	Fn         func(ctx context.Context)
}

func (w WorkerFunc) Name() string            { return w.WorkerName }
func (w WorkerFunc) Run(ctx context.Context) { w.Fn(ctx) }

// Supervisor runs background workers concurrently with context cancellation and panic recovery.
type Supervisor struct {
	mu             sync.Mutex
	workers        []Worker
	logf           func(format string, args ...any)
	panicBackoff   time.Duration
	maxPanicRestarts int
	wg             sync.WaitGroup
}

// NewSupervisor creates a Supervisor with optional custom logger and initial workers.
func NewSupervisor(logf func(format string, args ...any), workers ...Worker) *Supervisor {
	if logf == nil {
		logf = log.Printf
	}
	return &Supervisor{
		workers:          append([]Worker(nil), workers...),
		logf:             logf,
		panicBackoff:     2 * time.Second,
		maxPanicRestarts: 5,
	}
}

// NewDefaultSupervisor builds a Supervisor wired with the three canonical ZLT X28 daemons:
// boot_autostart, watchdog, and ram_cleaner.
func NewDefaultSupervisor(
	paths config.Paths,
	runner platform.CmdRunner,
	proc *platform.ProcFS,
	sys *platform.SysFS,
	fw *firewall.Firewall,
	xrayMgr *xray.Manager,
) *Supervisor {
	return NewSupervisor(
		log.Printf,
		NewBootAutostart(paths, proc, xrayMgr),
		NewWatchdog(paths, proc, fw, xrayMgr),
		NewRAMCleaner(paths, runner, proc, sys),
	)
}

// Add registers an additional Worker before Start is called.
func (s *Supervisor) Add(w Worker) {
	if w == nil {
		return
	}
	s.mu.Lock()
	s.workers = append(s.workers, w)
	s.mu.Unlock()
}

// SetLicenseValid propagates a license gate to the workers that can
// (re)start Xray (boot_autostart, watchdog). Nil means ungated.
func (s *Supervisor) SetLicenseValid(fn func() bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for _, w := range s.workers {
		switch worker := w.(type) {
		case *BootAutostart:
			worker.LicenseValid = fn
		case *Watchdog:
			worker.LicenseValid = fn
		}
	}
}

// Start launches all registered workers in background goroutines.
func (s *Supervisor) Start(ctx context.Context) {
	s.mu.Lock()
	snapshot := append([]Worker(nil), s.workers...)
	s.mu.Unlock()

	for _, w := range snapshot {
		worker := w
		s.wg.Add(1)
		go func() {
			defer s.wg.Done()
			s.runProtected(ctx, worker)
		}()
	}
}

// Wait blocks until all worker goroutines launched by Start have exited.
func (s *Supervisor) Wait() {
	s.wg.Wait()
}

// Run starts all workers and waits until ctx is canceled and all workers exit.
func (s *Supervisor) Run(ctx context.Context) {
	s.Start(ctx)
	s.Wait()
}

func (s *Supervisor) runProtected(ctx context.Context, w Worker) {
	panics := 0
	for {
		panicked := false
		func() {
			defer func() {
				if r := recover(); r != nil {
					panicked = true
					s.logf("daemon: worker %q panicked: %v\n%s", w.Name(), r, debug.Stack())
				}
			}()
			w.Run(ctx)
		}()

		if !panicked || ctx.Err() != nil {
			return
		}
		panics++
		if s.maxPanicRestarts > 0 && panics >= s.maxPanicRestarts {
			s.logf("daemon: worker %q reached max panic restarts (%d), stopping", w.Name(), s.maxPanicRestarts)
			return
		}
		sleepCtx(ctx, s.panicBackoff)
		if ctx.Err() != nil {
			return
		}
	}
}

func sleepCtx(ctx context.Context, d time.Duration) {
	if d <= 0 {
		return
	}
	t := time.NewTimer(d)
	defer t.Stop()
	select {
	case <-ctx.Done():
	case <-t.C:
	}
}
