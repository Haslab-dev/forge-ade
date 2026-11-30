package main

import (
	"context"
	"encoding/json"
	"errors"
	"flag"
	"fmt"
	"io"
	"io/fs"
	"log"
	"net/http"
	"os"
	"os/exec"
	"os/signal"
	"path/filepath"
	"runtime"
	"strconv"
	"strings"
	"syscall"
	"time"

	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	remotepwa "github.com/hasdev/forge-ade/app/remote-pwa"
	"github.com/hasdev/forge-ade/core/remote"
)

const defaultRemoteOrigin = "https://forge-ade-remote.pages.dev"

type daemonState struct {
	PID        int       `json:"pid"`
	ListenAddr string    `json:"listenAddr"`
	HostURL    string    `json:"hostUrl"`
	Workspace  string    `json:"workspace,omitempty"`
	StartedAt  time.Time `json:"startedAt"`
	ServeUI    bool      `json:"serveUi"`
}

func daemonStateDir() (string, error) {
	home, err := os.UserHomeDir()
	if err != nil {
		return "", fmt.Errorf("resolve home dir: %w", err)
	}
	dir := filepath.Join(home, ".forge-ade")
	if err := os.MkdirAll(dir, 0o700); err != nil {
		return "", fmt.Errorf("create state dir: %w", err)
	}
	return dir, nil
}

func daemonPaths() (pidPath, statePath, logPath string, err error) {
	dir, err := daemonStateDir()
	if err != nil {
		return "", "", "", err
	}
	return filepath.Join(dir, "daemon.pid"),
		filepath.Join(dir, "daemon.json"),
		filepath.Join(dir, "daemon.log"),
		nil
}

func readDaemonState() (*daemonState, error) {
	pidPath, statePath, _, err := daemonPaths()
	if err != nil {
		return nil, err
	}
	data, err := os.ReadFile(statePath)
	if err != nil {
		pidRaw, pidErr := os.ReadFile(pidPath)
		if pidErr != nil {
			return nil, err
		}
		pid, convErr := strconv.Atoi(strings.TrimSpace(string(pidRaw)))
		if convErr != nil {
			return nil, err
		}
		return &daemonState{PID: pid}, nil
	}
	var st daemonState
	if err := json.Unmarshal(data, &st); err != nil {
		return nil, err
	}
	return &st, nil
}

