//go:build !darwin

package watcher

import (
	"log"
	"os"
	"path/filepath"
	"strings"
	"sync"

	"github.com/Haslab-dev/RakitKode/events"
	"github.com/Haslab-dev/RakitKode/gitignore"
	"github.com/fsnotify/fsnotify"
)

type fsnotifyBackend struct {
	owner   *Watcher
	mu      sync.Mutex
	watcher *fsnotify.Watcher
	dirs    map[string]bool
	stopCh  chan struct{}
	running bool
}

func newWatchBackend(owner *Watcher) (watchBackend, error) {
	w, err := fsnotify.NewWatcher()
	if err != nil {
		return nil, err
	}
	return &fsnotifyBackend{
		owner:   owner,
		watcher: w,
		dirs:    make(map[string]bool),
		stopCh:  make(chan struct{}),
	}, nil
}

func (b *fsnotifyBackend) start() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.running {
		return nil
	}
	if b.watcher != nil {
		b.removeAllLocked()
		_ = b.watcher.Close()
	}
	fw, err := fsnotify.NewWatcher()
	if err != nil {
		log.Printf("watcher: failed to recreate: %v", err)
		return err
	}
	b.watcher = fw
	b.stopCh = make(chan struct{})
	b.running = true
	go b.loop(fw, b.stopCh)
	return nil
}

func (b *fsnotifyBackend) loop(fw *fsnotify.Watcher, stop <-chan struct{}) {
	if fw == nil {
		return
	}
	for {
		select {
		case event, ok := <-fw.Events:
			if !ok {
				return
			}
			b.handleEvent(event)

		case err, ok := <-fw.Errors:
			if !ok {
				return
			}
			log.Printf("file watcher error: %v", err)

		case <-stop:
			return
		}
	}
}

func (b *fsnotifyBackend) stop() {
	b.mu.Lock()
	if !b.running {
		b.mu.Unlock()
		return
	}
	b.running = false
	close(b.stopCh)
	// Explicitly remove watched paths before Close() to prevent fsnotify
	// kqueue/watch leaks if Close() marks closed before removing watches.
	b.removeAllLocked()
	fw := b.watcher
	b.watcher = nil
	b.dirs = make(map[string]bool)
	b.mu.Unlock()

	if fw != nil {
		_ = fw.Close()
	}
}

func (b *fsnotifyBackend) removeAllLocked() {
	if b.watcher == nil {
		return
	}
	for path := range b.dirs {
		_ = b.watcher.Remove(path)
	}
	b.dirs = make(map[string]bool)
}

func (b *fsnotifyBackend) watchDir(root string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !b.running || b.watcher == nil {
		return nil
	}
	gi := b.owner.getMatcher(root)
	return b.watchRecursiveLocked(root, gi)
}

func (b *fsnotifyBackend) watchRecursiveLocked(root string, gi *gitignore.Matcher) error {
	return filepath.Walk(root, func(path string, info os.FileInfo, err error) error {
		if err != nil {
			return nil
		}
		if info.IsDir() {
			rel, _ := filepath.Rel(root, path)
			if rel != "." && strings.Count(rel, string(filepath.Separator)) >= maxWatchDepth {
				return filepath.SkipDir
			}
			if isSnapshotPath(path) || isForgeAttachmentsPath(path) {
				return filepath.SkipDir
			}
			forge := isForgePath(path)
			if !forge && isPathSkipped(path) {
				return filepath.SkipDir
			}
			if !forge && gi != nil && rel != "." && rel != "" {
				parts := strings.Split(filepath.ToSlash(rel), "/")
				if gi.Match(parts, true) {
					return filepath.SkipDir
				}
			}
			if len(b.dirs) >= maxWatchedDirs {
				return filepath.SkipDir
			}
			if err := b.watcher.Add(path); err != nil {
				log.Printf("watcher: skip %s (%v)", path, err)
				return nil
			}
			b.dirs[path] = true
		}
		return nil
	})
}

func (b *fsnotifyBackend) unwatchDir(root string) error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.watcher == nil {
		return nil
	}
	cleanRoot := filepath.Clean(root)
	prefix := cleanRoot + string(filepath.Separator)
	for path := range b.dirs {
		if path == cleanRoot || strings.HasPrefix(path, prefix) {
			_ = b.watcher.Remove(path)
			delete(b.dirs, path)
		}
	}
	return nil
}

func (b *fsnotifyBackend) handleEvent(event fsnotify.Event) {
	exists, isDir := statExists(event.Name)
	if b.owner.shouldIgnorePath(event.Name, isDir) {
		return
	}

	var evtType events.EventType
	switch {
	case event.Op&fsnotify.Create != 0:
		evtType = events.FileCreated
		if isDir && !b.owner.shouldIgnorePath(event.Name, true) {
			b.mu.Lock()
			if b.running && b.watcher != nil && len(b.dirs) < maxWatchedDirs {
				if err := b.watcher.Add(event.Name); err == nil {
					b.dirs[event.Name] = true
				}
			}
			b.mu.Unlock()
		}

	case event.Op&fsnotify.Write != 0:
		evtType = events.FileChanged

	case event.Op&fsnotify.Remove != 0:
		evtType = events.FileDeleted
		b.mu.Lock()
		delete(b.dirs, event.Name)
		b.mu.Unlock()

	case event.Op&fsnotify.Rename != 0:
		if exists {
			evtType = events.FileCreated
		} else {
			evtType = events.FileDeleted
		}
		b.mu.Lock()
		delete(b.dirs, event.Name)
		b.mu.Unlock()

	case event.Op&fsnotify.Chmod != 0:
		return
	}

	b.owner.publishEvent(evtType, event.Name)
}
