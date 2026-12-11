package config

import "path/filepath"

const (
	// DefaultXrayErrorLog places Xray's error log on tmpfs (/tmp) to prevent
	// UBIFS NAND writeback storms during upstream reconnect bursts.
	DefaultXrayErrorLog = "/tmp/xray-error.log"
	// LegacyXrayErrorLog is the pre-v2 UBIFS Xray error log path kept for
	// backward-compatible log reading, clearing, and RAM-cleaner trimming.
	LegacyXrayErrorLog = "/data/xray/logs/error.log"
)

// Paths holds all filesystem, binary, and interface paths used on the ZLT X28 5G CPE.
// Every field can be overridden in unit tests to point at temporary directories.
type Paths struct {
	// Web root and UI/config files
	DocRoot       string
	IndexHTML     string
	IndexHTMLBak  string
	WWWConfigJSON string
	ProfilesJSON  string

	// Xray & TUN paths
	XrayDir        string
	XrayConfigJSON string
	XrayBin        string
	XrayWrapper    string
	GeoDir         string
	HevTunBin          string
	HevTunConfig       string
	XrayErrorLog       string
	XrayLegacyErrorLog string

	// Persistent state flags under /data/xray
	AutostartFlag string
	TProxyOffFlag string
	TTLValueFile  string
	AuthFile      string
	// Online license state (strict online verification, see internal/license)
	LicenseKeyFile   string
	LicenseStateFile string
	InstallIDFile    string

	// Runtime state / lock / log files under /tmp
	XrayStoppedFlag  string
	XrayStartLock    string
	XrayOutIPFile    string
	XrayLog          string
	HevLog           string
	TunLog           string
	WatchdogLog      string
	PanelLog         string
	BandCooldownFile string
	DevInfoFile      string

	// Modem / system paths and binaries
	ZLTHTTPCGI   string
	EtcHosts     string
	EtcTZ        string
	IPTablesBin  string
	IP6TablesBin string
	IPBin        string
	AtCmdBin     string

	// Network interfaces
	LANIface string
	WANIface string
	TUNIface string

	// Mounts and pseudo-filesystems
	DataMount string
	TmpMount  string
	ProcDir   string
	SysDir    string
}

// DefaultPaths returns the canonical ZLT X28 5G OpenWrt paths.
func DefaultPaths() Paths {
	return Paths{
		DocRoot:       DefaultDocRoot,
		IndexHTML:     "/data/www/index.html",
		IndexHTMLBak:  "/data/www/index.html.bak",
		WWWConfigJSON: "/data/www/config.json",
		ProfilesJSON:  "/data/www/profiles.json",

		XrayDir:        "/data/xray",
		XrayConfigJSON: "/data/xray/config.json",
		XrayBin:        "/data/xray/bin/xray.bin",
		XrayWrapper:    "/data/xray/bin/xray",
		GeoDir:         "/data/xray/bin",
		HevTunBin:          "/data/xray/bin/hev-socks5-tunnel",
		HevTunConfig:       "/data/xray/tun_config.yml",
		XrayErrorLog:       DefaultXrayErrorLog,
		XrayLegacyErrorLog: LegacyXrayErrorLog,

		AutostartFlag: "/data/xray/autostart",
		TProxyOffFlag: "/data/xray/tproxy_off",
		TTLValueFile:  "/data/xray/ttl_value",
		AuthFile:      "/data/xray/auth.json",
		LicenseKeyFile:   "/data/xray/license.key",
		LicenseStateFile: "/data/xray/license.json",
		InstallIDFile:    "/data/xray/install_id",

		XrayStoppedFlag:  "/tmp/xray_stopped",
		XrayStartLock:    "/tmp/xray_start.lock",
		XrayOutIPFile:    "/tmp/xray_out_ip",
		XrayLog:          "/tmp/xray.log",
		HevLog:           "/tmp/hev.log",
		TunLog:           "/tmp/tun.log",
		WatchdogLog:      "/tmp/watchdog.log",
		PanelLog:         "/tmp/x28panel.log",
		BandCooldownFile: "/tmp/band_cgi.last",
		DevInfoFile:      "/tmp/.devinfo_module_data",

		ZLTHTTPCGI:   "/tzwww/cgi-bin/http.cgi",
		EtcHosts:     "/etc/hosts",
		EtcTZ:        "/etc/TZ",
		IPTablesBin:  "/usr/sbin/iptables",
		IP6TablesBin: "/usr/sbin/ip6tables",
		IPBin:        "ip",
		AtCmdBin:     "atcmd",

		LANIface: "br0",
		WANIface: "ccmni1",
		TUNIface: "tun0",

		DataMount: "/data",
		TmpMount:  "/tmp",
		ProcDir:   "/proc",
		SysDir:    "/sys",
	}
}

// WithDocRoot returns a copy of Paths with DocRoot and all web-root derived file paths updated.
func (p Paths) WithDocRoot(docRoot string) Paths {
	if docRoot == "" {
		return p
	}
	p.DocRoot = docRoot
	p.IndexHTML = filepath.Join(docRoot, "index.html")
	p.IndexHTMLBak = filepath.Join(docRoot, "index.html.bak")
	p.WWWConfigJSON = filepath.Join(docRoot, "config.json")
	p.ProfilesJSON = filepath.Join(docRoot, "profiles.json")
	return p
}

// TrimLogFiles returns all log files periodically trimmed by the RAM cleaner daemon,
// including both tmpfs (/tmp/xray-error.log) and legacy (/data/xray/logs/error.log) paths.
func (p Paths) TrimLogFiles() []string {
	legacyErr := p.XrayLegacyErrorLog
	if legacyErr == "" {
		legacyErr = LegacyXrayErrorLog
	}
	files := []string{
		p.XrayLog,
		p.XrayErrorLog,
	}
	if legacyErr != p.XrayErrorLog {
		files = append(files, legacyErr)
	}
	files = append(files,
		p.HevLog,
		p.WatchdogLog,
		p.PanelLog,
		p.TunLog,
	)
	return files
}
