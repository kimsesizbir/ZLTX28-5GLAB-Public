package modem

import (
	"fmt"
	"os"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
)

// DefaultCooldownSec is the minimum interval (in seconds) enforced between
// radio-resetting modem operations to prevent ZLT X28 http.cgi SIGABRT crashes
// and baseband chip asserts that trigger full device reboots.
const DefaultCooldownSec int64 = 20

// CooldownError is returned when a radio-resetting operation is attempted before
// the mandatory cooldown window has elapsed.
type CooldownError struct {
	Remaining int64
}

// Error returns the exact Turkish UI message expected by the panel frontend.
func (e *CooldownError) Error() string {
	rem := e.Remaining
	if rem < 1 {
		rem = 1
	}
	return fmt.Sprintf("Modem yeniden baglaniyor, %d sn sonra tekrar deneyin", rem)
}

// IsRadioResetAction reports whether the given band.cgi action resets the modem
// radio and therefore requires cooldown protection.
func IsRadioResetAction(action string) bool {
	switch action {
	case "set_lte", "set_nr", "set_mode", "reset", "register", "lock_cell", "unlock_cell", "auto_op":
		return true
	default:
		return false
	}
}

// Cooldown enforces a minimum delay between radio-resetting operations using
// both an in-process mutex/timestamp and the shared uptime stamp file
// (/tmp/band_cgi.last) for cross-process coordination with legacy CGI scripts.
type Cooldown struct {
	mu          sync.Mutex
	filePath    string
	proc        *platform.ProcFS
	minInterval int64
	lastSec     int64
	hasLast     bool
	nowFn       func() int64
}

// NewCooldown creates a Cooldown guard backed by filePath and /proc/uptime.
// If minIntervalSec <= 0, DefaultCooldownSec (20s) is used.
func NewCooldown(filePath string, proc *platform.ProcFS, minIntervalSec int64) *Cooldown {
	if filePath == "" {
		filePath = config.DefaultPaths().BandCooldownFile
	}
	if proc == nil {
		proc = platform.DefaultProcFS()
	}
	if minIntervalSec <= 0 {
		minIntervalSec = DefaultCooldownSec
	}
	c := &Cooldown{
		filePath:    filePath,
		proc:        proc,
		minInterval: minIntervalSec,
	}
	c.nowFn = c.readUptimeSec
	return c
}

// Acquire checks whether at least minInterval seconds have elapsed since the
// previous radio-resetting operation (consulting both in-memory state and the
// uptime stamp file). If allowed, it atomically records the current uptime and
// returns nil; otherwise it returns *CooldownError.
func (c *Cooldown) Acquire() error {
	c.mu.Lock()
	defer c.mu.Unlock()

	now := c.nowFn()

	var last int64
	hasLast := c.hasLast
	if hasLast {
		last = c.lastSec
	}

	if fileLast, ok := c.readLastFile(); ok {
		if !hasLast || fileLast > last {
			last = fileLast
			hasLast = true
		}
	}

	if hasLast {
		elapsed := now - last
		if elapsed < c.minInterval {
			rem := c.minInterval - elapsed
			if rem > c.minInterval {
				rem = c.minInterval
			}
			return &CooldownError{Remaining: rem}
		}
	}

	c.lastSec = now
	c.hasLast = true
	_ = config.AtomicWriteString(c.filePath, strconv.FormatInt(now, 10)+"\n", 0o644)
	return nil
}

func (c *Cooldown) readUptimeSec() int64 {
	if c.proc != nil {
		if up, err := c.proc.ReadUptime(); err == nil {
			return int64(up)
		}
	}
	return time.Now().Unix()
}

func (c *Cooldown) readLastFile() (int64, bool) {
	if c.filePath == "" {
		return 0, false
	}
	b, err := os.ReadFile(c.filePath)
	if err != nil {
		return 0, false
	}
	v, err := strconv.ParseInt(strings.TrimSpace(string(b)), 10, 64)
	if err != nil {
		return 0, false
	}
	return v, true
}
