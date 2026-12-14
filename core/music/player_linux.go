//go:build linux

package music

import (
	"fmt"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
	"syscall"
)

var reLinuxPct = regexp.MustCompile(`(\d+)%`)

func (m *Manager) backendStart(trackPath string, volumePct int) error {
	var cmd *exec.Cmd
	if p, err := exec.LookPath("mpv"); err == nil {
		cmd = exec.Command(p, "--no-video", "--really-quiet", fmt.Sprintf("--volume=%d", volumePct), trackPath)
	} else if p, err := exec.LookPath("ffplay"); err == nil {
		cmd = exec.Command(p, "-nodisp", "-autoexit", "-loglevel", "quiet", "-volume", fmt.Sprintf("%d", volumePct), trackPath)
	} else if p, err := exec.LookPath("paplay"); err == nil {
		cmd = exec.Command(p, trackPath)
	}
	if cmd == nil {
		return fmt.Errorf("no supported audio player found on linux (install mpv or ffplay)")
	}
	if err := cmd.Start(); err != nil {
		return err
	}
	m.cmd = cmd
	gen := m.gen
	go func(c *exec.Cmd, myGen uint64) {
		err := c.Wait()
		m.mu.Lock()
		if m.gen != myGen {
			m.mu.Unlock()
			return
		}
		m.cmd = nil
		if err != nil {
			m.playing = false
			m.paused = false
			m.mu.Unlock()
			m.notify()
			return
		}
		m.mu.Unlock()
		m.handleNativeTrackFinished()
	}(cmd, gen)
	return nil
}

func (m *Manager) backendPause() {
	if m.cmd != nil && m.cmd.Process != nil {
		_ = syscall.Kill(m.cmd.Process.Pid, syscall.SIGSTOP)
	}
}

func (m *Manager) backendResume() {
	if m.cmd != nil && m.cmd.Process != nil {
		_ = syscall.Kill(m.cmd.Process.Pid, syscall.SIGCONT)
	}
}

func (m *Manager) backendStop() {
	if m.cmd != nil && m.cmd.Process != nil {
		_ = syscall.Kill(m.cmd.Process.Pid, syscall.SIGCONT)
		_ = m.cmd.Process.Kill()
		m.cmd = nil
	}
}

func (m *Manager) backendGetVolume() (int, bool) {
	if p, err := exec.LookPath("wpctl"); err == nil {
		if out, err := exec.Command(p, "get-volume", "@DEFAULT_AUDIO_SINK@").Output(); err == nil {
			// Output format: "Volume: 0.70"
			fields := strings.Fields(string(out))
			if len(fields) >= 2 {
				if f, err := strconv.ParseFloat(fields[1], 64); err == nil {
					v := int(f*100 + 0.5)
					if v < 0 {
						v = 0
					}
					if v > 100 {
						v = 100
					}
					return v, true
				}
			}
		}
	}
	if p, err := exec.LookPath("pactl"); err == nil {
		if out, err := exec.Command(p, "get-sink-volume", "@DEFAULT_SINK@").Output(); err == nil {
			if match := reLinuxPct.FindStringSubmatch(string(out)); len(match) >= 2 {
				if v, err := strconv.Atoi(match[1]); err == nil {
					if v > 100 {
						v = 100
					}
					return v, true
				}
			}
		}
	}
	return 0, false
}

func (m *Manager) backendSetVolume(pct int) bool {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	if p, err := exec.LookPath("wpctl"); err == nil {
		if exec.Command(p, "set-volume", "@DEFAULT_AUDIO_SINK@", fmt.Sprintf("%d%%", pct)).Run() == nil {
			return true
		}
	}
	if p, err := exec.LookPath("pactl"); err == nil {
		if exec.Command(p, "set-sink-volume", "@DEFAULT_SINK@", fmt.Sprintf("%d%%", pct)).Run() == nil {
			return true
		}
	}
	return false
}
