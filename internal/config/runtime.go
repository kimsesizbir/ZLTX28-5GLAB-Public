package config

import (
	"os"
	"runtime/debug"
	"strings"
)

const (
	// DefaultListenAddrs matches deploy/modem/data/x28panel/run.sh (-addr :5000,:2017).
	DefaultListenAddrs = ":5000,:2017"
	// DefaultDocRoot is the default static web root on the modem.
	DefaultDocRoot = "/data/www"
	// DefaultGOGC matches run.sh tuning when GOGC env var is unset.
	DefaultGOGC = 25
	// DefaultMemLimit matches run.sh tuning (24MiB) when GOMEMLIMIT env var is unset.
	DefaultMemLimit int64 = 24 << 20
)

// RuntimeConfig holds process-level HTTP and daemon flags.
type RuntimeConfig struct {
	ListenAddrs []string
	DocRoot     string
	NoDaemon    bool
	EmbedUI     bool
}

// DefaultRuntimeConfig returns the default runtime configuration.
func DefaultRuntimeConfig() RuntimeConfig {
	return RuntimeConfig{
		ListenAddrs: ParseListenAddrs(DefaultListenAddrs),
		DocRoot:     DefaultDocRoot,
		NoDaemon:    false,
		EmbedUI:     false,
	}
}

// ParseListenAddrs splits a comma-separated listen address list into cleaned addresses.
// If raw yields no non-empty addresses, DefaultListenAddrs is returned.
func ParseListenAddrs(raw string) []string {
	parts := strings.Split(raw, ",")
	addrs := make([]string, 0, len(parts))
	for _, p := range parts {
		a := strings.TrimSpace(p)
		if a != "" {
			addrs = append(addrs, a)
		}
	}
	if len(addrs) == 0 {
		return ParseListenAddrs(DefaultListenAddrs)
	}
	return addrs
}

// ApplyRuntimeTuning applies default GOGC=25 and GOMEMLIMIT=24MiB ONLY if the
// corresponding environment variables are unset. This preserves explicit tuning
// from run.sh or operator overrides (fixing legacy main.go overriding run.sh).
func ApplyRuntimeTuning() (appliedGOGC bool, appliedMemLimit bool) {
	return applyRuntimeTuning(os.Getenv, debug.SetGCPercent, debug.SetMemoryLimit)
}

func applyRuntimeTuning(
	getenv func(string) string,
	setGC func(int) int,
	setMem func(int64) int64,
) (appliedGOGC bool, appliedMemLimit bool) {
	if strings.TrimSpace(getenv("GOGC")) == "" {
		setGC(DefaultGOGC)
		appliedGOGC = true
	}
	if strings.TrimSpace(getenv("GOMEMLIMIT")) == "" {
		setMem(DefaultMemLimit)
		appliedMemLimit = true
	}
	return appliedGOGC, appliedMemLimit
}