func writeDaemonState(st daemonState) error {
	pidPath, statePath, _, err := daemonPaths()
	if err != nil {
		return err
	}
	if err := os.WriteFile(pidPath, []byte(strconv.Itoa(st.PID)+"\n"), 0o600); err != nil {
		return err
	}
	data, err := json.MarshalIndent(st, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(statePath, data, 0o600)
}

func clearDaemonState() {
	pidPath, statePath, _, err := daemonPaths()
	if err != nil {
		return
	}
	_ = os.Remove(pidPath)
	_ = os.Remove(statePath)
}

func runDaemonCLI(args []string) {
	if len(args) == 0 {
		printDaemonUsage()
		os.Exit(2)
	}

	sub := args[0]
	rest := args[1:]
	switch sub {
	case "start":
		runDaemonStart(rest)
	case "stop":
		runDaemonStop()
	case "status":
		runDaemonStatus()
	case "logs":
		runDaemonLogs(rest)
	case "pair":
		runDaemonPair(rest)
	case "service":
		runDaemonService(rest)
	case "-h", "--help", "help":
		printDaemonUsage()
	default:
		fmt.Fprintf(os.Stderr, "unknown daemon subcommand %q\n\n", sub)
		printDaemonUsage()
		os.Exit(2)
	}
}

func printDaemonUsage() {
	fmt.Println(`Usage: forge-ade daemon <command> [options]

Commands:
  start [flags] [workspace]   Start ForgeADE daemon in the background (or --foreground)
  stop                        Stop the running ForgeADE daemon
  status                      Show daemon running state, URL, and PID
  logs [-n 50] [-f]           Show or follow daemon logs
  pair [flags]                Generate a new pairing URL and QR code
  service [--install]         Print or install systemd/launchd service unit`)
}

func runDaemonStart(args []string) {
	fs := flag.NewFlagSet("daemon start", flag.ExitOnError)
	listen := fs.String("listen", "127.0.0.1:42115", "listen address for the remote HTTP/WebSocket server")
	origin := fs.String("origin", "", "comma-separated allowed origins for CORS/WebSocket")
	hostURL := fs.String("host-url", "", "public/Tailscale/Cloudflare Tunnel/reverse proxy URL")
	tailscale := fs.Bool("tailscale", true, "automatically configure tailscale serve for HTTPS when --host-url is empty")
	roleStr := fs.String("role", string(remote.RoleFullControl), "device role for pairing (view_only or full_control)")
	pair := fs.Bool("pair", false, "generate a device pairing URL on startup")
	serveUI := fs.Bool("serve-ui", true, "serve the embedded Web Desktop/Mobile UI on /")
	foreground := fs.Bool("foreground", false, "run in the foreground instead of detaching")
	fgShort := fs.Bool("f", false, "run in the foreground (shorthand)")
	_ = fs.Parse(args)

	role := remote.Role(strings.TrimSpace(*roleStr))
	if !role.IsValid() {
		log.Fatalf("invalid --role %q: must be %q or %q", *roleStr, remote.RoleViewOnly, remote.RoleFullControl)
	}

	workspace := ""
	if fs.NArg() > 0 && strings.TrimSpace(fs.Arg(0)) != "" {
		if abs, err := filepath.Abs(fs.Arg(0)); err == nil {
			workspace = abs
		}
	} else if wd, err := os.Getwd(); err == nil && wd != "/" {
		workspace = wd
	}

	if *foreground || *fgShort {
		runDaemonForeground(*listen, *origin, *hostURL, *tailscale, role, *pair, *serveUI, workspace)
		return
	}

	if st, err := readDaemonState(); err == nil && isProcessAlive(st.PID) {
		fmt.Printf("ForgeADE daemon is already running (PID %d, listen %s, url %s)\n", st.PID, st.ListenAddr, st.HostURL)
		return
	}

	_, _, logPath, err := daemonPaths()
	if err != nil {
		log.Fatalf("resolve daemon paths: %v", err)
	}
	logFile, err := os.OpenFile(logPath, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o600)
	if err != nil {
		log.Fatalf("open daemon log %s: %v", logPath, err)
	}
	defer logFile.Close()

	exe, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve executable: %v", err)
	}

	childArgs := []string{
		"daemon", "start", "--foreground",
		"--listen", *listen,
		"--role", string(role),
		fmt.Sprintf("--tailscale=%v", *tailscale),
		fmt.Sprintf("--serve-ui=%v", *serveUI),
	}
	if strings.TrimSpace(*origin) != "" {
		childArgs = append(childArgs, "--origin", *origin)
	}
	if strings.TrimSpace(*hostURL) != "" {
		childArgs = append(childArgs, "--host-url", *hostURL)
	}
	if workspace != "" {
		childArgs = append(childArgs, workspace)
	}

	cmd := exec.Command(exe, childArgs...)
	cmd.Stdout = logFile
	cmd.Stderr = logFile
	cmd.Stdin = nil
	configureDetachedProc(cmd)

	if err := cmd.Start(); err != nil {
		log.Fatalf("failed to start daemon: %v", err)
	}

	pid := cmd.Process.Pid
	_ = cmd.Process.Release()

	// Wait briefly for daemon.json + /health to become ready.
	var st *daemonState
	deadline := time.Now().Add(8 * time.Second)
	for time.Now().Before(deadline) {
		if s, err := readDaemonState(); err == nil && s.PID == pid && checkHealth(s.ListenAddr) {
			st = s
			break
		}
		if !isProcessAlive(pid) {
			break
		}
		time.Sleep(150 * time.Millisecond)
	}

	if st == nil {
		fmt.Printf("ForgeADE daemon started (PID %d), check logs at %s\n", pid, logPath)
		return
	}

	fmt.Printf("ForgeADE daemon running\n")
	fmt.Printf("  PID:       %d\n", st.PID)
	fmt.Printf("  Listen:    http://%s\n", st.ListenAddr)
	if st.HostURL != "" {
		fmt.Printf("  Web URL:   %s\n", st.HostURL)
	}
	if st.Workspace != "" {
		fmt.Printf("  Workspace: %s\n", st.Workspace)
	}
	fmt.Printf("  Logs:      %s\n", logPath)

	store, err := remote.NewDeviceStore("")
	if err == nil {
		hasActive := false
		for _, d := range store.ListDevices() {
			if !d.Revoked {
				hasActive = true
				break
			}
		}
		if *pair || !hasActive {
			printPairingForDaemon(store, st, *origin, role, "remote-web")
		}
	}
}

