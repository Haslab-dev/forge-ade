package main

import (
	"log"
	"os"
	"path/filepath"
	"runtime"
	"runtime/debug"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	nativeui "github.com/hasdev/forge-ade/app/native/pkg/ui"
	"github.com/hasdev/forge-ade/core/forgemcp"
)

func main() {
	if len(os.Args) > 1 && os.Args[1] == "--mcp" {
		forgemcp.RunCLI()
		return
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
	if len(os.Args) > 1 && os.Args[1] != "" {
		if abs, err := filepath.Abs(os.Args[1]); err == nil {
			targetDir = abs
		}
	}

	log.Printf("Starting ForgeADE for workspace: %s", targetDir)

	// Initialize native CGO-free domain engine (RakitKode + Git + DBViewer)
	eng := engine.NewEngine("")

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
			// watcher and flushes pending UI prefs; ShellMgr.StopAll kills the
			// engine-owned PTY shells; the terminal state closes last so its
			// Ghostty processes never outlive the window.
			appUI.Close()
			if appUI.Engine != nil && appUI.Engine.ShellMgr != nil {
				appUI.Engine.ShellMgr.StopAll()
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
