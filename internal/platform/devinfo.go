package platform

import (
	"os"
	"strings"
)

// DefaultDevInfoPath is the ZLT X28 modem cellular telemetry file.
const DefaultDevInfoPath = "/tmp/.devinfo_module_data"

// ReadDevInfo reads and parses /tmp/.devinfo_module_data (or the provided path).
func ReadDevInfo(path string) (map[string]string, error) {
	if path == "" {
		path = DefaultDevInfoPath
	}
	b, err := os.ReadFile(path)
	if err != nil {
		return map[string]string{}, err
	}
	return ParseDevInfo(string(b)), nil
}

// ParseDevInfo mirrors legacy getsig.sh g() and src/x28panel/main.go devinfo() 100%:
// first "KEY:" line wins, value is everything after the first colon, spaces and '\r' stripped.
func ParseDevInfo(content string) map[string]string {
	m := make(map[string]string)
	for _, ln := range strings.Split(content, "\n") {
		i := strings.IndexByte(ln, ':')
		if i <= 0 {
			continue
		}
		k := ln[:i]
		if _, exists := m[k]; exists {
			continue
		}
		v := strings.Map(func(r rune) rune {
			if r == ' ' || r == '\r' {
				return -1
			}
			return r
		}, ln[i+1:])
		m[k] = v
	}
	return m
}
