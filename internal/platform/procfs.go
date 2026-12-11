package platform

import (
	"bufio"
	"bytes"
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
)

// MemInfo represents parsed values (in kB) from /proc/meminfo.
type MemInfo struct {
	TotalKB     int64
	FreeKB      int64
	BuffersKB   int64
	CachedKB    int64
	AvailableKB int64
	SwapTotalKB int64
	SwapFreeKB  int64
}

// TotalMB returns total RAM in MiB.
func (m MemInfo) TotalMB() int64 { return m.TotalKB / 1024 }

// AvailableMB returns MemAvailable in MiB.
func (m MemInfo) AvailableMB() int64 { return m.AvailableKB / 1024 }

// UsedMB mirrors busybox `free` and legacy main.go/info.cgi:
// (MemTotal - MemFree - Buffers - Cached) / 1024.
func (m MemInfo) UsedMB() int64 {
	used := (m.TotalKB - m.FreeKB - m.BuffersKB - m.CachedKB) / 1024
	if used < 0 {
		return 0
	}
	return used
}

// SwapTotalMB returns total swap in MiB.
func (m MemInfo) SwapTotalMB() int64 { return m.SwapTotalKB / 1024 }

// SwapUsedMB returns used swap in MiB.
func (m MemInfo) SwapUsedMB() int64 {
	used := (m.SwapTotalKB - m.SwapFreeKB) / 1024
	if used < 0 {
		return 0
	}
	return used
}

// CPUStat holds the first 5 aggregate CPU jiffy counters from /proc/stat.
type CPUStat struct {
	User   int64
	Nice   int64
	System int64
	Idle   int64
	IOWait int64
}

// Fields returns the 5 counters in /proc/stat order.
func (c CPUStat) Fields() [5]int64 {
	return [5]int64{c.User, c.Nice, c.System, c.Idle, c.IOWait}
}

// Total returns the sum of all 5 CPU jiffy fields.
func (c CPUStat) Total() int64 {
	return c.User + c.Nice + c.System + c.Idle + c.IOWait
}

// IdleTotal returns Idle + IOWait jiffies.
func (c CPUStat) IdleTotal() int64 {
	return c.Idle + c.IOWait
}

// ProcStats holds per-process memory and file descriptor metrics from /proc/<pid>.
type ProcStats struct {
	PID     int
	VmRSSKB int64
	VmRSSMB float64
	FDCount int
	FDLimit int64
}

// ProcFS reads Linux /proc filesystem entries. Root defaults to "/proc".
type ProcFS struct {
	Root string
}

// NewProcFS returns a ProcFS rooted at root (or "/proc" if empty).
func NewProcFS(root string) *ProcFS {
	if root == "" {
		root = "/proc"
	}
	return &ProcFS{Root: root}
}

// DefaultProcFS returns a ProcFS pointing at "/proc".
func DefaultProcFS() *ProcFS {
	return NewProcFS("/proc")
}

// ReadMemInfo reads and parses <Root>/meminfo.
func (p *ProcFS) ReadMemInfo() (MemInfo, error) {
	b, err := os.ReadFile(filepath.Join(p.Root, "meminfo"))
	if err != nil {
		return MemInfo{}, err
	}
	return ParseMemInfo(string(b)), nil
}

// ParseMemInfo parses /proc/meminfo text into MemInfo.
func ParseMemInfo(content string) MemInfo {
	var m MemInfo
	sc := bufio.NewScanner(strings.NewReader(content))
	for sc.Scan() {
		ln := sc.Text()
		idx := strings.IndexByte(ln, ':')
		if idx <= 0 {
			continue
		}
		key := ln[:idx]
		fields := strings.Fields(ln[idx+1:])
		if len(fields) == 0 {
			continue
		}
		val, err := strconv.ParseInt(fields[0], 10, 64)
		if err != nil {
			continue
		}
		switch key {
		case "MemTotal":
			m.TotalKB = val
		case "MemFree":
			m.FreeKB = val
		case "Buffers":
			m.BuffersKB = val
		case "Cached":
			m.CachedKB = val
		case "MemAvailable":
			m.AvailableKB = val
		case "SwapTotal":
			m.SwapTotalKB = val
		case "SwapFree":
			m.SwapFreeKB = val
		}
	}
	return m
}

// ReadCPUStat reads and parses the aggregate "cpu" line from <Root>/stat.
func (p *ProcFS) ReadCPUStat() (CPUStat, error) {
	b, err := os.ReadFile(filepath.Join(p.Root, "stat"))
	if err != nil {
		return CPUStat{}, err
	}
	return ParseCPUStat(string(b))
}

