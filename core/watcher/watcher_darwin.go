//go:build darwin

package watcher

import (
	"errors"
	"fmt"
	"path/filepath"
	"runtime"
	"strings"
	"sync"
	"syscall"
	"time"
	"unsafe"

	"github.com/Haslab-dev/RakitKode/events"
	"github.com/ebitengine/purego"
)

// macOS FSEvents backend: watches an entire directory tree with one
// FSEventStream per root and zero open file descriptors per file or subdir,
// avoiding macOS kern.maxfilesperproc exhaustion and fsnotify's kqueue FD leaks.

const (
	fseNoDefer    uint32 = 0x00000002 // kFSEventStreamCreateFlagNoDefer
	fseWatchRoot  uint32 = 0x00000004 // kFSEventStreamCreateFlagWatchRoot
	fseFileEvents uint32 = 0x00000010 // kFSEventStreamCreateFlagFileEvents

	fseMustScanSubDirs uint32 = 0x00000001
	fseUserDropped     uint32 = 0x00000002
	fseKernelDropped   uint32 = 0x00000004
	fseEventIdsWrapped uint32 = 0x00000008
	fseHistoryDone     uint32 = 0x00000010
	fseRootChanged     uint32 = 0x00000020
	fseItemCreated     uint32 = 0x00000100
	fseItemRemoved     uint32 = 0x00000200
	fseItemInodeMeta   uint32 = 0x00000400
	fseItemRenamed     uint32 = 0x00000800
	fseItemModified    uint32 = 0x00001000
	fseItemIsDir       uint32 = 0x00020000

	fseLatency            = 0.01
	fseUTF8        uint32 = 0x08000100
	cfFramework           = "/System/Library/Frameworks/CoreFoundation.framework/CoreFoundation"
	csFramework           = "/System/Library/Frameworks/CoreServices.framework/CoreServices"
	fseFramework          = "/System/Library/Frameworks/CoreServices.framework/Frameworks/FSEvents.framework/FSEvents"
	eventChanLimit        = 4096
)

var (
	fseStreamCreate     func(alloc, callback uintptr, context *fseContext, paths uintptr, sinceWhen uint64, latency float64, flags uint32) uintptr
	fseStreamStart      func(stream uintptr) uint8
	fseStreamStop       func(stream uintptr)
	fseStreamInvalidate func(stream uintptr)
	fseStreamRelease    func(stream uintptr)
	fseStreamSetQueue   func(stream, queue uintptr)

	cfStringCreateWithCString func(alloc uintptr, s *byte, encoding uint32) uintptr
	cfArrayCreate             func(alloc uintptr, values *uintptr, n int, callbacks uintptr) uintptr
	cfRelease                 func(obj uintptr)
	kCFTypeArrayCallBacks     uintptr

	watchQueueCreate func(label *byte, attr uintptr) uintptr
	dispatchSyncF    func(queue, context, work uintptr)
	libcRealpath     func(path, resolved *byte) uintptr

	fseCallback uintptr
	fseFlush    uintptr
	fseQueue    uintptr
	fseInitOnce sync.Once
	fseInitErr  error
)