func runDaemonForeground(listen, originCSV, hostURLFlag string, tailscale bool, role remote.Role, pair, serveUI bool, workspace string) {
	eng := engine.NewEngine("")
	eng.WorkspaceRoot = workspace
	defer eng.Close()

	installHeadlessAgentHooks(eng, workspace)

	origins := parseAllowedOrigins(originCSV)
	var webFS = mustWebUI(serveUI)

	if err := eng.StartRemote(remote.Config{
		ListenAddr:     listen,
		AllowedOrigins: origins,
		WebUI:          webFS,
	}); err != nil {
		log.Fatalf("failed to start remote server: %v", err)
	}

	srv := eng.Remote()
	addr := srv.Addr()
	if addr == "" {
		addr = listen
	}
	log.Printf("ForgeADE daemon listening on %s (serveUI=%v)", addr, webFS != nil)

	hostURL := resolveHostURL(addr, hostURLFlag, tailscale)
	st := daemonState{
		PID:        os.Getpid(),
		ListenAddr: addr,
		HostURL:    hostURL,
		Workspace:  workspace,
		StartedAt:  time.Now().UTC(),
		ServeUI:    webFS != nil,
	}
	if err := writeDaemonState(st); err != nil {
		log.Printf("Warning: failed to write daemon state: %v", err)
	}
	defer clearDaemonState()

	if pair {
		primaryOrigin := primaryOriginForPairing(origins, hostURL, webFS != nil)
		if p, err := srv.Devices().CreatePairing(primaryOrigin, hostURL, role, "remote-web"); err == nil {
			fmt.Printf("\nRemote pairing URL (%s): %s\n\n", p.Device.Role, p.URL)
			if qr := remote.FormatQRHalfBlocks(p.URL); qr != "" {
				fmt.Println(qr)
			}
		}
	}

	sigCtx, stop := signal.NotifyContext(context.Background(), syscall.SIGINT, syscall.SIGTERM)
	defer stop()
	<-sigCtx.Done()
	log.Printf("Shutting down ForgeADE daemon...")
	if err := eng.StopRemote(); err != nil {
		log.Printf("Error stopping remote server: %v", err)
	}
}

func runDaemonStop() {
	st, err := readDaemonState()
	if err != nil {
		fmt.Println("ForgeADE daemon is not running.")
		return
	}
	if !isProcessAlive(st.PID) {
		clearDaemonState()
		fmt.Println("ForgeADE daemon was not running (cleaned up stale PID file).")
		return
	}
	if err := terminateProcess(st.PID); err != nil {
		log.Fatalf("failed to stop daemon (PID %d): %v", st.PID, err)
	}
	deadline := time.Now().Add(5 * time.Second)
	for time.Now().Before(deadline) {
		if !isProcessAlive(st.PID) {
			clearDaemonState()
			fmt.Printf("ForgeADE daemon stopped (PID %d).\n", st.PID)
			return
		}
		time.Sleep(100 * time.Millisecond)
	}
	fmt.Printf("Sent SIGTERM to ForgeADE daemon (PID %d); still exiting.\n", st.PID)
}

func runDaemonStatus() {
	st, err := readDaemonState()
	if err != nil || !isProcessAlive(st.PID) {
		fmt.Println("Status: stopped")
		return
	}
	healthy := checkHealth(st.ListenAddr)
	_, _, logPath, _ := daemonPaths()
	fmt.Println("Status: running")
	fmt.Printf("  PID:       %d\n", st.PID)
	fmt.Printf("  Health:    %v\n", healthy)
	fmt.Printf("  Listen:    http://%s\n", st.ListenAddr)
	if st.HostURL != "" {
		fmt.Printf("  Web URL:   %s\n", st.HostURL)
	}
	if st.Workspace != "" {
		fmt.Printf("  Workspace: %s\n", st.Workspace)
	}
	if !st.StartedAt.IsZero() {
		fmt.Printf("  Uptime:    %s\n", time.Since(st.StartedAt).Round(time.Second))
	}
	if logPath != "" {
		fmt.Printf("  Logs:      %s\n", logPath)
	}
}

