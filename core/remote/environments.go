package remote

import (
	"bufio"
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"net"
	"net/http"
	"os"
	"os/exec"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"sync"
	"time"
)

// EnvironmentKind identifies how the desktop connects to a remote ForgeADE daemon.
type EnvironmentKind string

const (
	EnvKindSSH       EnvironmentKind = "ssh"
	EnvKindTailscale EnvironmentKind = "tailscale"
	EnvKindURL       EnvironmentKind = "url"
)

// RemoteEnvironment describes a saved remote VPS / machine running forge-ade daemon.
type RemoteEnvironment struct {
	ID           string          `json:"id"`
	Name         string          `json:"name"`
	Kind         EnvironmentKind `json:"kind"`
	Host         string          `json:"host,omitempty"`       // user@host for SSH
	SSHPort      int             `json:"sshPort,omitempty"`    // default 22
	RemotePort   int             `json:"remotePort,omitempty"` // default 42115
	LocalPort    int             `json:"localPort,omitempty"`  // assigned tunnel port
	URL          string          `json:"url,omitempty"`        // direct or Tailscale URL
	PairingToken string          `json:"pairingToken,omitempty"`
	Status       string          `json:"status,omitempty"` // "online", "connecting", "offline"
	LastError    string          `json:"lastError,omitempty"`
	LastSeenAt   time.Time       `json:"lastSeenAt,omitempty"`
}

// EnvironmentStore persists remote VPS environments to JSON.
type EnvironmentStore struct {
	mu   sync.RWMutex
	path string
	envs []RemoteEnvironment
}

// NewEnvironmentStore loads or initializes an EnvironmentStore at path.
func NewEnvironmentStore(path string) (*EnvironmentStore, error) {
	s := &EnvironmentStore{path: path}
	if path != "" {
		if data, err := os.ReadFile(path); err == nil && len(data) > 0 {
			_ = json.Unmarshal(data, &s.envs)
		}
	}
	return s, nil
}

func randomEnvID() string {
	var b [6]byte
	_, _ = rand.Read(b[:])
	return "env-" + hex.EncodeToString(b[:])
}

func (s *EnvironmentStore) saveLocked() error {
	if s.path == "" {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(s.path), 0o700); err != nil {
		return err
	}
	data, err := json.MarshalIndent(s.envs, "", "  ")
	if err != nil {
		return err
	}
	return os.WriteFile(s.path, data, 0o600)
}

// List returns a snapshot of all saved remote environments.
func (s *EnvironmentStore) List() []RemoteEnvironment {
	s.mu.RLock()
	defer s.mu.RUnlock()
	out := make([]RemoteEnvironment, len(s.envs))
	copy(out, s.envs)
	return out
}

// Get returns a single environment by ID.
func (s *EnvironmentStore) Get(id string) (RemoteEnvironment, bool) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	for _, e := range s.envs {
		if e.ID == id {
			return e, true
		}
	}
	return RemoteEnvironment{}, false
}

// Add validates and persists a new remote environment.
func (s *EnvironmentStore) Add(env RemoteEnvironment) (RemoteEnvironment, error) {
	env.Name = strings.TrimSpace(env.Name)
	env.Host = strings.TrimSpace(env.Host)
	env.URL = strings.TrimSpace(env.URL)
	if env.Kind == "" {
		if env.Host != "" {
			env.Kind = EnvKindSSH
		} else {
			env.Kind = EnvKindURL
		}
	}
	if env.Kind == EnvKindSSH && env.Host == "" {
		return RemoteEnvironment{}, fmt.Errorf("SSH host (user@host) is required")
	}
	if (env.Kind == EnvKindTailscale || env.Kind == EnvKindURL) && env.URL == "" {
		return RemoteEnvironment{}, fmt.Errorf("environment URL is required")
	}
	if env.Name == "" {
		if env.Host != "" {
			env.Name = env.Host
		} else {
			env.Name = env.URL
		}
	}
	if env.SSHPort <= 0 {
		env.SSHPort = 22
	}
	if env.RemotePort <= 0 {
		env.RemotePort = 42115
	}
	if env.ID == "" {
		env.ID = randomEnvID()
	}
	if env.Status == "" {
		env.Status = "offline"
	}

	s.mu.Lock()
	defer s.mu.Unlock()
	s.envs = append(s.envs, env)
	if err := s.saveLocked(); err != nil {
		return RemoteEnvironment{}, err
	}
	return env, nil
}

// Remove deletes an environment by ID.
func (s *EnvironmentStore) Remove(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	next := make([]RemoteEnvironment, 0, len(s.envs))
	for _, e := range s.envs {
		if e.ID != id {
			next = append(next, e)
		}
	}
	s.envs = next
	return s.saveLocked()
}

