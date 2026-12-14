//go:build !darwin && !linux && !windows

package music

import "fmt"

func (m *Manager) backendStart(_ string, _ int) error {
	return fmt.Errorf("local audio playback not supported on this platform")
}

func (m *Manager) backendPause()  {}
func (m *Manager) backendResume() {}
func (m *Manager) backendStop()   {}

func (m *Manager) backendGetVolume() (int, bool) { return 0, false }
func (m *Manager) backendSetVolume(_ int) bool   { return false }