func runDaemonLogs(args []string) {
	fs := flag.NewFlagSet("daemon logs", flag.ExitOnError)
	lines := fs.Int("n", 50, "number of trailing lines to show")
	follow := fs.Bool("f", false, "follow log output")
	_ = fs.Parse(args)

	_, _, logPath, err := daemonPaths()
	if err != nil {
		log.Fatalf("resolve log path: %v", err)
	}
	data, err := os.ReadFile(logPath)
	if err != nil {
		if errors.Is(err, os.ErrNotExist) {
			fmt.Printf("No daemon log yet at %s\n", logPath)
			return
		}
		log.Fatalf("read log: %v", err)
	}
	allLines := strings.Split(strings.TrimRight(string(data), "\n"), "\n")
	start := 0
	if *lines > 0 && len(allLines) > *lines {
		start = len(allLines) - *lines
	}
	for _, l := range allLines[start:] {
		fmt.Println(l)
	}
	if !*follow {
		return
	}
	f, err := os.Open(logPath)
	if err != nil {
		log.Fatalf("open log: %v", err)
	}
	defer f.Close()
	_, _ = f.Seek(int64(len(data)), io.SeekStart)
	buf := make([]byte, 4096)
	for {
		n, err := f.Read(buf)
		if n > 0 {
			_, _ = os.Stdout.Write(buf[:n])
		}
		if err != nil {
			time.Sleep(250 * time.Millisecond)
		}
	}
}

func runDaemonPair(args []string) {
	fs := flag.NewFlagSet("daemon pair", flag.ExitOnError)
	roleStr := fs.String("role", string(remote.RoleFullControl), "device role (view_only or full_control)")
	name := fs.String("name", "remote-web", "device name")
	origin := fs.String("origin", "", "web UI origin URL")
	hostURLFlag := fs.String("host-url", "", "daemon host URL")
	_ = fs.Parse(args)

	role := remote.Role(strings.TrimSpace(*roleStr))
	if !role.IsValid() {
		log.Fatalf("invalid --role %q", *roleStr)
	}

	st, err := readDaemonState()
	if err != nil || !isProcessAlive(st.PID) {
		log.Fatalf("daemon is not running; start it with `forge-ade daemon start`")
	}
	if strings.TrimSpace(*hostURLFlag) != "" {
		st.HostURL = strings.TrimSpace(*hostURLFlag)
	}

	store, err := remote.NewDeviceStore("")
	if err != nil {
		log.Fatalf("open device store: %v", err)
	}
	printPairingForDaemon(store, st, *origin, role, *name)
}

func printPairingForDaemon(store *remote.DeviceStore, st *daemonState, originCSV string, role remote.Role, name string) {
	origins := parseAllowedOrigins(originCSV)
	primaryOrigin := primaryOriginForPairing(origins, st.HostURL, st.ServeUI)
	hostURL := st.HostURL
	if hostURL == "" {
		hostURL = "http://" + st.ListenAddr
	}
	p, err := store.CreatePairing(primaryOrigin, hostURL, role, name)
	if err != nil {
		log.Fatalf("create pairing: %v", err)
	}
	fmt.Printf("\nPairing URL (%s): %s\n\n", p.Device.Role, p.URL)
	if qr := remote.FormatQRHalfBlocks(p.URL); qr != "" {
		fmt.Println(qr)
	}
}

