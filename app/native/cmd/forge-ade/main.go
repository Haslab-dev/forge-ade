package main

import (
	"context"
	"flag"
	"fmt"
	"log"
	"net/http"
	_ "net/http/pprof"
	"os"
	"os/signal"
	"path/filepath"
	"runtime"
	"runtime/debug"
	"strings"
	"syscall"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	nativeui "github.com/hasdev/forge-ade/app/native/pkg/ui"
	"github.com/hasdev/forge-ade/core/forgemcp"
	internalgit "github.com/hasdev/forge-ade/core/git"
	"github.com/hasdev/forge-ade/core/remote"
)

func initProcessEnv() {
	enriched := internalgit.EnrichedPath()
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		var extra []string
		if matches, _ := filepath.Glob(filepath.Join(home, ".nvm", "versions", "node", "*", "bin")); len(matches) > 0 {
			extra = append(extra, matches...)
		}
		extra = append(extra, filepath.Join(home, ".volta", "bin"), filepath.Join(home, ".deno", "bin"))
		for _, p := range extra {
			if p != "" && !strings.Contains(enriched, p) {
				enriched = p + string(os.PathListSeparator) + enriched
			}
		}
	}
	_ = os.Setenv("PATH", enriched)
}

func main() {
	// Last-resort containment: a panic on the main goroutine (UI event
	// dispatch, window lifecycle) would otherwise exit silently and take down
	// every session. Log the stack so the crash is diagnosable, then exit
	// non-zero. Goroutine-level panics are guarded by safe.Recover elsewhere.
	defer func() {
		if r := recover(); r != nil {
			log.Printf("[forge-ade] fatal panic: %v\n%s", r, stackTrace())
		}
	}()

	initProcessEnv()
	if len(os.Args) > 1 && (os.Args[1] == "--mcp" || os.Args[1] == "mcp") {
		forgemcp.RunCLI()
		return
	}
	if len(os.Args) > 1 && os.Args[1] == "daemon" {
		runDaemonCLI(os.Args[2:])
		return
	}

	remoteEnabled := flag.Bool("remote", false, "start the remote HTTP/WebSocket server")
	headless := flag.Bool("headless", false, "run engine and remote server without launching the GUI window")
	remoteListen := flag.String("remote-listen", "127.0.0.1:42115", "listen address for the remote server")
	remoteOrigin := flag.String("remote-origin", "", "comma-separated allowed origins for remote CORS/WebSocket (defaults to https://forge-ade-remote.pages.dev)")
	remotePair := flag.Bool("remote-pair", false, "generate a device pairing URL on startup and print it to stdout")
	remoteRole := flag.String("remote-role", string(remote.RoleFullControl), "device role for pairing (view_only or full_control)")
	remoteHostURL := flag.String("remote-host-url", "", "optional public/Tailscale URL used in pairing URL (defaults to Tailscale HTTPS or http://<listen>)")
	remoteTailscale := flag.Bool("remote-tailscale", true, "automatically configure tailscale serve for HTTPS when --remote-host-url is empty")
	remoteServeUI := flag.Bool("remote-serve-ui", true, "serve the embedded Web Desktop/Mobile UI on / when remote server is enabled")
	flag.Parse()

	// Optional runtime profiling endpoint for performance diagnosis:
	// FORGE_ADE_PPROF=127.0.0.1:6060 ./forge-ade, then
	// go tool pprof http://127.0.0.1:6060/debug/pprof/profile?seconds=30
	// Disabled unless the env var is set, so normal launches stay quiet.
	if addr := strings.TrimSpace(os.Getenv("FORGE_ADE_PPROF")); addr != "" {
		if addr == "1" || strings.EqualFold(addr, "true") {
			addr = "127.0.0.1:6060"
		}
		go func() {
			log.Printf("[pprof] serving on http://%s/debug/pprof", addr)
			if err := http.ListenAndServe(addr, nil); err != nil {
				log.Printf("[pprof] server exited: %v", err)
			}
		}()
	}

	role := remote.Role(strings.TrimSpace(*remoteRole))
	if !role.IsValid() {
		log.Fatalf("invalid --remote-role %q: must be %q or %q", *remoteRole, remote.RoleViewOnly, remote.RoleFullControl)
	}

	// Tune Go runtime for interactive desktop app: maintain lean RAM footprint
	// without starving Metal GPU / WindowServer texture allocations.
	debug.SetGCPercent(50)
	if os.Getenv("GOMEMLIMIT") == "" {
		debug.SetMemoryLimit(512 * 1024 * 1024)
	}

	// Resolve target workspace directory. Bundles launched via Finder /
	// `open` start with CWD=/ — that resolves to NO workspace: the app opens
	// in an empty editor mode and the user picks a folder (recents offered).
	// Running the binary from a project directory keeps that directory, and
	// an explicit path argument always wins.
	targetDir, err := os.Getwd()
	if err != nil || targetDir == "/" {
		targetDir = ""
	}
	if flag.NArg() > 0 && flag.Arg(0) != "" {
		if abs, err := filepath.Abs(flag.Arg(0)); err == nil {
			targetDir = abs
		}
	}

	log.Printf("Starting ForgeADE for workspace: %s", targetDir)

	// Initialize native CGO-free domain engine (RakitKode + Git + DBViewer)
	eng := engine.NewEngine("")
	eng.WorkspaceRoot = targetDir
	if *headless {
		installHeadlessAgentHooks(eng, targetDir)
	}

	if *remoteEnabled || *headless {
		const defaultRemoteOrigin = "https://forge-ade-remote.pages.dev"
		var origins []string
		for _, raw := range strings.Split(*remoteOrigin, ",") {
			if trimmed := strings.TrimSpace(raw); trimmed != "" {
				origins = append(origins, trimmed)
			}
		}
		if len(origins) == 0 {
			origins = []string{defaultRemoteOrigin}
		}

		if err := eng.StartRemote(remote.Config{
			ListenAddr:     *remoteListen,
			AllowedOrigins: origins,
			WebUI:          mustWebUI(*remoteServeUI),
		}); err != nil {
			eng.Close()
			log.Fatalf("failed to start remote server: %v", err)
		}

		srv := eng.Remote()
		addr := srv.Addr()
		if addr == "" {
			addr = *remoteListen
		}
		log.Printf("Remote server listening on %s", addr)

		hostURL := strings.TrimSpace(*remoteHostURL)
		if hostURL == "" {
			if *remoteTailscale {
				tsCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
				tsURL, tsErr := remote.SetupTailscaleServe(tsCtx, addr)
				cancel()
				if tsErr != nil {
					log.Printf("Warning: Tailscale serve unavailable (%v); falling back to http://%s", tsErr, addr)
					hostURL = "http://" + addr
				} else {
					hostURL = tsURL
					log.Printf("Tailscale HTTPS serve active at %s", hostURL)
				}
			} else {
				hostURL = "http://" + addr
			}
		}

		hasActiveDevice := false
		for _, d := range srv.Devices().ListDevices() {
			if !d.Revoked {
				hasActiveDevice = true
				break
			}
		}

		if *remotePair || !hasActiveDevice {
			primaryOrigin := defaultRemoteOrigin
			if len(origins) > 0 && origins[0] != "*" {
				primaryOrigin = origins[0]
			}
			pairing, err := srv.Devices().CreatePairing(primaryOrigin, hostURL, role, "mobile")
			if err != nil {
				eng.Close()
				log.Fatalf("failed to create pairing URL: %v", err)
			}
			fmt.Printf("\nRemote pairing URL (%s): %s\n\n", pairing.Device.Role, pairing.URL)
			if qr := remote.FormatQRHalfBlocks(pairing.URL); qr != "" {
				fmt.Println(qr)
			}
		}
	}

	if *headless {
		sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
		defer stop()
		log.Printf("Running in headless mode (press Ctrl+C to stop)")
		<-sigCtx.Done()
		log.Printf("Shutting down headless ForgeADE...")
		eng.Close()
		return
	}

	// Launch MyGo GPU Application
	mygo.App.WhenReady(func() {
		mygo.App.SetMenu(mygo.NewMenu([]*mygo.MenuItem{
			{Role: mygo.RoleAppMenu},
			{Role: mygo.RoleFileMenu},
			{Role: mygo.RoleEditMenu},
			{Role: mygo.RoleViewMenu},
			{Role: mygo.RoleWindowMenu},
		}))

		// Show the ForgeADE icon in the Dock even when launched as a bare
		// binary (the .app bundle carries the icns itself).
		_ = mygo.App.Dock.SetIcon(theme.AppIconPNG)

		appUI := nativeui.NewAppUI(eng, targetDir)

		// Glass themes draw translucent chrome over an OS blurred material
		// (NSVisualEffectView / Liquid Glass on macOS, Mica/Acrylic on
		// Windows 11 22H2+). Opaque palettes paint every surface solidly, so
		// the material behind them is simply never visible.
		vibrancy := mygo.VibrancyNone
		if runtime.GOOS == "darwin" || runtime.GOOS == "windows" {
			vibrancy = mygo.VibrancyUnderWindow
		}
		appUI.SetVibrancySupport(vibrancy != mygo.VibrancyNone)

		win := mygo.NewWindow(mygo.WindowOptions{
			Title:          "ForgeADE",
			TitleBarStyle:  mygo.TitleBarHiddenInset,
			TitleBarHeight: int(nativeui.WorkspaceTopBarHeight),
			Width:          1280,
			Height:         800,
			MinWidth:       760,
			MinHeight:      500,
			Transparent:    vibrancy != mygo.VibrancyNone,
			Vibrancy:       vibrancy,
			Content:        ui.View(appUI.View),
		})

		appUI.SetWindow(win)

		win.OnClosed(func() {
			// Full teardown: AppUI.Close stops the UI ticker, the workspace
			// watcher and flushes pending UI prefs; Engine.Close stops the
			// remote server, watcher, MCP daemon, automation scheduler, and
			// engine-owned PTY shells; the terminal state closes last so its
			// Ghostty processes never outlive the window.
			appUI.Close()
			if appUI.Engine != nil {
				appUI.Engine.Close()
			}
			if appUI.Terminal != nil {
				appUI.Terminal.Close()
			}
		})
	})

	if err := mygo.App.Run(); err != nil {
		log.Fatalf("MyGo runtime error: %v", err)
	}
}

// stackTrace returns the current goroutine's stack for fatal panic logs.
func stackTrace() string {
	return string(debug.Stack())
}
