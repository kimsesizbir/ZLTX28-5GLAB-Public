package geo

import (
	"log"
	"net/http"
	"os"
	"path/filepath"
	"time"
)

const (
	// DefaultBaseURL is the Loyalsoldier v2ray-rules-dat release download base URL.
	DefaultBaseURL = "https://github.com/Loyalsoldier/v2ray-rules-dat/releases/latest/download"
	defaultTimeout = 120 * time.Second
)

// FileInfo describes a single geo .dat file on disk.
type FileInfo struct {
	Exists bool   `json:"exists"`
	Size   int64  `json:"size"`
	Date   string `json:"date"`
}

// InfoResult mirrors the exact JSON schema of /cmd.cgi?a=geoinfo.
type InfoResult struct {
	OK      bool     `json:"ok"`
	GeoIP   FileInfo `json:"geoip"`
	GeoSite FileInfo `json:"geosite"`
}

// Manager manages geoip.dat and geosite.dat files inside Dir.
type Manager struct {
	Dir     string
	BaseURL string
	Timeout time.Duration
	Client  *http.Client
	Logf    func(format string, args ...any)
}

// NewManager creates a geo Manager operating on geoDir (typically /data/xray/bin).
func NewManager(geoDir string) *Manager {
	return &Manager{
		Dir:     geoDir,
		BaseURL: DefaultBaseURL,
		Timeout: defaultTimeout,
		Logf:    log.Printf,
	}
}

// IsValidType returns true only for the whitelisted geo file types ("geoip", "geosite").
func IsValidType(geoType string) bool {
	return geoType == "geoip" || geoType == "geosite"
}

// GetInfo stats both geoip.dat and geosite.dat in the configured directory.
func (m *Manager) GetInfo() InfoResult {
	return InfoResult{
		OK:      true,
		GeoIP:   StatFile(filepath.Join(m.Dir, "geoip.dat")),
		GeoSite: StatFile(filepath.Join(m.Dir, "geosite.dat")),
	}
}

// StatFile returns FileInfo for a single geo data file.
func StatFile(path string) FileInfo {
	st, err := os.Stat(path)
	if err != nil || !st.Mode().IsRegular() {
		return FileInfo{
			Exists: false,
			Size:   0,
			Date:   "-",
		}
	}
	return FileInfo{
		Exists: true,
		Size:   st.Size(),
		Date:   st.ModTime().Format("2006-01-02"),
	}
}

func (m *Manager) logf(format string, args ...any) {
	if m.Logf != nil {
		m.Logf(format, args...)
	}
}

func (m *Manager) timeout() time.Duration {
	if m.Timeout > 0 {
		return m.Timeout
	}
	return defaultTimeout
}

func (m *Manager) baseURL() string {
	if m.BaseURL != "" {
		return m.BaseURL
	}
	return DefaultBaseURL
}