func initFSEvents() error {
	fseInitOnce.Do(func() {
		libCF, err := purego.Dlopen(cfFramework, purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			fseInitErr = fmt.Errorf("watcher: dlopen CoreFoundation: %w", err)
			return
		}
		libCS, err := purego.Dlopen(csFramework, purego.RTLD_GLOBAL|purego.RTLD_NOW)
		if err != nil {
			fseInitErr = fmt.Errorf("watcher: dlopen CoreServices: %w", err)
			return
		}
		libFSE := libCS
		if h, err := purego.Dlopen(fseFramework, purego.RTLD_GLOBAL|purego.RTLD_NOW); err == nil {
			libFSE = h
		}

		cbSym, err := purego.Dlsym(libCF, "kCFTypeArrayCallBacks")
		if err != nil {
			fseInitErr = fmt.Errorf("watcher: dlsym kCFTypeArrayCallBacks: %w", err)
			return
		}
		kCFTypeArrayCallBacks = cbSym

		purego.RegisterLibFunc(&fseStreamCreate, libFSE, "FSEventStreamCreate")
		purego.RegisterLibFunc(&fseStreamStart, libFSE, "FSEventStreamStart")
		purego.RegisterLibFunc(&fseStreamStop, libFSE, "FSEventStreamStop")
		purego.RegisterLibFunc(&fseStreamInvalidate, libFSE, "FSEventStreamInvalidate")
		purego.RegisterLibFunc(&fseStreamRelease, libFSE, "FSEventStreamRelease")
		purego.RegisterLibFunc(&fseStreamSetQueue, libFSE, "FSEventStreamSetDispatchQueue")

		purego.RegisterLibFunc(&cfStringCreateWithCString, libCF, "CFStringCreateWithCString")
		purego.RegisterLibFunc(&cfArrayCreate, libCF, "CFArrayCreate")
		purego.RegisterLibFunc(&cfRelease, libCF, "CFRelease")

		purego.RegisterLibFunc(&watchQueueCreate, purego.RTLD_DEFAULT, "dispatch_queue_create")
		purego.RegisterLibFunc(&dispatchSyncF, purego.RTLD_DEFAULT, "dispatch_sync_f")

		realpathSym := "realpath$DARWIN_EXTSN"
		if _, err := purego.Dlsym(purego.RTLD_DEFAULT, realpathSym); err != nil {
			realpathSym = "realpath"
		}
		purego.RegisterLibFunc(&libcRealpath, purego.RTLD_DEFAULT, realpathSym)

		fseCallback = purego.NewCallback(fseEventCallback)
		fseFlush = purego.NewCallback(func() {})
		label := []byte("com.haslab.forge-ade.watcher\x00")
		fseQueue = watchQueueCreate(&label[0], 0)
		if fseQueue == 0 {
			fseInitErr = errors.New("watcher: dispatch_queue_create returned nil")
			return
		}
	})
	return fseInitErr
}

type fseContext struct {
	version         uintptr
	info            uintptr
	retain          uintptr
	release         uintptr
	copyDescription uintptr
}

type fseEventMsg struct {
	streamID uint64
	path     string
	flags    uint32
}

type fseStream struct {
	id        uint64
	origRoot  string
	realRoot  string
	startedAt time.Time
	stream    uintptr
	started   bool
	ctx       fseContext
	backend   *darwinBackend
}

var fseRegistry = struct {
	sync.RWMutex
	nextID uint64
	byID   map[uint64]*fseStream
}{
	byID: make(map[uint64]*fseStream),
}

func fseEventCallback(_, info, numEvents, paths, flags, _ uintptr) uintptr {
	if info == 0 || numEvents == 0 {
		return 0
	}
	id := uint64(info)
	fseRegistry.RLock()
	s := fseRegistry.byID[id]
	fseRegistry.RUnlock()
	if s == nil {
		return 0
	}

	eventPaths := *(*unsafe.Pointer)(unsafe.Pointer(&paths))
	eventFlags := *(*unsafe.Pointer)(unsafe.Pointer(&flags))
	for i := uintptr(0); i < numEvents; i++ {
		p := *(*uintptr)(unsafe.Add(eventPaths, i*unsafe.Sizeof(uintptr(0))))
		if p == 0 {
			continue
		}
		path := cStringCopy(*(*unsafe.Pointer)(unsafe.Pointer(&p)))
		flag := *(*uint32)(unsafe.Add(eventFlags, i*4))
		s.backend.enqueue(fseEventMsg{
			streamID: id,
			path:     path,
			flags:    flag,
		})
	}
	return 0
}

func cStringCopy(p unsafe.Pointer) string {
	n := 0
	for *(*byte)(unsafe.Add(p, n)) != 0 {
		n++
	}
	return string(unsafe.Slice((*byte)(p), n))
}

func canonicalPath(path string) string {
	in := append([]byte(path), 0)
	var out [1024]byte
	if libcRealpath(&in[0], &out[0]) == 0 {
		return filepath.Clean(path)
	}
	for i, c := range out {
		if c == 0 {
			return string(out[:i])
		}
	}
	return filepath.Clean(path)
}

type darwinBackend struct {
	owner   *Watcher
	mu      sync.Mutex
	streams map[string]*fseStream // keyed by origRoot
	byID    map[uint64]*fseStream
	seen    map[string]bool
	eventCh chan fseEventMsg
	stopCh  chan struct{}
	running bool
}

func newWatchBackend(owner *Watcher) (watchBackend, error) {
	if err := initFSEvents(); err != nil {
		return nil, err
	}
	return &darwinBackend{
		owner:   owner,
		streams: make(map[string]*fseStream),
		byID:    make(map[uint64]*fseStream),
		seen:    make(map[string]bool),
	}, nil
}

func (b *darwinBackend) start() error {
	b.mu.Lock()
	defer b.mu.Unlock()
	if b.running {
		return nil
	}
	b.eventCh = make(chan fseEventMsg, eventChanLimit)
	b.stopCh = make(chan struct{})
	b.running = true
	go b.loop(b.eventCh, b.stopCh)
	return nil
}

