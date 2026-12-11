package main

import (
	"context"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/daemon"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/diag"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/firewall"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/geo"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/license"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/modem"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/platform"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/server/handlers"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/telemetry"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/xray"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/web"
)

// App holds the wired domain services, daemon supervisor, and HTTP server.
type App struct {
	Config     config.RuntimeConfig
	Paths      config.Paths
	Runner     platform.CmdRunner
	Proc       *platform.ProcFS
	Sys        *platform.SysFS
	Firewall   *firewall.Firewall
	Xray       *xray.Manager
	Modem      *modem.Service
	Stats      *telemetry.StatsCollector
	Info       *telemetry.InfoCollector
	Geo        *geo.Manager
	Supervisor *daemon.Supervisor
	Server     *server.Server
	License    *license.Manager
	// StartSupervisor is set by runServe; the license handler invokes it
	// after a successful activation while the panel runs in license mode.
	StartSupervisor func()
}

type systemAdapter struct {
	runner platform.CmdRunner
}

func (a systemAdapter) TCPPing(ctx context.Context, host, port string) diag.PingResult {
	return diag.TCPPing(ctx, host, port)
}

func (a systemAdapter) Reboot(ctx context.Context) error {
	return platform.Reboot(ctx, a.runner)
}

func (a systemAdapter) SetSystemTime(ctx context.Context, unixSec int64) error {
	return platform.SetSystemTime(ctx, a.runner, unixSec)
}

// wireApp constructs and connects every dependency for x28panel.
func wireApp(cfg config.RuntimeConfig) *App {
	paths := config.DefaultPaths().WithDocRoot(cfg.DocRoot)
	runner := platform.NewOSRunner()
	proc := platform.NewProcFS(paths.ProcDir)
	sys := platform.NewSysFS(paths.SysDir, paths.ProcDir)
	fw := firewall.New(runner, paths)
	xrayMgr := xray.NewManager(paths, runner, proc, sys, fw)
	modemSvc := modem.NewService(runner, paths, proc)
	statsCol := telemetry.NewStatsCollector(paths, proc, sys)
	infoCol := telemetry.NewInfoCollector(paths, proc, sys, runner)
	geoMgr := geo.NewManager(paths.GeoDir)
	licMgr := license.NewManager(paths, version)
	sup := daemon.NewDefaultSupervisor(paths, runner, proc, sys, fw, xrayMgr)
	sup.SetLicenseValid(licMgr.Valid)

	var appRef *App
	licHandler := handlers.NewLicense(licMgr,
		func() {
			if appRef != nil && appRef.StartSupervisor != nil {
				appRef.StartSupervisor()
			}
		},
		func() {
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			defer cancel()
			_ = xrayMgr.Stop(ctx)
		})

	router := server.NewRouter(server.Routes{
		AuthFile:    paths.AuthFile,
		License:     licMgr,
		LicensePage: handlers.NewLicensePage(),
		CmdLicense:  licHandler,
		Stats:       handlers.NewStats(statsCol),
		Info:       handlers.NewInfo(infoCol),
		TTL:        handlers.NewTTL(fw),
		Band:       handlers.NewBand(modemSvc),
		CmdService: handlers.NewCmdService(xrayMgr),
		CmdConfig:  handlers.NewCmdConfig(paths),
		CmdLogs:    handlers.NewCmdLogs(xrayMgr),
		CmdGeo:     handlers.NewCmdGeo(geoMgr),
		CmdSystem:  handlers.NewCmdSystem(systemAdapter{runner: runner}),
		Static:     handlers.NewStaticWithEmbed(paths.DocRoot, web.FS, cfg.EmbedUI),
	})

	srv := server.New(cfg.ListenAddrs, router)

	appRef = &App{
		Config:     cfg,
		Paths:      paths,
		Runner:     runner,
		Proc:       proc,
		Sys:        sys,
		Firewall:   fw,
		Xray:       xrayMgr,
		Modem:      modemSvc,
		Stats:      statsCol,
		Info:       infoCol,
		Geo:        geoMgr,
		Supervisor: sup,
		Server:     srv,
		License:    licMgr,
	}
	return appRef
}