// ParseCPUStat parses the first line of /proc/stat into its 5 core CPU fields.
func ParseCPUStat(content string) (CPUStat, error) {
	sc := bufio.NewScanner(strings.NewReader(content))
	if !sc.Scan() {
		return CPUStat{}, fmt.Errorf("platform: empty /proc/stat")
	}
	f := strings.Fields(sc.Text())
	if len(f) < 6 {
		return CPUStat{}, fmt.Errorf("platform: malformed /proc/stat line: %q", sc.Text())
	}
	var vals [5]int64
	for i := 0; i < 5; i++ {
		v, _ := strconv.ParseInt(f[i+1], 10, 64)
		vals[i] = v
	}
	return CPUStat{
		User:   vals[0],
		Nice:   vals[1],
		System: vals[2],
		Idle:   vals[3],
		IOWait: vals[4],
	}, nil
}

// ReadUptime reads <Root>/uptime and returns system uptime in seconds.
func (p *ProcFS) ReadUptime() (float64, error) {
	b, err := os.ReadFile(filepath.Join(p.Root, "uptime"))
	if err != nil {
		return 0, err
	}
	return ParseUptime(string(b))
}

// ParseUptime parses the first floating-point field of /proc/uptime.
func ParseUptime(content string) (float64, error) {
	f := strings.Fields(content)
	if len(f) == 0 {
		return 0, fmt.Errorf("platform: empty /proc/uptime")
	}
	return strconv.ParseFloat(f[0], 64)
}

// ReadLoadAvg reads <Root>/loadavg and returns the 1m/5m/15m load averages joined by spaces.
func (p *ProcFS) ReadLoadAvg() (string, error) {
	b, err := os.ReadFile(filepath.Join(p.Root, "loadavg"))
	if err != nil {
		return "", err
	}
	return ParseLoadAvg(string(b)), nil
}

// ParseLoadAvg extracts the first 3 fields from /proc/loadavg.
func ParseLoadAvg(content string) string {
	f := strings.Fields(content)
	if len(f) < 3 {
		return strings.Join(f, " ")
	}
	return f[0] + " " + f[1] + " " + f[2]
}

// ReadProcStats reads VmRSS, open FD count, and open-files soft limit for pid.
func (p *ProcFS) ReadProcStats(pid int) (ProcStats, error) {
	pidDir := filepath.Join(p.Root, strconv.Itoa(pid))
	if _, err := os.Stat(pidDir); err != nil {
		return ProcStats{}, err
	}
	st := ProcStats{PID: pid}

	if b, err := os.ReadFile(filepath.Join(pidDir, "status")); err == nil {
		st.VmRSSKB = ParseVmRSSKB(string(b))
		st.VmRSSMB = float64(st.VmRSSKB) / 1024.0
	}
	if fdDir, err := os.Open(filepath.Join(pidDir, "fd")); err == nil {
		if names, err := fdDir.Readdirnames(-1); err == nil {
			st.FDCount = len(names)
		}
		_ = fdDir.Close()
	}
	if b, err := os.ReadFile(filepath.Join(pidDir, "limits")); err == nil {
		st.FDLimit = ParseOpenFilesLimit(string(b))
	}
	return st, nil
}

// ParseVmRSSKB extracts the VmRSS value (in kB) from /proc/<pid>/status.
func ParseVmRSSKB(statusContent string) int64 {
	sc := bufio.NewScanner(strings.NewReader(statusContent))
	for sc.Scan() {
		ln := sc.Text()
		if strings.HasPrefix(ln, "VmRSS:") {
			f := strings.Fields(ln[len("VmRSS:"):])
			if len(f) > 0 {
				v, _ := strconv.ParseInt(f[0], 10, 64)
				return v
			}
		}
	}
	return 0
}

// ParseOpenFilesLimit extracts the soft "Max open files" limit from /proc/<pid>/limits.
func ParseOpenFilesLimit(limitsContent string) int64 {
	sc := bufio.NewScanner(strings.NewReader(limitsContent))
	for sc.Scan() {
		ln := sc.Text()
		if strings.Contains(ln, "open files") {
			f := strings.Fields(ln)
			// "Max open files <soft> <hard> files" -> index 3 is soft limit (matches awk $4)
			if len(f) >= 4 {
				v, _ := strconv.ParseInt(f[3], 10, 64)
				return v
			}
		}
	}
	return 0
}

