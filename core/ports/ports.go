// Package ports discovers TCP listeners owned by terminal process trees and
// prioritizes them over unrelated user services (e.g. AirPlay on port 5000).
package ports

import (
	"context"
	"os"
	"os/exec"
	"runtime"
	"slices"
	"strconv"
	"strings"
	"sync"
	"time"
)

// Port describes a single listening TCP socket discovered on the host.
type Port struct {
	PID        int    `json:"pid"`
	Port       int    `json:"port"`
	Address    string `json:"address"`
	Command    string `json:"command,omitempty"`
	TerminalID string `json:"terminalId,omitempty"`
	Cwd        string `json:"cwd,omitempty"`
}

// Monitor periodically polls listening sockets and notifies subscribers on change.
type Monitor struct {
	roots   func() map[int]string
	scan    func(map[int]string) ([]Port, error)
	scanAll func() ([]Port, error)

	mu   sync.Mutex
	last []Port
	subs []chan []Port
}

// NewMonitor returns a Monitor backed by the platform `lsof` listener scanner.
// roots returns a map of terminal root PID -> terminal session ID.
func NewMonitor(roots func() map[int]string) *Monitor {
	return &Monitor{
		roots:   roots,
		scan:    scanTerminalPorts,
		scanAll: scanUserPorts,
	}
}

// Subscribe registers a listener notified whenever the detected port list changes.
func (m *Monitor) Subscribe() (<-chan []Port, func()) {
	ch := make(chan []Port, 4)
	m.mu.Lock()
	m.subs = append(m.subs, ch)
	m.mu.Unlock()
	return ch, func() {
		m.mu.Lock()
		defer m.mu.Unlock()
		for i, s := range m.subs {
			if s == ch {
				m.subs = append(m.subs[:i], m.subs[i+1:]...)
				close(ch)
				break
			}
		}
	}
}

// Last returns the most recently detected port snapshot.
func (m *Monitor) Last() []Port {
	m.mu.Lock()
	defer m.mu.Unlock()
	return append([]Port(nil), m.last...)
}

// List refreshes the listener snapshot and notifies subscribers if it changed.
func (m *Monitor) List() []Port {
	var r map[int]string
	if m.roots != nil {
		r = m.roots()
	}
	found, err := m.scan(r)
	if err != nil {
		return m.Last()
	}
	m.mu.Lock()
	changed := !slices.Equal(found, m.last)
	if changed {
		m.last = append([]Port(nil), found...)
		cp := append([]Port(nil), found...)
		for _, ch := range m.subs {
			select {
			case ch <- cp:
			default:
			}
		}
	}
	m.mu.Unlock()
	return found
}

// Dialable returns verified candidate listeners for the requested port.
// Listeners belonging to tracked terminal process trees always take priority
// over unrelated processes owned by the user (e.g. macOS AirPlay on :5000).
func (m *Monitor) Dialable(port int) ([]Port, error) {
	var r map[int]string
	if m.roots != nil {
		r = m.roots()
	}
	termPorts, err := m.scan(r)
	if err != nil {
		return nil, err
	}
	if os.Getuid() == 0 || slices.ContainsFunc(termPorts, func(p Port) bool { return p.Port == port }) {
		return filterByPort(termPorts, port), nil
	}
	userPorts, err := m.scanAll()
	if err != nil {
		return nil, err
	}
	return filterByPort(userPorts, port), nil
}

// Run polls every interval until ctx is canceled.
func (m *Monitor) Run(ctx context.Context, interval time.Duration) {
	if interval <= 0 {
		interval = 2 * time.Second
	}
	t := time.NewTicker(interval)
	defer t.Stop()
	for {
		select {
		case <-ctx.Done():
			return
		case <-t.C:
			m.List()
		}
	}
}

func filterByPort(ports []Port, port int) []Port {
	var out []Port
	for _, p := range ports {
		if p.Port == port {
			out = append(out, p)
		}
	}
	return out
}

// ParseLsofListen parses `lsof -nP -iTCP -sTCP:LISTEN -F pcFn` output into Port entries.
func ParseLsofListen(raw string) []Port {
	var out []Port
	var pid int
	var cmd string
	seen := make(map[string]bool)

	for _, line := range strings.Split(raw, "\n") {
		if len(line) < 2 {
			continue
		}
		tag := line[0]
		val := strings.TrimSpace(line[1:])
		switch tag {
		case 'p':
			pid, _ = strconv.Atoi(val)
			cmd = ""
		case 'c':
			cmd = val
		case 'n':
			addr, port, ok := parseAddrPort(val)
			if !ok || pid <= 0 {
				continue
			}
			key := strconv.Itoa(pid) + ":" + strconv.Itoa(port) + ":" + addr
			if seen[key] {
				continue
			}
			seen[key] = true
			out = append(out, Port{
				PID:     pid,
				Port:    port,
				Address: addr,
				Command: cmd,
			})
		}
	}
	return out
}

func parseAddrPort(s string) (addr string, port int, ok bool) {
	idx := strings.LastIndexByte(s, ':')
	if idx < 0 || idx+1 >= len(s) {
		return "", 0, false
	}
	p, err := strconv.Atoi(s[idx+1:])
	if err != nil || p <= 0 || p > 65535 {
		return "", 0, false
	}
	host := strings.Trim(s[:idx], "[]")
	if host == "*" {
		host = "127.0.0.1"
	}
	return host, p, true
}

func scanUserPorts() ([]Port, error) {
	if runtime.GOOS != "darwin" && runtime.GOOS != "linux" {
		return nil, nil
	}
	cmd := exec.Command("lsof", "-nP", "-iTCP", "-sTCP:LISTEN", "-F", "pcn")
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return nil, err
	}
	return ParseLsofListen(string(out)), nil
}

func scanTerminalPorts(roots map[int]string) ([]Port, error) {
	if len(roots) == 0 {
		return nil, nil
	}
	all, err := scanUserPorts()
	if err != nil {
		return nil, err
	}
	var out []Port
	for _, p := range all {
		if tid, ok := roots[p.PID]; ok {
			p.TerminalID = tid
			out = append(out, p)
		}
	}
	return out, nil
}
