package remote

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"os"
	"os/exec"
	"strings"
	"time"
)

const defaultRemotePort = "42115"

func findTailscaleBinary() string {
	if p, err := exec.LookPath("tailscale"); err == nil && p != "" {
		return p
	}
	// macOS .app bundles launched from Finder/Spotlight lack /usr/local/bin and Homebrew in PATH.
	candidates := []string{
		"/Applications/Tailscale.app/Contents/MacOS/Tailscale",
		"/usr/local/bin/tailscale",
		"/opt/homebrew/bin/tailscale",
	}
	for _, c := range candidates {
		if info, err := os.Stat(c); err == nil && !info.IsDir() {
			return c
		}
	}
	return "tailscale"
}

// tailscaleCmd builds an exec.Cmd for the Tailscale CLI with TERM set so that
// macOS Tailscale.app's binary runs in CLI mode even when launched from a GUI .app bundle.
func tailscaleCmd(ctx context.Context, bin string, args ...string) *exec.Cmd {
	cmd := exec.CommandContext(ctx, bin, args...)
	env := os.Environ()
	hasTerm := false
	for _, e := range env {
		if strings.HasPrefix(e, "TERM=") && len(e) > len("TERM=") {
			hasTerm = true
			break
		}
	}
	if !hasTerm {
		env = append(env, "TERM=xterm-256color")
	}
	cmd.Env = env
	return cmd
}

type tailscaleStatus struct {
	BackendState string `json:"BackendState"`
	HaveNodeKey  bool   `json:"HaveNodeKey"`
	Self         struct {
		DNSName string `json:"DNSName"`
	} `json:"Self"`
}

// ParseTailscaleDNSName extracts the MagicDNS hostname from `tailscale status --json`
// output, verifying that the Tailscale backend is Running and Self.DNSName is non-empty.
func ParseTailscaleDNSName(statusJSON []byte) (string, error) {
	if len(bytes.TrimSpace(statusJSON)) == 0 {
		return "", errors.New("empty tailscale status output")
	}

	var status tailscaleStatus
	if err := json.Unmarshal(statusJSON, &status); err != nil {
		return "", fmt.Errorf("parse tailscale status json: %w", err)
	}

	if status.BackendState != "Running" {
		return "", fmt.Errorf("tailscale backend state is %q (expected \"Running\")", status.BackendState)
	}

	dnsName := strings.TrimSpace(status.Self.DNSName)
	dnsName = strings.TrimRight(dnsName, ".")
	if dnsName == "" {
		return "", errors.New("tailscale Self.DNSName is empty (MagicDNS may be disabled)")
	}

	return dnsName, nil
}

// SetupTailscaleServe detects the local Tailscale MagicDNS name and configures
// `tailscale serve --bg <port>` to proxy HTTPS traffic to listenAddr.
func SetupTailscaleServe(ctx context.Context, listenAddr string) (string, error) {
	port := extractPort(listenAddr, defaultRemotePort)
	bin := findTailscaleBinary()

	runStatus := func() ([]byte, error) {
		statusCmd := tailscaleCmd(ctx, bin, "status", "--json")
		var statusOut, statusErr bytes.Buffer
		statusCmd.Stdout = &statusOut
		statusCmd.Stderr = &statusErr
		if err := statusCmd.Run(); err != nil {
			msg := strings.TrimSpace(statusErr.String())
			if msg != "" {
				return nil, fmt.Errorf("tailscale status --json: %w (%s)", err, msg)
			}
			return nil, fmt.Errorf("tailscale status --json: %w", err)
		}
		return statusOut.Bytes(), nil
	}

	statusBytes, err := runStatus()
	if err != nil {
		return "", err
	}

	var rawStatus tailscaleStatus
	if jsonErr := json.Unmarshal(statusBytes, &rawStatus); jsonErr == nil {
		if rawStatus.BackendState == "Stopped" && rawStatus.HaveNodeKey {
			upCtx, cancel := context.WithTimeout(ctx, 5*time.Second)
			upCmd := tailscaleCmd(upCtx, bin, "up", "--timeout=5s")
			_ = upCmd.Run()
			cancel()
			if refreshed, refErr := runStatus(); refErr == nil {
				statusBytes = refreshed
			}
		}
	}

	dnsName, err := ParseTailscaleDNSName(statusBytes)
	if err != nil {
		return "", err
	}

	serveCmd := tailscaleCmd(ctx, bin, "serve", "--bg", port)
	var serveErr bytes.Buffer
	serveCmd.Stderr = &serveErr
	if err := serveCmd.Run(); err != nil {
		msg := strings.TrimSpace(serveErr.String())
		if msg != "" {
			return "", fmt.Errorf("tailscale serve --bg %s: %w (%s)", port, err, msg)
		}
		return "", fmt.Errorf("tailscale serve --bg %s: %w", port, err)
	}

	return "https://" + dnsName, nil
}

func extractPort(listenAddr, fallback string) string {
	addr := strings.TrimSpace(listenAddr)
	if addr == "" {
		return fallback
	}
	if _, port, err := net.SplitHostPort(addr); err == nil && port != "" {
		return port
	}
	return fallback
}
