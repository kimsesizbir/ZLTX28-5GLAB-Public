//go:build linux

package platform

import (
	"os"
	"runtime"
	"strings"
	"syscall"
)

func syncFilesystem() {
	syscall.Sync()
}

func diskUsageOS(path string) (DiskStat, error) {
	var st syscall.Statfs_t
	if err := syscall.Statfs(path, &st); err != nil {
		return DiskStat{}, err
	}
	bsize := uint64(st.Bsize)
	total := st.Blocks * bsize
	free := st.Bfree * bsize
	avail := st.Bavail * bsize
	var used uint64
	if total >= free {
		used = total - free
	}
	pct := 0
	if denom := used + avail; denom > 0 {
		pct = int((used*100 + denom/2) / denom)
		if pct > 100 {
			pct = 100
		}
	} else if total > 0 {
		pct = int(used * 100 / total)
	}
	return DiskStat{
		TotalBytes: total,
		UsedBytes:  used,
		FreeBytes:  avail,
		UsedPct:    pct,
	}, nil
}

func setSystemTimeOS(unixSec int64) error {
	tv := syscall.Timeval{Sec: unixSec}
	return syscall.Settimeofday(&tv)
}

func kernelInfoOS() (string, string) {
	var u syscall.Utsname
	if err := syscall.Uname(&u); err == nil {
		rel := utsFieldToString(u.Release)
		arch := utsFieldToString(u.Machine)
		if rel != "" || arch != "" {
			return rel, arch
		}
	}
	rel := ""
	if b, err := os.ReadFile("/proc/sys/kernel/osrelease"); err == nil {
		rel = strings.TrimSpace(string(b))
	}
	return rel, runtime.GOARCH
}

func utsFieldToString[T ~int8 | ~uint8](arr [65]T) string {
	buf := make([]byte, 0, len(arr))
	for _, c := range arr {
		if c == 0 {
			break
		}
		buf = append(buf, byte(c))
	}
	return string(buf)
}
