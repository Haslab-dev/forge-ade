//go:build darwin

package music

/*
#cgo darwin CFLAGS: -fobjc-arc
#cgo darwin LDFLAGS: -framework AVFoundation -framework AudioToolbox -framework CoreAudio -framework Foundation

#include <stdlib.h>

int forge_music_play(const char *cpath);
void forge_music_pause(void);
void forge_music_resume(void);
void forge_music_stop(void);
int forge_get_system_volume(void);
int forge_set_system_volume(int pct);
*/
import "C"

import (
	"fmt"
	"sync"
	"unsafe"
)

var (
	activeMgrMu sync.Mutex
	activeMgr   *Manager
)

//export goMusicTrackFinished
func goMusicTrackFinished() {
	activeMgrMu.Lock()
	m := activeMgr
	activeMgrMu.Unlock()
	if m != nil {
		m.handleNativeTrackFinished()
	}
}

func (m *Manager) backendStart(trackPath string, _ int) error {
	activeMgrMu.Lock()
	activeMgr = m
	activeMgrMu.Unlock()

	cpath := C.CString(trackPath)
	defer C.free(unsafe.Pointer(cpath))
	if C.forge_music_play(cpath) != 0 {
		return fmt.Errorf("AVAudioPlayer failed to play %s", trackPath)
	}
	return nil
}

func (m *Manager) backendPause() {
	C.forge_music_pause()
}

func (m *Manager) backendResume() {
	C.forge_music_resume()
}

func (m *Manager) backendStop() {
	C.forge_music_stop()
}

func (m *Manager) backendGetVolume() (int, bool) {
	v := int(C.forge_get_system_volume())
	if v < 0 {
		return 0, false
	}
	return v, true
}

func (m *Manager) backendSetVolume(pct int) bool {
	return C.forge_set_system_volume(C.int(pct)) == 0
}