func runDaemonService(args []string) {
	fs := flag.NewFlagSet("daemon service", flag.ExitOnError)
	install := fs.Bool("install", false, "write and enable the service file for the current user")
	listen := fs.String("listen", "127.0.0.1:42115", "listen address")
	workspace := fs.String("workspace", "", "workspace directory")
	_ = fs.Parse(args)

	exe, err := os.Executable()
	if err != nil {
		log.Fatalf("resolve executable: %v", err)
	}

	if runtime.GOOS == "darwin" {
		plist := fmt.Sprintf(`<?xml version="1.0" encoding="UTF-8"?>
<!DOCTYPE plist PUBLIC "-//Apple//DTD PLIST 1.0//EN" "http://www.apple.com/DTDs/PropertyList-1.0.dtd">
<plist version="1.0">
<dict>
  <key>Label</key><string>com.hasdev.forge-ade.daemon</string>
  <key>ProgramArguments</key>
  <array>
    <string>%s</string>
    <string>daemon</string>
    <string>start</string>
    <string>--foreground</string>
    <string>--listen</string>
    <string>%s</string>%s
  </array>
  <key>RunAtLoad</key><true/>
  <key>KeepAlive</key><true/>
</dict>
</plist>
`, exe, *listen, formatPlistWorkspace(*workspace))
		if !*install {
			fmt.Print(plist)
			return
		}
		home, _ := os.UserHomeDir()
		dest := filepath.Join(home, "Library", "LaunchAgents", "com.hasdev.forge-ade.daemon.plist")
		if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
			log.Fatalf("mkdir: %v", err)
		}
		if err := os.WriteFile(dest, []byte(plist), 0o644); err != nil {
			log.Fatalf("write plist: %v", err)
		}
		fmt.Printf("Installed launchd service to %s\nLoad with: launchctl load -w %s\n", dest, dest)
		return
	}

	// Linux systemd user unit
	wsArg := ""
	if strings.TrimSpace(*workspace) != "" {
		wsArg = " " + strings.TrimSpace(*workspace)
	}
	unit := fmt.Sprintf(`[Unit]
Description=ForgeADE Remote Daemon
After=network-online.target

[Service]
Type=simple
ExecStart=%s daemon start --foreground --listen %s%s
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
`, exe, *listen, wsArg)
	if !*install {
		fmt.Print(unit)
		return
	}
	home, _ := os.UserHomeDir()
	dest := filepath.Join(home, ".config", "systemd", "user", "forge-ade.service")
	if err := os.MkdirAll(filepath.Dir(dest), 0o755); err != nil {
		log.Fatalf("mkdir: %v", err)
	}
	if err := os.WriteFile(dest, []byte(unit), 0o644); err != nil {
		log.Fatalf("write unit: %v", err)
	}
	fmt.Printf("Installed systemd user unit to %s\nEnable with: systemctl --user enable --now forge-ade.service\n", dest)
}

func formatPlistWorkspace(ws string) string {
	ws = strings.TrimSpace(ws)
	if ws == "" {
		return ""
	}
	return "\n    <string>" + ws + "</string>"
}

func parseAllowedOrigins(csv string) []string {
	var origins []string
	for _, raw := range strings.Split(csv, ",") {
		if trimmed := strings.TrimSpace(raw); trimmed != "" {
			origins = append(origins, trimmed)
		}
	}
	if len(origins) == 0 {
		origins = []string{defaultRemoteOrigin}
	}
	return origins
}

func primaryOriginForPairing(origins []string, hostURL string, serveUI bool) string {
	if serveUI && strings.TrimSpace(hostURL) != "" {
		return strings.TrimSpace(hostURL)
	}
	for _, o := range origins {
		if o != "" && o != "*" {
			return o
		}
	}
	return defaultRemoteOrigin
}

func resolveHostURL(addr, hostURLFlag string, tailscale bool) string {
	if h := strings.TrimSpace(hostURLFlag); h != "" {
		return h
	}
	if tailscale {
		tsCtx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		tsURL, tsErr := remote.SetupTailscaleServe(tsCtx, addr)
		cancel()
		if tsErr == nil && tsURL != "" {
			log.Printf("Tailscale HTTPS serve active at %s", tsURL)
			return tsURL
		}
		log.Printf("Warning: Tailscale serve unavailable (%v); falling back to http://%s", tsErr, addr)
	}
	return "http://" + addr
}

func mustWebUI(serveUI bool) fs.FS {
	if !serveUI {
		return nil
	}
	webFS, err := remotepwa.DistFS()
	if err != nil {
		log.Printf("Warning: embedded web UI unavailable: %v", err)
		return nil
	}
	return webFS
}

func checkHealth(listenAddr string) bool {
	if strings.TrimSpace(listenAddr) == "" {
		return false
	}
	client := &http.Client{Timeout: 800 * time.Millisecond}
	resp, err := client.Get("http://" + listenAddr + "/health")
	if err != nil {
		return false
	}
	_ = resp.Body.Close()
	return resp.StatusCode == http.StatusOK
}
