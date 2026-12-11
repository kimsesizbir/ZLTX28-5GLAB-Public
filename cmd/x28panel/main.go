package main

import (
	"context"
	"encoding/json"
	"flag"
	"fmt"
	"log"
	"os"
	"os/signal"
	"runtime"
	"runtime/debug"
	"strconv"
	"strings"
	"sync"
	"sync/atomic"
	"syscall"
	"time"

	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/auth"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/config"
	"github.com/kimsesizbir/ZLTX28-5GLAB-v2/internal/license"
)

var (
	version = "2.1.0"
	commit  = ""
)

func main() {
	args := os.Args[1:]
	if len(args) == 0 || strings.HasPrefix(args[0], "-") {
		os.Exit(runServe(args))
	}

	switch args[0] {
	case "serve":
		os.Exit(runServe(args[1:]))
	case "xray":
		os.Exit(runXray(args[1:]))
	case "license":
		os.Exit(runLicense(args[1:]))
	case "ttl":
		os.Exit(runTTL(args[1:]))
	case "auth":
		os.Exit(runAuth(args[1:]))
	case "info":
		os.Exit(runInfo(args[1:]))
	case "version", "-v", "--version":
		printVersion()
	case "help", "-h", "--help":
		printUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown command: %s\n\n", args[0])
		printUsage()
		os.Exit(2)
	}
}

func runServe(args []string) int {
	fs := flag.NewFlagSet("serve", flag.ContinueOnError)
	addr := fs.String("addr", config.DefaultListenAddrs, "listen address(es), comma separated")
	docRoot := fs.String("d", config.DefaultDocRoot, "document root")
	noDaemon := fs.Bool("no-daemon", false, "disable background daemon supervisor (boot_autostart, watchdog, ram_cleaner)")
	embedUI := fs.Bool("embed-ui", false, "serve UI assets directly from embedded web.FS in RAM (runtime JSON still from -d)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	config.ApplyRuntimeTuning()

	cfg := config.RuntimeConfig{
		ListenAddrs: config.ParseListenAddrs(*addr),
		DocRoot:     *docRoot,
		NoDaemon:    *noDaemon,
		EmbedUI:     *embedUI,
	}
	if len(cfg.ListenAddrs) == 0 {
		cfg.ListenAddrs = config.ParseListenAddrs(config.DefaultListenAddrs)
	}

	app := wireApp(cfg)

	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var licOnce sync.Once
	var supStarted atomic.Bool
	app.StartSupervisor = func() {
		licOnce.Do(func() {
			if !cfg.NoDaemon {
				app.Supervisor.Start(ctx)
				log.Printf("x28panel daemon supervisor started")
			}
			go app.License.StartPeriodic(ctx, license.RefreshInterval, func() {
				stopCtx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
				defer cancel()
				_ = app.Xray.Stop(stopCtx)
			})
			supStarted.Store(true)
		})
	}

	// Strict ONLINE license verification at startup (retried while WAN
	// comes up) runs in the background so the HTTP server - and with it
	// the license entry page - is reachable immediately. Until a check
	// succeeds the panel stays in license-gate mode: no supervisor, no
	// Xray, no API. A successful check (or UI activation) starts the
	// supervisor exactly once via StartSupervisor.
	go func() {
		if err := app.License.CheckWithRetry(ctx, 6, 5*time.Second); err != nil {
			log.Printf("lisans dogrulanamadi (%v) - panel lisans modunda acildi", err)
			return
		}
		app.StartSupervisor()
	}()

	log.Printf("x28panel listening on %s root=%s embed_ui=%v", strings.Join(cfg.ListenAddrs, ","), cfg.DocRoot, cfg.EmbedUI)
	err := app.Server.ListenAndServe(ctx)

	stop()
	if supStarted.Load() && !cfg.NoDaemon {
		app.Supervisor.Wait()
	}

	if err != nil {
		log.Printf("x28panel server error: %v", err)
		return 1
	}
	return 0
}

func runXray(args []string) int {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: x28panel xray <start|stop|restart|status>")
		return 2
	}

	app := wireApp(config.DefaultRuntimeConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 45*time.Second)
	defer cancel()

	switch args[0] {
	case "start":
		if err := app.License.Check(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 1
		}
		if err := app.Xray.StartSync(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "xray start failed: %v\n", err)
			return 1
		}
		fmt.Println("Xray baslatildi")
		return 0

	case "stop":
		if err := app.Xray.Stop(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "xray stop failed: %v\n", err)
			return 1
		}
		fmt.Println("Xray durduruldu")
		return 0

	case "restart":
		if err := app.License.Check(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 1
		}
		if err := app.Xray.RestartSync(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "xray restart failed: %v\n", err)
			return 1
		}
		fmt.Println("Xray yeniden baslatildi")
		return 0

	case "status":
		printJSON(app.Xray.GetStatus(ctx))
		return 0

	default:
		fmt.Fprintf(os.Stderr, "unknown xray subcommand: %s\n", args[0])
		fmt.Fprintln(os.Stderr, "usage: x28panel xray <start|stop|restart|status>")
		return 2
	}
}