// SetStatus updates status, URL, localPort, and lastError for an environment.
func (s *EnvironmentStore) SetStatus(id, status, activeURL string, localPort int, lastErr string) {
	s.mu.Lock()
	defer s.mu.Unlock()
	for i := range s.envs {
		if s.envs[i].ID == id {
			s.envs[i].Status = status
			s.envs[i].LastError = lastErr
			if localPort > 0 {
				s.envs[i].LocalPort = localPort
			}
			if activeURL != "" && s.envs[i].Kind == EnvKindSSH {
				s.envs[i].URL = activeURL
			}
			if status == "online" {
				s.envs[i].LastSeenAt = time.Now()
			}
			_ = s.saveLocked()
			return
		}
	}
}

// BuildSSHTunnelArgs builds `ssh -N -L ...` arguments for tunneling to a remote daemon.
func BuildSSHTunnelArgs(env RemoteEnvironment, localPort int) ([]string, error) {
	host := strings.TrimSpace(env.Host)
	if host == "" {
		return nil, fmt.Errorf("SSH host is empty")
	}
	remotePort := env.RemotePort
	if remotePort <= 0 {
		remotePort = 42115
	}
	sshPort := env.SSHPort
	if sshPort <= 0 {
		sshPort = 22
	}
	if localPort <= 0 {
		return nil, fmt.Errorf("local port must be > 0")
	}
	args := []string{
		"-N",
		"-o", "ExitOnForwardFailure=yes",
		"-o", "ServerAliveInterval=15",
		"-o", "ServerAliveCountMax=3",
		"-o", "BatchMode=yes",
		"-p", strconv.Itoa(sshPort),
		"-L", fmt.Sprintf("127.0.0.1:%d:127.0.0.1:%d", localPort, remotePort),
		host,
	}
	return args, nil
}

// TunnelManager tracks active SSH port-forward tunnels to remote VPS daemons.
type TunnelManager struct {
	mu      sync.Mutex
	tunnels map[string]*activeTunnel
}

type activeTunnel struct {
	cmd       *exec.Cmd
	localPort int
	cancel    context.CancelFunc
}

func NewTunnelManager() *TunnelManager {
	return &TunnelManager{tunnels: make(map[string]*activeTunnel)}
}

func pickFreeLocalPort() (int, error) {
	ln, err := net.Listen("tcp", "127.0.0.1:0")
	if err != nil {
		return 0, err
	}
	defer ln.Close()
	addr, ok := ln.Addr().(*net.TCPAddr)
	if !ok {
		return 0, fmt.Errorf("unexpected listener address")
	}
	return addr.Port, nil
}

// StartTunnel launches an SSH local port-forward for env and waits briefly for the
// local port to accept connections.
func (tm *TunnelManager) StartTunnel(env RemoteEnvironment) (localPort int, localURL string, err error) {
	tm.StopTunnel(env.ID)

	port, err := pickFreeLocalPort()
	if err != nil {
		return 0, "", fmt.Errorf("allocate local port: %w", err)
	}
	args, err := BuildSSHTunnelArgs(env, port)
	if err != nil {
		return 0, "", err
	}

	ctx, cancel := context.WithCancel(context.Background())
	cmd := exec.CommandContext(ctx, "ssh", args...)
	if err := cmd.Start(); err != nil {
		cancel()
		return 0, "", fmt.Errorf("start ssh tunnel: %w", err)
	}

	// Wait up to 6s for the forwarded local port to open.
	deadline := time.Now().Add(6 * time.Second)
	target := fmt.Sprintf("127.0.0.1:%d", port)
	connected := false
	for time.Now().Before(deadline) {
		conn, dialErr := net.DialTimeout("tcp", target, 250*time.Millisecond)
		if dialErr == nil {
			_ = conn.Close()
			connected = true
			break
		}
		time.Sleep(150 * time.Millisecond)
	}
	if !connected {
		cancel()
		_ = cmd.Wait()
		return 0, "", fmt.Errorf("SSH tunnel did not become ready on %s", target)
	}

	tm.mu.Lock()
	tm.tunnels[env.ID] = &activeTunnel{cmd: cmd, localPort: port, cancel: cancel}
	tm.mu.Unlock()

	go func(id string, c *exec.Cmd) {
		_ = c.Wait()
		tm.mu.Lock()
		if cur, ok := tm.tunnels[id]; ok && cur.cmd == c {
			delete(tm.tunnels, id)
		}
		tm.mu.Unlock()
	}(env.ID, cmd)

	return port, "http://" + target, nil
}

// StopTunnel terminates an active SSH tunnel for envID.
func (tm *TunnelManager) StopTunnel(envID string) {
	tm.mu.Lock()
	t, ok := tm.tunnels[envID]
	if ok {
		delete(tm.tunnels, envID)
	}
	tm.mu.Unlock()
	if ok && t != nil {
		t.cancel()
		if t.cmd != nil && t.cmd.Process != nil {
			_ = t.cmd.Process.Kill()
		}
	}
}

// StopAll terminates all active SSH tunnels.
func (tm *TunnelManager) StopAll() {
	tm.mu.Lock()
	ids := make([]string, 0, len(tm.tunnels))
	for id := range tm.tunnels {
		ids = append(ids, id)
	}
	tm.mu.Unlock()
	for _, id := range ids {
		tm.StopTunnel(id)
	}
}

