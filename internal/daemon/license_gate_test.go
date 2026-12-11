package daemon

import (
	"context"
	"testing"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/firewall"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/xray"
)

func TestLicenseGateBlocksBootAutostartAndWatchdog(t *testing.T) {
	// BootAutostart: license invalid -> no Xray start even with autostart flag.
	paths := makeDaemonPaths(t)
	_ = config.TouchFile(paths.AutostartFlag)
	runner := &stubRunner{}
	fw := firewall.New(runner, paths)
	xm := xray.NewManager(paths, runner, nil, nil, fw)
	xm.IsXrayRunningFunc = func() bool { return false }
	xm.KillByMatch = func(substrings ...string) (int, error) { return 0, nil }

	ba := NewBootAutostart(paths, nil, xm)
	ba.GraceSeconds = 0
	ba.ReadUptime = func() (float64, error) { return 30, nil }
	ba.LicenseValid = func() bool { return false }
	ba.Run(context.Background())
	if runner.hasCall("DETACHED " + paths.XrayBin) {
		t.Fatal("boot_autostart must not start xray while unlicensed")
	}

	// Watchdog: license invalid -> Tick does nothing (no restart attempt).
	paths2 := makeDaemonPaths(t)
	runner2 := &stubRunner{}
	fw2 := firewall.New(runner2, paths2)
	xm2 := xray.NewManager(paths2, runner2, nil, nil, fw2)
	xm2.IsXrayRunningFunc = func() bool { return false }
	xm2.KillByMatch = func(substrings ...string) (int, error) { return 0, nil }
	wd := NewWatchdog(paths2, nil, fw2, xm2)
	wd.RestartPostDelay = 5 * time.Millisecond
	wd.LicenseValid = func() bool { return false }
	wd.Tick(context.Background())
	if runner2.hasCall("DETACHED " + paths2.XrayBin) {
		t.Fatal("watchdog must not restart xray while unlicensed")
	}
	if len(runner2.calls) != 0 {
		t.Fatalf("watchdog with invalid license should make no runner calls, got %v", runner2.calls)
	}
}
