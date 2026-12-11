package xray

import "github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"

// IsAutostartEnabled returns true when /data/xray/autostart exists.
func (m *Manager) IsAutostartEnabled() bool {
	return config.FileExists(m.paths.AutostartFlag)
}

// EnableAutostart creates the /data/xray/autostart flag file.
func (m *Manager) EnableAutostart() error {
	return config.TouchFile(m.paths.AutostartFlag)
}

// DisableAutostart removes the /data/xray/autostart flag file.
func (m *Manager) DisableAutostart() error {
	return config.RemoveFile(m.paths.AutostartFlag)
}