func runTTL(args []string) int {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: x28panel ttl <set <1-255>|off|status|ensure>")
		return 2
	}

	app := wireApp(config.DefaultRuntimeConfig())
	ctx, cancel := context.WithTimeout(context.Background(), 15*time.Second)
	defer cancel()

	switch args[0] {
	case "set":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: x28panel ttl set <1-255>")
			return 2
		}
		v, err := strconv.Atoi(strings.TrimSpace(args[1]))
		if err != nil || v < 1 || v > 255 {
			fmt.Fprintln(os.Stderr, "invalid TTL: must be 1-255")
			return 2
		}
		if err := app.Firewall.SetTTL(ctx, v); err != nil {
			fmt.Fprintf(os.Stderr, "ttl set failed: %v\n", err)
			return 1
		}
		printJSON(map[string]any{"ok": true, "active": true, "ttl": v})
		return 0

	case "off":
		if err := app.Firewall.ClearTTL(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "ttl off failed: %v\n", err)
			return 1
		}
		printJSON(map[string]any{"ok": true, "active": false})
		return 0

	case "status":
		st := app.Firewall.GetTTLStatus()
		ttlStr := st.Raw
		if !st.Active || ttlStr == "" {
			ttlStr = "off"
		}
		printJSON(map[string]any{"ok": true, "active": st.Active, "ttl": ttlStr})
		return 0

	case "ensure":
		if err := app.Firewall.EnsureTTL(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "ttl ensure failed: %v\n", err)
			return 1
		}
		return 0

	default:
		fmt.Fprintf(os.Stderr, "unknown ttl subcommand: %s\n", args[0])
		fmt.Fprintln(os.Stderr, "usage: x28panel ttl <set <1-255>|off|status|ensure>")
		return 2
	}
}

func runAuth(args []string) int {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: x28panel auth <set <user> <pass>|clear|status>")
		return 2
	}
	store := auth.NewStore(config.DefaultPaths().AuthFile)

	switch args[0] {
	case "set":
		if len(args) < 3 {
			fmt.Fprintln(os.Stderr, "usage: x28panel auth set <user> <pass>")
			return 2
		}
		if err := store.Set(args[1], args[2]); err != nil {
			fmt.Fprintf(os.Stderr, "auth set failed: %v\n", err)
			return 1
		}
		printJSON(map[string]any{"ok": true, "enabled": true, "user": store.User()})
		return 0

	case "clear":
		if err := store.Set("", ""); err != nil {
			fmt.Fprintf(os.Stderr, "auth clear failed: %v\n", err)
			return 1
		}
		printJSON(map[string]any{"ok": true, "enabled": false})
		return 0

	case "status":
		printJSON(map[string]any{"ok": true, "enabled": store.Enabled(), "user": store.User()})
		return 0

	default:
		fmt.Fprintf(os.Stderr, "unknown auth subcommand: %s\n", args[0])
		fmt.Fprintln(os.Stderr, "usage: x28panel auth <set <user> <pass>|clear|status>")
		return 2
	}
}

func runLicense(args []string) int {
	if len(args) < 1 {
		fmt.Fprintln(os.Stderr, "usage: x28panel license <set <key>|status|refresh|clear>")
		return 2
	}
	app := wireApp(config.DefaultRuntimeConfig())
	mgr := app.License
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()

	switch args[0] {
	case "set":
		if len(args) < 2 {
			fmt.Fprintln(os.Stderr, "usage: x28panel license set <key>")
			return 2
		}
		if err := mgr.Activate(ctx, args[1]); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 1
		}
		printJSON(mgr.Status())
		return 0

	case "status":
		printJSON(mgr.Status())
		return 0

	case "refresh":
		if err := mgr.Refresh(ctx); err != nil {
			fmt.Fprintf(os.Stderr, "%v\n", err)
			return 1
		}
		printJSON(mgr.Status())
		return 0

	case "clear":
		if err := mgr.Clear(); err != nil {
			fmt.Fprintf(os.Stderr, "license clear failed: %v\n", err)
			return 1
		}
		printJSON(map[string]any{"ok": true, "licensed": false})
		return 0

	default:
		fmt.Fprintf(os.Stderr, "unknown license subcommand: %s\n", args[0])
		fmt.Fprintln(os.Stderr, "usage: x28panel license <set <key>|status|refresh|clear>")
		return 2
	}
}

func runInfo(args []string) int {
	fs := flag.NewFlagSet("info", flag.ContinueOnError)
	docRoot := fs.String("d", config.DefaultDocRoot, "document root")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg := config.DefaultRuntimeConfig()
	cfg.DocRoot = *docRoot
	app := wireApp(cfg)

	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	printJSON(app.Info.Collect(ctx))
	return 0
}

func printVersion() {
	rev := commit
	if rev == "" {
		if bi, ok := debug.ReadBuildInfo(); ok {
			for _, s := range bi.Settings {
				if s.Key == "vcs.revision" && len(s.Value) > 0 {
					rev = s.Value
					if len(rev) > 7 {
						rev = rev[:7]
					}
					break
				}
			}
		}
	}
	if rev == "" {
		rev = "dev"
	}
	fmt.Printf("x28panel %s (%s) %s %s/%s\n", version, rev, runtime.Version(), runtime.GOOS, runtime.GOARCH)
}

func printUsage() {
	fmt.Print(`x28panel - ZLT X28 5G CPE native control plane

Usage:
  x28panel [-addr :5000,:2017] [-d /data/www] [-no-daemon] [-embed-ui]
  x28panel serve [-addr :5000,:2017] [-d /data/www] [-no-daemon] [-embed-ui]
  x28panel xray <start|stop|restart|status>
  x28panel ttl <set <1-255>|off|status|ensure>
  x28panel auth <set <user> <pass>|clear|status>
  x28panel license <set <key>|status|refresh|clear>
  x28panel info [-d /data/www]
  x28panel version
`)
}

func printJSON(v any) {
	enc := json.NewEncoder(os.Stdout)
	enc.SetIndent("", "  ")
	_ = enc.Encode(v)
}

