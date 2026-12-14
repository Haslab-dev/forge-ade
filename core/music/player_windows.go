//go:build windows

package music

import (
	"fmt"
	"strings"
	"syscall"
	"time"
	"unsafe"
)

var (
	winmm              = syscall.NewLazyDLL("winmm.dll")
	procMciSendStringW = winmm.NewProc("mciSendStringW")
	procWaveOutGetVol  = winmm.NewProc("waveOutGetVolume")
	procWaveOutSetVol  = winmm.NewProc("waveOutSetVolume")
)

const winAlias = "forgemusic"

func mciSend(cmd string) (string, error) {
	ptr, err := syscall.UTF16PtrFromString(cmd)
	if err != nil {
		return "", err
	}
	var buf [256]uint16
	r1, _, _ := procMciSendStringW.Call(
		uintptr(unsafe.Pointer(ptr)),
		uintptr(unsafe.Pointer(&buf[0])),
		uintptr(len(buf)),
		0,
	)
	if r1 != 0 {
		return "", fmt.Errorf("mci error %d for %q", r1, cmd)
	}
	return syscall.UTF16ToString(buf[:]), nil
}

func (m *Manager) backendStart(trackPath string, volumePct int) error {
	_, _ = mciSend("close " + winAlias)
	if _, err := mciSend(fmt.Sprintf(`open "%s" type mpegvideo alias %s`, trackPath, winAlias)); err != nil {
		return err
	}
	// MCI volume range is 0..1000
	_, _ = mciSend(fmt.Sprintf("setaudio %s volume to %d", winAlias, volumePct*10))
	if _, err := mciSend("play " + winAlias); err != nil {
		_, _ = mciSend("close " + winAlias)
		return err
	}
	gen := m.gen
	go func(myGen uint64) {
		ticker := time.NewTicker(750 * time.Millisecond)
		defer ticker.Stop()
		for range ticker.C {
			m.mu.Lock()
			if m.gen != myGen || !m.playing {
				m.mu.Unlock()
				return
			}
			paused := m.paused
			m.mu.Unlock()
			if paused {
				continue
			}
			st, err := mciSend("status " + winAlias + " mode")
			if err != nil {
				return
			}
			if strings.EqualFold(strings.TrimSpace(st), "stopped") {
				m.handleNativeTrackFinished()
				return
			}
		}
	}(gen)
	return nil
}

func (m *Manager) backendPause() {
	_, _ = mciSend("pause " + winAlias)
}

func (m *Manager) backendResume() {
	_, _ = mciSend("resume " + winAlias)
}

func (m *Manager) backendStop() {
	_, _ = mciSend("stop " + winAlias)
	_, _ = mciSend("close " + winAlias)
}

func (m *Manager) backendGetVolume() (int, bool) {
	var vol uint32
	r1, _, _ := procWaveOutGetVol.Call(0, uintptr(unsafe.Pointer(&vol)))
	if r1 != 0 {
		return 0, false
	}
	left := vol & 0xFFFF
	return int((uint32(left)*100 + 32767) / 65535), true
}

func (m *Manager) backendSetVolume(pct int) bool {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	v16 := uint32((pct * 65535) / 100)
	both := (v16 << 16) | v16
	r1, _, _ := procWaveOutSetVol.Call(0, uintptr(both))
	_, _ = mciSend(fmt.Sprintf("setaudio %s volume to %d", winAlias, pct*10))
	return r1 == 0
}