func (b *darwinBackend) stop() {
	b.mu.Lock()
	if !b.running {
		b.mu.Unlock()
		return
	}
	b.running = false
	stopCh := b.stopCh
	streams := make([]*fseStream, 0, len(b.streams))
	for _, s := range b.streams {
		streams = append(streams, s)
	}
	b.streams = make(map[string]*fseStream)
	b.byID = make(map[uint64]*fseStream)
	b.seen = make(map[string]bool)
	b.mu.Unlock()

	for _, s := range streams {
		s.stop()
	}
	close(stopCh)
}

func (b *darwinBackend) enqueue(msg fseEventMsg) {
	b.mu.Lock()
	running := b.running
	ch := b.eventCh
	b.mu.Unlock()
	if !running || ch == nil {
		return
	}
	select {
	case ch <- msg:
	default:
		// Never block the FSEvents dispatch queue if the consumer is backed up.
	}
}

func (b *darwinBackend) watchDir(root string) error {
	origRoot := filepath.Clean(root)
	realRoot := canonicalPath(origRoot)

	b.mu.Lock()
	if _, exists := b.streams[origRoot]; exists {
		b.mu.Unlock()
		return nil
	}
	if !b.running {
		b.mu.Unlock()
		return nil
	}
	b.mu.Unlock()

	fseRegistry.Lock()
	fseRegistry.nextID++
	id := fseRegistry.nextID
	s := &fseStream{
		id:        id,
		origRoot:  origRoot,
		realRoot:  realRoot,
		startedAt: time.Now(),
		backend:   b,
	}
	s.ctx.info = uintptr(id)
	fseRegistry.byID[id] = s
	fseRegistry.Unlock()

	cPath := append([]byte(realRoot), 0)
	cfPath := cfStringCreateWithCString(0, &cPath[0], fseUTF8)
	runtime.KeepAlive(cPath)
	if cfPath == 0 {
		fseRegistry.Lock()
		delete(fseRegistry.byID, id)
		fseRegistry.Unlock()
		return errors.New("watcher: CFStringCreateWithCString failed")
	}

	values := []uintptr{cfPath}
	cfPaths := cfArrayCreate(0, &values[0], 1, kCFTypeArrayCallBacks)
	runtime.KeepAlive(values)
	if cfPaths == 0 {
		cfRelease(cfPath)
		fseRegistry.Lock()
		delete(fseRegistry.byID, id)
		fseRegistry.Unlock()
		return errors.New("watcher: CFArrayCreate failed")
	}

	stream := fseStreamCreate(
		0,
		fseCallback,
		&s.ctx,
		cfPaths,
		^uint64(0), // kFSEventStreamEventIdSinceNow
		fseLatency,
		fseNoDefer|fseFileEvents|fseWatchRoot,
	)
	cfRelease(cfPaths)
	cfRelease(cfPath)
	if stream == 0 {
		fseRegistry.Lock()
		delete(fseRegistry.byID, id)
		fseRegistry.Unlock()
		return errors.New("watcher: FSEventStreamCreate failed")
	}

	s.stream = stream
	fseStreamSetQueue(stream, fseQueue)
	if fseStreamStart(stream) == 0 {
		s.stop()
		return errors.New("watcher: FSEventStreamStart failed")
	}
	s.started = true

	b.mu.Lock()
	if !b.running {
		b.mu.Unlock()
		s.stop()
		return nil
	}
	if existing, exists := b.streams[origRoot]; exists && existing != s {
		b.mu.Unlock()
		s.stop()
		return nil
	}
	b.streams[origRoot] = s
	b.byID[id] = s
	b.mu.Unlock()
	return nil
}

func (b *darwinBackend) unwatchDir(root string) error {
	origRoot := filepath.Clean(root)

	b.mu.Lock()
	s := b.streams[origRoot]
	if s != nil {
		delete(b.streams, origRoot)
		delete(b.byID, s.id)
		prefix := origRoot + string(filepath.Separator)
		for p := range b.seen {
			if p == origRoot || strings.HasPrefix(p, prefix) {
				delete(b.seen, p)
			}
		}
	}
	b.mu.Unlock()

	if s != nil {
		s.stop()
	}
	return nil
}