// FindPIDsByCmdline returns all sorted PIDs whose /proc/<pid>/cmdline contains substr.
func (p *ProcFS) FindPIDsByCmdline(substr string) ([]int, error) {
	if substr == "" {
		return nil, nil
	}
	return p.FindPIDsBySubstrings(substr)
}

// FindPIDsBySubstrings returns all sorted PIDs whose /proc/<pid>/cmdline contains all
// given substrings in order (e.g. ("xray", "-config") mirrors `pgrep -f "xray.*-config"`
// without forking pgrep). Uses Readdirnames (zero lstat calls) and a reusable stack buffer.
func (p *ProcFS) FindPIDsBySubstrings(substrings ...string) ([]int, error) {
	needles := compileByteNeedles(substrings)
	if len(needles) == 0 {
		return nil, nil
	}
	var pids []int
	err := p.scanProcCmdlines(func(pid int, cmdline []byte) {
		if matchesOrderedByteNeedles(cmdline, needles) {
			pids = append(pids, pid)
		}
	})
	if err != nil {
		return nil, err
	}
	sort.Ints(pids)
	return pids, nil
}

// FindPIDsMulti scans <Root> in a single pass using Readdirnames (zero lstat calls)
// and a reusable stack buffer, returning sorted matching PIDs for each named matcher.
// Each matcher's substrings must appear in order within /proc/<pid>/cmdline.
func (p *ProcFS) FindPIDsMulti(matchers map[string][]string) (map[string][]int, error) {
	result := make(map[string][]int, len(matchers))
	if len(matchers) == 0 {
		return result, nil
	}

	type compiledMatcher struct {
		key     string
		needles [][]byte
	}
	compiled := make([]compiledMatcher, 0, len(matchers))
	for k, subs := range matchers {
		result[k] = nil
		if needles := compileByteNeedles(subs); len(needles) > 0 {
			compiled = append(compiled, compiledMatcher{key: k, needles: needles})
		}
	}
	if len(compiled) == 0 {
		return result, nil
	}

	err := p.scanProcCmdlines(func(pid int, cmdline []byte) {
		for i := range compiled {
			if matchesOrderedByteNeedles(cmdline, compiled[i].needles) {
				k := compiled[i].key
				result[k] = append(result[k], pid)
			}
		}
	})
	if err != nil {
		return nil, err
	}
	for k, pids := range result {
		if len(pids) > 1 {
			sort.Ints(pids)
			result[k] = pids
		}
	}
	return result, nil
}

func (p *ProcFS) scanProcCmdlines(fn func(pid int, cmdline []byte)) error {
	dir, err := os.Open(p.Root)
	if err != nil {
		return err
	}
	names, err := dir.Readdirnames(-1)
	_ = dir.Close()
	if err != nil {
		return err
	}

	var buf [1024]byte
	sep := string(os.PathSeparator)
	prefix := p.Root
	if !strings.HasSuffix(prefix, sep) {
		prefix += sep
	}
	suffix := sep + "cmdline"

	for _, name := range names {
		pid, ok := parsePositivePID(name)
		if !ok {
			continue
		}
		f, err := os.Open(prefix + name + suffix)
		if err != nil {
			continue
		}
		n, _ := f.Read(buf[:])
		_ = f.Close()
		if n <= 0 {
			continue
		}
		cmdline := buf[:n]
		for i := 0; i < n; i++ {
			if cmdline[i] == 0 {
				cmdline[i] = ' '
			}
		}
		fn(pid, cmdline)
	}
	return nil
}

func parsePositivePID(name string) (int, bool) {
	if len(name) == 0 || name[0] < '1' || name[0] > '9' {
		return 0, false
	}
	pid := 0
	for i := 0; i < len(name); i++ {
		c := name[i]
		if c < '0' || c > '9' {
			return 0, false
		}
		pid = pid*10 + int(c-'0')
	}
	return pid, pid > 0
}

func compileByteNeedles(subs []string) [][]byte {
	var needles [][]byte
	for _, sub := range subs {
		if sub != "" {
			needles = append(needles, []byte(sub))
		}
	}
	return needles
}

func matchesOrderedByteNeedles(cmdline []byte, needles [][]byte) bool {
	pos := 0
	for _, needle := range needles {
		idx := bytes.Index(cmdline[pos:], needle)
		if idx < 0 {
			return false
		}
		pos += idx + len(needle)
	}
	return true
}

// ProcessExists returns true if <Root>/<pid> directory exists.
func (p *ProcFS) ProcessExists(pid int) bool {
	if pid <= 0 {
		return false
	}
	st, err := os.Stat(filepath.Join(p.Root, strconv.Itoa(pid)))
	return err == nil && st.IsDir()
}
