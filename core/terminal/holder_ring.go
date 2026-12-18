package terminal

import "sync"

// DefaultHolderRingCap is the bounded PTY output ring buffer size (4 MiB)
// used by detached per-terminal holder processes so agents never block while
// the desktop UI or daemon is restarting.
const DefaultHolderRingCap = 4 * 1024 * 1024

// HolderRing is a bounded, concurrency-safe byte ring buffer tracking a
// monotonic total byte offset plus the latest VT snapshot offset.
type HolderRing struct {
	mu      sync.Mutex
	buf     []byte
	cap     int
	total   uint64 // total bytes ever written
	snap    []byte
	snapOff uint64
}

// NewHolderRing returns a HolderRing capped at capacity bytes (defaulting to
// DefaultHolderRingCap when capacity <= 0).
func NewHolderRing(capacity int) *HolderRing {
	if capacity <= 0 {
		capacity = DefaultHolderRingCap
	}
	return &HolderRing{cap: capacity}
}

// Write appends data to the ring buffer, dropping the oldest bytes when the
// buffer exceeds capacity. Returns the new monotonic end offset.
func (r *HolderRing) Write(data []byte) uint64 {
	if len(data) == 0 {
		r.mu.Lock()
		off := r.total
		r.mu.Unlock()
		return off
	}
	r.mu.Lock()
	defer r.mu.Unlock()
	r.total += uint64(len(data))
	if len(data) >= r.cap {
		r.buf = append(r.buf[:0], data[len(data)-r.cap:]...)
		return r.total
	}
	if len(r.buf)+len(data) > r.cap {
		drop := len(r.buf) + len(data) - r.cap
		copy(r.buf, r.buf[drop:])
		r.buf = r.buf[:len(r.buf)-drop]
	}
	r.buf = append(r.buf, data...)
	return r.total
}

// Offset returns the current monotonic total bytes written.
func (r *HolderRing) Offset() uint64 {
	r.mu.Lock()
	defer r.mu.Unlock()
	return r.total
}

// Len returns the number of retained bytes currently in the ring.
func (r *HolderRing) Len() int {
	r.mu.Lock()
	defer r.mu.Unlock()
	return len(r.buf)
}

// SaveSnapshot records a VT snapshot representing the terminal state at offset.
func (r *HolderRing) SaveSnapshot(offset uint64, data []byte) {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.snapOff = offset
	r.snap = make([]byte, len(data))
	copy(r.snap, data)
}

// ReadFrom returns all retained bytes starting at fromOffset, clamping forward
// if older bytes have already been evicted. truncated is true when bytes were lost.
func (r *HolderRing) ReadFrom(fromOffset uint64) (data []byte, startOffset uint64, truncated bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	oldest := r.total - uint64(len(r.buf))
	if fromOffset < oldest {
		fromOffset = oldest
		truncated = true
	}
	if fromOffset >= r.total {
		return nil, r.total, truncated
	}
	idx := int(fromOffset - oldest)
	out := make([]byte, len(r.buf)-idx)
	copy(out, r.buf[idx:])
	return out, fromOffset, truncated
}

// Replay returns the saved VT snapshot and any retained bytes written after it.
func (r *HolderRing) Replay() (snapshot []byte, snapOff uint64, tail []byte, truncated bool) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if len(r.snap) > 0 {
		snapshot = make([]byte, len(r.snap))
		copy(snapshot, r.snap)
		snapOff = r.snapOff
	}
	oldest := r.total - uint64(len(r.buf))
	from := snapOff
	if from < oldest {
		from = oldest
		truncated = true
	}
	if from < r.total {
		idx := int(from - oldest)
		tail = make([]byte, len(r.buf)-idx)
		copy(tail, r.buf[idx:])
	}
	return snapshot, snapOff, tail, truncated
}
