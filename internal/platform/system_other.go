//go:build !linux

package platform

import (
	"fmt"
	"runtime"
)

func syncFilesystem() {}

func diskUsageOS(_ string) (DiskStat, error) {
	return DiskStat{}, fmt.Errorf("platform: disk usage unsupported on %s", runtime.GOOS)
}

func setSystemTimeOS(_ int64) error {
	return fmt.Errorf("platform: settimeofday unsupported on %s", runtime.GOOS)
}

func kernelInfoOS() (string, string) {
	return runtime.GOOS, runtime.GOARCH
}
