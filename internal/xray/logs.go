package xray

import (
	"encoding/json"
	"os"
	"strings"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
)

// ReadTail returns the raw last n lines of the active Xray error log.
// It checks `log.error` in XrayConfigJSON first, falling back to Paths.XrayErrorLog
// (/tmp/xray-error.log) and Paths.XrayLegacyErrorLog (/data/xray/logs/error.log).
// Used by read_log (n=150) and getlog (n=120). Returns "" if no log file exists.
func (m *Manager) ReadTail(n int) (string, error) {
	p := m.resolveReadableErrorLogPath()
	if p == "" {
		return "", nil
	}
	return ReadFileTail(p, n)
}

// ReadTailSanitized returns the last n lines of the active Xray error log with
// CR stripped and non-newline ASCII control characters replaced with spaces,
// matching cmd.cgi getlog behavior cleanly for JSON output.
func (m *Manager) ReadTailSanitized(n int) (string, error) {
	raw, err := m.ReadTail(n)
	if err != nil || raw == "" {
		return raw, err
	}
	return SanitizeLogText(raw), nil
}

// ClearLogs truncates active `log.error` (if configured), /tmp/xray-error.log,
// /data/xray/logs/error.log, and /tmp/xray.log (best-effort if each exists).
func (m *Manager) ClearLogs() error {
	var firstErr error
	for _, p := range m.allClearableLogPaths() {
		if _, err := os.Stat(p); err != nil {
			if os.IsNotExist(err) {
				continue
			}
			if firstErr == nil {
				firstErr = err
			}
			continue
		}
		if err := os.Truncate(p, 0); err != nil && firstErr == nil {
			firstErr = err
		}
	}
	return firstErr
}

// resolveReadableErrorLogPath determines which Xray error log file to read:
// 1. `log.error` configured in XrayConfigJSON (if non-empty and exists)
// 2. m.paths.XrayErrorLog (default /tmp/xray-error.log, if exists)
// 3. m.paths.XrayLegacyErrorLog (default /data/xray/logs/error.log, if exists)
func (m *Manager) resolveReadableErrorLogPath() string {
	cfgErrPath := readConfigErrorLogPath(m.paths.XrayConfigJSON)
	legacyPath := m.legacyErrorLogPath()

	for _, cand := range []string{cfgErrPath, m.paths.XrayErrorLog, legacyPath} {
		if cand != "" && config.FileExists(cand) {
			return cand
		}
	}
	if cfgErrPath != "" {
		return cfgErrPath
	}
	return m.paths.XrayErrorLog
}

func (m *Manager) allClearableLogPaths() []string {
	cfgErrPath := readConfigErrorLogPath(m.paths.XrayConfigJSON)
	legacyPath := m.legacyErrorLogPath()

	raw := []string{
		cfgErrPath,
		m.paths.XrayErrorLog,
		legacyPath,
		m.paths.XrayLog,
	}
	seen := make(map[string]struct{}, len(raw))
	out := make([]string, 0, len(raw))
	for _, p := range raw {
		if p == "" {
			continue
		}
		if _, ok := seen[p]; ok {
			continue
		}
		seen[p] = struct{}{}
		out = append(out, p)
	}
	return out
}

func (m *Manager) legacyErrorLogPath() string {
	if m.paths.XrayLegacyErrorLog != "" {
		return m.paths.XrayLegacyErrorLog
	}
	// Only fall back to global /data/xray/logs/error.log when XrayDir isn't redirected to a test TempDir.
	if m.paths.XrayDir == "" || m.paths.XrayDir == "/data/xray" {
		return config.LegacyXrayErrorLog
	}
	return ""
}

func readConfigErrorLogPath(configPath string) string {
	if configPath == "" {
		return ""
	}
	data, err := os.ReadFile(configPath)
	if err != nil || len(data) == 0 {
		return ""
	}
	var parsed struct {
		Log struct {
			Error string `json:"error"`
		} `json:"log"`
	}
	if err := json.Unmarshal(data, &parsed); err != nil {
		return ""
	}
	return strings.TrimSpace(parsed.Log.Error)
}

// ReadFileTail returns the last n lines of path. Missing files return "", nil.
func ReadFileTail(path string, n int) (string, error) {
	if n <= 0 || path == "" {
		return "", nil
	}
	data, err := os.ReadFile(path)
	if err != nil {
		if os.IsNotExist(err) {
			return "", nil
		}
		return "", err
	}
	if len(data) == 0 {
		return "", nil
	}

	content := string(data)
	hasTrailingNL := strings.HasSuffix(content, "\n")
	if hasTrailingNL {
		content = content[:len(content)-1]
	}
	lines := strings.Split(content, "\n")
	if len(lines) > n {
		lines = lines[len(lines)-n:]
	}
	out := strings.Join(lines, "\n")
	if hasTrailingNL {
		out += "\n"
	}
	return out, nil
}

// SanitizeLogText strips \r and replaces tabs/control chars (0x01..0x08, 0x0b..0x1f) with spaces.
func SanitizeLogText(s string) string {
	return strings.Map(func(r rune) rune {
		if r == '\r' {
			return -1
		}
		if r == '\n' {
			return r
		}
		if r == '\t' || (r >= 0x01 && r <= 0x08) || (r >= 0x0b && r <= 0x1f) {
			return ' '
		}
		return r
	}, s)
}
