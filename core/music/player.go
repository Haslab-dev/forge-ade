package music

import (
	"encoding/json"
	"fmt"
	"math/rand"
	"os"
	"os/exec"
	"path/filepath"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/google/uuid"
)

// SupportedAudioExts lists local audio file extensions supported by the player.
var SupportedAudioExts = map[string]bool{
	".mp3":  true,
	".m4a":  true,
	".wav":  true,
	".flac": true,
	".aac":  true,
	".ogg":  true,
	".opus": true,
	".aiff": true,
}

const (
	RepeatOff = "off"
	RepeatAll = "all"
	RepeatOne = "one"
)

// Track represents one local audio file in the user's playlist.
type Track struct {
	ID      string    `json:"id"`
	Path    string    `json:"path"`
	Title   string    `json:"title"`
	AddedAt time.Time `json:"addedAt"`
}

// Snapshot is a read-only view of the player state for UI rendering.
type Snapshot struct {
	Tracks     []Track
	CurrentIdx int
	Playing    bool
	Paused     bool
	Volume     int
	Shuffle    bool
	Repeat     string
}

type persistedPlaylist struct {
	Tracks     []Track `json:"tracks"`
	CurrentIdx int     `json:"currentIdx"`
	Volume     int     `json:"volume"`
	Shuffle    bool    `json:"shuffle"`
	Repeat     string  `json:"repeat"`
}

// Manager manages the local music playlist and zero-overhead native OS playback.
type Manager struct {
	mu       sync.Mutex
	path     string
	state    persistedPlaylist
	playing  bool
	paused   bool
	cmd      *exec.Cmd
	gen      uint64
	onChange func()
	rng      *rand.Rand
	skipExec bool // true in unit tests to avoid spawning real audio processes
}

// NewManager creates or loads the local music playlist from dataDir.
func NewManager(dataDir string) *Manager {
	m := &Manager{
		path: filepath.Join(dataDir, "music_playlist.json"),
		state: persistedPlaylist{
			CurrentIdx: 0,
			Volume:     70,
			Repeat:     RepeatAll,
		},
		rng: rand.New(rand.NewSource(time.Now().UnixNano())),
	}
	if dataDir != "" {
		if raw, err := os.ReadFile(m.path); err == nil {
			_ = json.Unmarshal(raw, &m.state)
		}
	}
	if m.state.Volume <= 0 || m.state.Volume > 100 {
		m.state.Volume = 70
	}
	if m.state.Repeat != RepeatOff && m.state.Repeat != RepeatAll && m.state.Repeat != RepeatOne {
		m.state.Repeat = RepeatAll
	}
	if m.state.CurrentIdx < 0 || m.state.CurrentIdx >= len(m.state.Tracks) {
		m.state.CurrentIdx = 0
	}
	return m
}

// SetOnChange registers a callback invoked when playback advances or state changes.
func (m *Manager) SetOnChange(fn func()) {
	m.mu.Lock()
	m.onChange = fn
	m.mu.Unlock()
}

func (m *Manager) notify() {
	m.mu.Lock()
	fn := m.onChange
	m.mu.Unlock()
	if fn != nil {
		fn()
	}
}

func (m *Manager) persistLocked() {
	if m.path == "" {
		return
	}
	_ = os.MkdirAll(filepath.Dir(m.path), 0o755)
	if data, err := json.MarshalIndent(m.state, "", "  "); err == nil {
		_ = os.WriteFile(m.path, data, 0o600)
	}
}

// IsSupportedAudio reports whether path has a supported audio extension.
func IsSupportedAudio(path string) bool {
	return SupportedAudioExts[strings.ToLower(filepath.Ext(strings.TrimSpace(path)))]
}

func cleanTrackTitle(path string) string {
	base := filepath.Base(path)
	ext := filepath.Ext(base)
	title := strings.TrimSuffix(base, ext)
	title = strings.TrimSpace(title)
	if title == "" {
		return base
	}
	return title
}

// AddFiles adds one or many local audio files, skipping duplicates and unsupported extensions.
func (m *Manager) AddFiles(paths []string) int {
	m.mu.Lock()
	existing := make(map[string]bool, len(m.state.Tracks))
	for _, t := range m.state.Tracks {
		existing[t.Path] = true
	}
	added := 0
	now := time.Now()
	for _, p := range paths {
		p = strings.TrimSpace(p)
		if p == "" || existing[p] || !IsSupportedAudio(p) {
			continue
		}
		if info, err := os.Stat(p); err != nil || info.IsDir() {
			continue
		}
		existing[p] = true
		m.state.Tracks = append(m.state.Tracks, Track{
			ID:      "trk-" + uuid.New().String()[:8],
			Path:    p,
			Title:   cleanTrackTitle(p),
			AddedAt: now,
		})
		added++
	}
	if added > 0 {
		m.persistLocked()
	}
	m.mu.Unlock()
	if added > 0 {
		m.notify()
	}
	return added
}