func (s *fseStream) stop() {
	if s.stream == 0 {
		fseRegistry.Lock()
		delete(fseRegistry.byID, s.id)
		fseRegistry.Unlock()
		return
	}
	if s.started {
		fseStreamStop(s.stream)
		s.started = false
	}
	fseStreamInvalidate(s.stream)
	dispatchSyncF(fseQueue, 0, fseFlush)
	fseRegistry.Lock()
	delete(fseRegistry.byID, s.id)
	fseRegistry.Unlock()
	fseStreamRelease(s.stream)
	s.stream = 0
}

func (s *fseStream) mapPath(raw string) (string, bool) {
	clean := filepath.Clean(raw)
	if clean == s.realRoot {
		return s.origRoot, true
	}
	realPrefix := s.realRoot
	if !strings.HasSuffix(realPrefix, "/") {
		realPrefix += "/"
	}
	if strings.HasPrefix(clean, realPrefix) {
		return filepath.Join(s.origRoot, clean[len(realPrefix):]), true
	}
	origPrefix := s.origRoot
	if !strings.HasSuffix(origPrefix, "/") {
		origPrefix += "/"
	}
	if clean == s.origRoot || strings.HasPrefix(clean, origPrefix) {
		return clean, true
	}
	return "", false
}

func (b *darwinBackend) loop(eventCh <-chan fseEventMsg, stopCh <-chan struct{}) {
	for {
		select {
		case <-stopCh:
			return
		case msg, ok := <-eventCh:
			if !ok {
				return
			}
			b.handleMsg(msg)
		}
	}
}

func (b *darwinBackend) handleMsg(msg fseEventMsg) {
	if msg.flags&fseHistoryDone != 0 {
		return
	}

	b.mu.Lock()
	s := b.byID[msg.streamID]
	b.mu.Unlock()
	if s == nil {
		return
	}

	path, ok := s.mapPath(msg.path)
	if !ok {
		return
	}

	if msg.flags&(fseMustScanSubDirs|fseUserDropped|fseKernelDropped|fseEventIdsWrapped) != 0 {
		b.owner.publishEvent(events.FileChanged, s.origRoot)
		return
	}

	if path == s.origRoot {
		if msg.flags&fseRootChanged != 0 {
			b.owner.publishEvent(events.FileChanged, path)
		}
		return
	}

	exists, isDir := statExists(path)
	if !exists && (msg.flags&fseItemIsDir != 0) {
		isDir = true
	}
	if b.owner.shouldIgnorePath(path, isDir) {
		return
	}

	var evtType events.EventType
	switch {
	case msg.flags&fseItemRemoved != 0:
		if !exists {
			b.markSeen(path, false)
			evtType = events.FileDeleted
		} else {
			b.markSeen(path, true)
			evtType = events.FileChanged
		}

	case msg.flags&fseItemRenamed != 0:
		if !exists {
			b.markSeen(path, false)
			evtType = events.FileDeleted
		} else {
			b.markSeen(path, true)
			evtType = events.FileCreated
		}

	case msg.flags&(fseItemCreated|fseItemModified) != 0:
		if msg.flags&fseItemModified != 0 {
			if msg.flags&fseItemCreated != 0 && !b.wasCreatedBefore(path, s.startedAt) {
				b.markSeen(path, true)
				evtType = events.FileCreated
			} else {
				b.markSeen(path, true)
				evtType = events.FileChanged
			}
		} else {
			b.markSeen(path, true)
			evtType = events.FileCreated
		}

	case msg.flags&fseItemInodeMeta != 0:
		// Ignore pure metadata/atime/chmod noise.
		return

	default:
		return
	}

	b.owner.publishEvent(evtType, path)
}

func (b *darwinBackend) markSeen(path string, present bool) {
	b.mu.Lock()
	defer b.mu.Unlock()
	if !present {
		delete(b.seen, path)
		return
	}
	// Cap seen map so long-lived sessions stay bounded in memory.
	if len(b.seen) >= 50000 {
		b.seen = make(map[string]bool)
	}
	b.seen[path] = true
}

func (b *darwinBackend) wasCreatedBefore(path string, streamStarted time.Time) bool {
	b.mu.Lock()
	seen := b.seen[path]
	b.mu.Unlock()
	if seen {
		return true
	}
	// If the file's birth time predates the watch stream, it already existed
	// before WatchDir and an O_TRUNC write with ItemCreated|ItemModified is a modification.
	var st syscall.Stat_t
	if err := syscall.Lstat(path, &st); err == nil {
		birth := time.Unix(st.Birthtimespec.Sec, st.Birthtimespec.Nsec)
		if birth.Before(streamStarted.Add(-200 * time.Millisecond)) {
			return true
		}
	}
	return false
}
