package watcher

import (
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Haslab-dev/RakitKode/events"
	"github.com/Haslab-dev/RakitKode/gitignore"
	"github.com/Haslab-dev/RakitKode/ignore"
)

type watchBackend interface {
	start() error
	stop()
	watchDir(root string) error
	unwatchDir(root string) error
}

// Watcher monitors the filesystem for changes and publishes events.
type Watcher struct {
	bus      *events.Bus
	backend  watchBackend
	mu       sync.RWMutex
	matchers map[string]*gitignore.Matcher
	running  bool
}

// New creates a new file watcher.
func New(bus *events.Bus) (*Watcher, error) {
	w := &Watcher{
		bus:      bus,
		matchers: make(map[string]*gitignore.Matcher),
	}
	b, err := newWatchBackend(w)
	if err != nil {
		return nil, err
	}
	w.backend = b
	return w, nil
}

// Start begins watching directories and publishing events.
func (w *Watcher) Start() {
	w.mu.Lock()
	defer w.mu.Unlock()

	if w.running {
		return
	}
	if w.backend == nil {
		b, err := newWatchBackend(w)
		if err != nil {
			return
		}
		w.backend = b
	}
	if err := w.backend.start(); err != nil {
		return
	}
	w.running = true
}

// Stop stops the file watcher and releases all OS watch resources.
func (w *Watcher) Stop() {
	w.mu.Lock()
	if !w.running {
		w.mu.Unlock()
		return
	}
	w.running = false
	w.matchers = make(map[string]*gitignore.Matcher)
	b := w.backend
	w.mu.Unlock()

	if b != nil {
		b.stop()
	}
}

// WatchDir adds a directory and all its subdirectories to the watch list.
func (w *Watcher) WatchDir(root string) error {
	cleanRoot := filepath.Clean(root)
	gi := gitignore.Load(cleanRoot)

	w.mu.Lock()
	if gi != nil {
		w.matchers[cleanRoot] = gi
	}
	b := w.backend
	w.mu.Unlock()

	if b == nil {
		return nil
	}
	return b.watchDir(cleanRoot)
}

// UnwatchDir removes a directory from the watch list.
func (w *Watcher) UnwatchDir(root string) error {
	cleanRoot := filepath.Clean(root)

	w.mu.Lock()
	delete(w.matchers, cleanRoot)
	b := w.backend
	w.mu.Unlock()

	if b == nil {
		return nil
	}
	return b.unwatchDir(cleanRoot)
}

func (w *Watcher) getMatcher(root string) *gitignore.Matcher {
	w.mu.RLock()
	defer w.mu.RUnlock()
	return w.matchers[filepath.Clean(root)]
}

func (w *Watcher) isGitIgnored(path string, isDir bool) bool {
	w.mu.RLock()
	defer w.mu.RUnlock()

	clean := filepath.Clean(path)
	for root, gi := range w.matchers {
		if gi == nil {
			continue
		}
		if clean == root || strings.HasPrefix(clean, root+string(filepath.Separator)) {
			rel, err := filepath.Rel(root, clean)
			if err == nil && rel != "." && rel != "" {
				parts := strings.Split(filepath.ToSlash(rel), "/")
				if gi.Match(parts, isDir) {
					return true
				}
			}
		}
	}
	return false
}

func (w *Watcher) shouldIgnorePath(path string, isDir bool) bool {
	if isSnapshotPath(path) || isForgeAttachmentsPath(path) {
		return true
	}
	forge := isForgePath(path)
	if !forge && isPathSkipped(path) {
		return true
	}
	if !forge && w.isGitIgnored(path, isDir) {
		return true
	}
	return false
}

func (w *Watcher) publishEvent(eventType events.EventType, path string) {
	if w.bus == nil {
		return
	}
	w.bus.Publish(events.Event{
		Type: eventType,
		Data: map[string]interface{}{
			"path": path,
		},
	})
}

// maxWatchDepth limits how deep we recurse when adding dirs on kqueue/inotify backends.
const maxWatchDepth = 8

// maxWatchedDirs caps the total number of directories we watch on kqueue/inotify backends.
const maxWatchedDirs = 500

func isSkipped(name string) bool {
	return ignore.Name(name)
}

func isSnapshotPath(path string) bool {
	if path == "" {
		return false
	}
	clean := filepath.ToSlash(path)
	return strings.Contains(clean, "/.forge/snapshots") || strings.HasSuffix(clean, "/.forge/snapshots")
}

func isForgeAttachmentsPath(path string) bool {
	if path == "" {
		return false
	}
	clean := filepath.ToSlash(path)
	return strings.Contains(clean, "/.forge/attachments") || strings.HasSuffix(clean, "/.forge/attachments")
}

func isPathSkipped(path string) bool {
	if path == "" {
		return false
	}
	clean := filepath.ToSlash(path)
	parts := strings.Split(clean, "/")
	for _, part := range parts {
		if part != "" && isSkipped(part) {
			return true
		}
	}
	return false
}

// isForgePath reports whether path lives inside a `.forge/` directory (e.g.
// `.forge/board_tasks.json`). Forge-owned files are often gitignored and sit
// next to junk-skip names, but the board watcher and engine depend on their
// events — they are never filtered out, only heavy subtrees like snapshots/attachments.
func isForgePath(path string) bool {
	if path == "" {
		return false
	}
	for _, part := range strings.Split(filepath.ToSlash(path), "/") {
		if part == ".forge" {
			return true
		}
	}
	return false
}

// statExists checks whether path currently exists and whether it is a directory.
func statExists(path string) (exists bool, isDir bool) {
	fi, err := os.Lstat(path)
	if err != nil {
		return false, false
	}
	return true, fi.IsDir()
}