// AddFolder recursively scans dir (up to 500 tracks) and adds supported audio files.
func (m *Manager) AddFolder(dir string) int {
	var found []string
	const maxScan = 500
	_ = filepath.WalkDir(dir, func(path string, d os.DirEntry, err error) error {
		if err != nil {
			return nil
		}
		if d.IsDir() {
			if strings.HasPrefix(d.Name(), ".") && path != dir {
				return filepath.SkipDir
			}
			return nil
		}
		if IsSupportedAudio(path) {
			found = append(found, path)
			if len(found) >= maxScan {
				return filepath.SkipAll
			}
		}
		return nil
	})
	sort.Strings(found)
	return m.AddFiles(found)
}

// RemoveTrack removes a track by ID.
func (m *Manager) RemoveTrack(id string) {
	m.mu.Lock()
	idx := -1
	for i, t := range m.state.Tracks {
		if t.ID == id {
			idx = i
			break
		}
	}
	if idx < 0 {
		m.mu.Unlock()
		return
	}
	wasPlaying := m.playing && m.state.CurrentIdx == idx
	m.state.Tracks = append(m.state.Tracks[:idx], m.state.Tracks[idx+1:]...)
	if len(m.state.Tracks) == 0 {
		m.state.CurrentIdx = 0
		m.stopLocked()
	} else if m.state.CurrentIdx >= len(m.state.Tracks) {
		m.state.CurrentIdx = len(m.state.Tracks) - 1
	} else if idx < m.state.CurrentIdx {
		m.state.CurrentIdx--
	}
	if wasPlaying {
		m.stopLocked()
	}
	m.persistLocked()
	m.mu.Unlock()
	m.notify()
}

// Clear stops playback and removes all tracks from the playlist.
func (m *Manager) Clear() {
	m.mu.Lock()
	m.stopLocked()
	m.state.Tracks = nil
	m.state.CurrentIdx = 0
	m.persistLocked()
	m.mu.Unlock()
	m.notify()
}

// Snapshot returns a safe copy of the current playlist & playback state.
func (m *Manager) Snapshot() Snapshot {
	m.mu.Lock()
	defer m.mu.Unlock()
	tracks := make([]Track, len(m.state.Tracks))
	copy(tracks, m.state.Tracks)
	vol := m.state.Volume
	if !m.skipExec {
		if sysVol, ok := m.backendGetVolume(); ok {
			vol = sysVol
			m.state.Volume = sysVol
		}
	}
	return Snapshot{
		Tracks:     tracks,
		CurrentIdx: m.state.CurrentIdx,
		Playing:    m.playing,
		Paused:     m.paused,
		Volume:     vol,
		Shuffle:    m.state.Shuffle,
		Repeat:     m.state.Repeat,
	}
}

// CurrentTrack returns the active track if the playlist is non-empty.
func (m *Manager) CurrentTrack() (Track, bool) {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.state.CurrentIdx < 0 || m.state.CurrentIdx >= len(m.state.Tracks) {
		return Track{}, false
	}
	return m.state.Tracks[m.state.CurrentIdx], true
}

// PlayIndex starts playback of the track at idx.
func (m *Manager) PlayIndex(idx int) error {
	m.mu.Lock()
	if idx < 0 || idx >= len(m.state.Tracks) {
		m.mu.Unlock()
		return fmt.Errorf("track index out of range")
	}
	m.state.CurrentIdx = idx
	m.persistLocked()
	err := m.startCurrentLocked()
	m.mu.Unlock()
	m.notify()
	return err
}

// TogglePlayPause starts, pauses, or resumes playback.
func (m *Manager) TogglePlayPause() error {
	m.mu.Lock()
	if len(m.state.Tracks) == 0 {
		m.mu.Unlock()
		return fmt.Errorf("playlist is empty")
	}
	if !m.playing {
		err := m.startCurrentLocked()
		m.mu.Unlock()
		m.notify()
		return err
	}
	if m.paused {
		m.resumeLocked()
	} else {
		m.pauseLocked()
	}
	m.mu.Unlock()
	m.notify()
	return nil
}