// ProbeEnvironment checks whether a remote ForgeADE daemon is reachable at baseURL.
func ProbeEnvironment(ctx context.Context, baseURL string) error {
	u := strings.TrimRight(strings.TrimSpace(baseURL), "/")
	if u == "" {
		return fmt.Errorf("empty URL")
	}
	req, err := http.NewRequestWithContext(ctx, http.MethodGet, u+"/api/remote/health", nil)
	if err != nil {
		return err
	}
	client := &http.Client{Timeout: 4 * time.Second}
	resp, err := client.Do(req)
	if err != nil {
		return err
	}
	_ = resp.Body.Close()
	if resp.StatusCode >= 500 {
		return fmt.Errorf("remote daemon returned HTTP %d", resp.StatusCode)
	}
	return nil
}

// BuildSystemdServiceUnit returns a systemd --user service unit for
// keeping `forge-ade daemon` alive on a Linux VPS.
func BuildSystemdServiceUnit(remotePort int) string {
	if remotePort <= 0 {
		remotePort = 42115
	}
	return fmt.Sprintf(`[Unit]
Description=ForgeADE Remote Agent Daemon
After=network-online.target
Wants=network-online.target

[Service]
Type=simple
ExecStart=%%h/.local/bin/forge-ade daemon --foreground --listen 127.0.0.1:%d
Restart=on-failure
RestartSec=3

[Install]
WantedBy=default.target
`, remotePort)
}

// BootstrapVPSDaemon installs the systemd --user unit on a Linux VPS over SSH
// and starts `forge-ade-daemon` (assuming `forge-ade` is installed on PATH or ~/.local/bin).
func BootstrapVPSDaemon(ctx context.Context, host string, sshPort, remotePort int) (string, error) {
	host = strings.TrimSpace(host)
	if host == "" {
		return "", fmt.Errorf("SSH host is required")
	}
	if sshPort <= 0 {
		sshPort = 22
	}
	unit := BuildSystemdServiceUnit(remotePort)
	script := fmt.Sprintf(`set -e
mkdir -p ~/.config/systemd/user ~/.local/bin
if ! command -v forge-ade >/dev/null 2>&1 && [ ! -x ~/.local/bin/forge-ade ]; then
  echo "forge-ade binary not found in PATH or ~/.local/bin/forge-ade" >&2
  exit 1
fi
if command -v forge-ade >/dev/null 2>&1 && [ ! -x ~/.local/bin/forge-ade ]; then
  ln -sf "$(command -v forge-ade)" ~/.local/bin/forge-ade
fi
cat > ~/.config/systemd/user/forge-ade-daemon.service << 'EOF'
%sEOF
systemctl --user daemon-reload
systemctl --user enable --now forge-ade-daemon.service
systemctl --user is-active forge-ade-daemon.service
`, unit)

	cmd := exec.CommandContext(ctx, "ssh", "-o", "BatchMode=yes", "-p", strconv.Itoa(sshPort), host, "bash", "-s")
	cmd.Stdin = strings.NewReader(script)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return string(out), fmt.Errorf("VPS bootstrap failed: %w (%s)", err, strings.TrimSpace(string(out)))
	}
	return strings.TrimSpace(string(out)), nil
}

var tryCloudflareRe = regexp.MustCompile(`https://[a-zA-Z0-9.-]+\.trycloudflare\.com`)

// StartCloudflaredTunnel launches `cloudflared tunnel --url http://<localAddr>`
// (quick tunnel fallback when Tailscale is unavailable) and waits
// for the generated trycloudflare.com URL.
func StartCloudflaredTunnel(ctx context.Context, localAddr string) (string, *exec.Cmd, error) {
	if _, err := exec.LookPath("cloudflared"); err != nil {
		return "", nil, fmt.Errorf("cloudflared not found on PATH")
	}
	target := strings.TrimSpace(localAddr)
	if !strings.HasPrefix(target, "http://") && !strings.HasPrefix(target, "https://") {
		target = "http://" + target
	}
	cmd := exec.CommandContext(ctx, "cloudflared", "tunnel", "--url", target, "--no-autoupdate")
	stderr, err := cmd.StderrPipe()
	if err != nil {
		return "", nil, err
	}
	if err := cmd.Start(); err != nil {
		return "", nil, err
	}

	urlCh := make(chan string, 1)
	go func() {
		scanner := bufio.NewScanner(stderr)
		for scanner.Scan() {
			line := scanner.Text()
			if m := tryCloudflareRe.FindString(line); m != "" {
				select {
				case urlCh <- m:
				default:
				}
				return
			}
		}
	}()

	select {
	case u := <-urlCh:
		return u, cmd, nil
	case <-time.After(15 * time.Second):
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return "", nil, fmt.Errorf("timed out waiting for cloudflared tunnel URL")
	case <-ctx.Done():
		if cmd.Process != nil {
			_ = cmd.Process.Kill()
		}
		return "", nil, ctx.Err()
	}
}