// Next advances to the next track (respecting shuffle/repeat) and plays it.
func (m *Manager) Next() error {
	m.mu.Lock()
	n := len(m.state.Tracks)
	if n == 0 {
		m.mu.Unlock()
		return nil
	}
	if m.state.Shuffle && n > 1 {
		next := m.rng.Intn(n)
		if next == m.state.CurrentIdx {
			next = (next + 1) % n
		}
		m.state.CurrentIdx = next
	} else {
		m.state.CurrentIdx = (m.state.CurrentIdx + 1) % n
	}
	m.persistLocked()
	err := m.startCurrentLocked()
	m.mu.Unlock()
	m.notify()
	return err
}

// Prev goes back to the previous track and plays it.
func (m *Manager) Prev() error {
	m.mu.Lock()
	n := len(m.state.Tracks)
	if n == 0 {
		m.mu.Unlock()
		return nil
	}
	m.state.CurrentIdx--
	if m.state.CurrentIdx < 0 {
		m.state.CurrentIdx = n - 1
	}
	m.persistLocked()
	err := m.startCurrentLocked()
	m.mu.Unlock()
	m.notify()
	return err
}

// SetVolume updates playback volume (0..100), syncing directly with macOS system volume when supported.
func (m *Manager) SetVolume(pct int) {
	if pct < 0 {
		pct = 0
	}
	if pct > 100 {
		pct = 100
	}
	m.mu.Lock()
	m.state.Volume = pct
	synced := !m.skipExec && m.backendSetVolume(pct)
	wasPlaying := m.playing && !m.paused
	m.persistLocked()
	if wasPlaying && !synced {
		_ = m.startCurrentLocked()
	}
	m.mu.Unlock()
	m.notify()
}

// ToggleShuffle toggles shuffle mode.
func (m *Manager) ToggleShuffle() {
	m.mu.Lock()
	m.state.Shuffle = !m.state.Shuffle
	m.persistLocked()
	m.mu.Unlock()
	m.notify()
}

// CycleRepeat cycles through RepeatAll -> RepeatOne -> RepeatOff.
func (m *Manager) CycleRepeat() {
	m.mu.Lock()
	switch m.state.Repeat {
	case RepeatAll:
		m.state.Repeat = RepeatOne
	case RepeatOne:
		m.state.Repeat = RepeatOff
	default:
		m.state.Repeat = RepeatAll
	}
	m.persistLocked()
	m.mu.Unlock()
	m.notify()
}

// Close stops any active playback process cleanly.
func (m *Manager) Close() {
	m.mu.Lock()
	m.stopLocked()
	m.mu.Unlock()
}

func (m *Manager) stopLocked() {
	m.gen++
	m.playing = false
	m.paused = false
	if !m.skipExec {
		m.backendStop()
	}
}

func (m *Manager) pauseLocked() {
	if !m.playing || m.paused {
		return
	}
	if !m.skipExec {
		m.backendPause()
	}
	m.paused = true
}

func (m *Manager) resumeLocked() {
	if !m.playing || !m.paused {
		return
	}
	if !m.skipExec {
		m.backendResume()
	}
	m.paused = false
}

func (m *Manager) startCurrentLocked() error {
	m.stopLocked()
	if m.state.CurrentIdx < 0 || m.state.CurrentIdx >= len(m.state.Tracks) {
		return fmt.Errorf("no track selected")
	}
	track := m.state.Tracks[m.state.CurrentIdx]
	m.playing = true
	m.paused = false
	if m.skipExec {
		return nil
	}
	if err := m.backendStart(track.Path, m.state.Volume); err != nil {
		m.playing = false
		return err
	}
	return nil
}

func (m *Manager) handleNativeTrackFinished() {
	m.mu.Lock()
	n := len(m.state.Tracks)
	if n == 0 || !m.playing {
		m.playing = false
		m.paused = false
		m.mu.Unlock()
		m.notify()
		return
	}
	switch m.state.Repeat {
	case RepeatOne:
		_ = m.startCurrentLocked()
	case RepeatOff:
		if m.state.CurrentIdx+1 >= n && !m.state.Shuffle {
			m.playing = false
			m.paused = false
		} else {
			m.advanceIndexLocked()
			_ = m.startCurrentLocked()
		}
	default: // RepeatAll
		m.advanceIndexLocked()
		_ = m.startCurrentLocked()
	}
	m.persistLocked()
	m.mu.Unlock()
	m.notify()
}

func (m *Manager) advanceIndexLocked() {
	n := len(m.state.Tracks)
	if n == 0 {
		return
	}
	if m.state.Shuffle && n > 1 {
		next := m.rng.Intn(n)
		if next == m.state.CurrentIdx {
			next = (next + 1) % n
		}
		m.state.CurrentIdx = next
	} else {
		m.state.CurrentIdx = (m.state.CurrentIdx + 1) % n
	}
}
