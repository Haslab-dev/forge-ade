package remote

import (
	"container/list"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"sync"
	"time"
)

// ProtocolVersion is the current remote wire protocol version.
const ProtocolVersion = 1

// Role defines the capability level of a paired remote device.
type Role string

const (
	RoleViewOnly    Role = "view_only"
	RoleFullControl Role = "full_control"
)

// IsValid reports whether the role is a recognized value.
func (r Role) IsValid() bool {
	return r == RoleViewOnly || r == RoleFullControl
}

// CanMutate reports whether the role is allowed to execute mutating actions.
func (r Role) CanMutate() bool {
	return r == RoleFullControl
}

// Frame types for /ws/agent and /ws/terminal.
const (
	FrameAuth   = "auth"
	FrameAuthOK = "auth_ok"
	FrameError  = "error"
	FramePing   = "ping"
	FramePong   = "pong"
	FrameEvent  = "event"
	FrameGap    = "gap"
	FrameReq    = "req"
	FrameRes    = "res"
)

// InboundFrame is used to peek at the frame type before decoding the full payload.
type InboundFrame struct {
	Type      string          `json:"type"`
	Token     string          `json:"token,omitempty"`
	Epoch     string          `json:"epoch,omitempty"`
	LastSeq   uint64          `json:"lastSeq,omitempty"`
	Timestamp int64           `json:"ts,omitempty"`
	ID        string          `json:"id,omitempty"`
	CommandID string          `json:"commandId,omitempty"`
	Method    string          `json:"method,omitempty"`
	Params    json.RawMessage `json:"params,omitempty"`
}

// AuthFrame is sent by the client as the first frame after connecting.
type AuthFrame struct {
	Type    string `json:"type"`
	Token   string `json:"token"`
	Epoch   string `json:"epoch,omitempty"`
	LastSeq uint64 `json:"lastSeq,omitempty"`
}

// AuthOKFrame is sent by the server after successful authentication.
type AuthOKFrame struct {
	Type            string `json:"type"`
	ProtocolVersion int    `json:"protocolVersion"`
	Epoch           string `json:"epoch"`
	LatestSeq       uint64 `json:"latestSeq"`
	Role            Role   `json:"role"`
}

// ErrorFrame reports a protocol or connection-level error.
type ErrorFrame struct {
	Type    string `json:"type"`
	Code    string `json:"code"`
	Message string `json:"message"`
}

// PingPongFrame represents a heartbeat ping or pong frame.
type PingPongFrame struct {
	Type      string `json:"type"`
	Timestamp int64  `json:"ts,omitempty"`
}

// EventFrame carries a sequenced event from the host to the client.
type EventFrame struct {
	Type      string         `json:"type"`
	Epoch     string         `json:"epoch"`
	Seq       uint64         `json:"seq"`
	EventType string         `json:"eventType"`
	Payload   map[string]any `json:"payload,omitempty"`
}

// GapFrame notifies a reconnecting client that requested events were evicted
// or belong to a different server epoch.
type GapFrame struct {
	Type        string `json:"type"`
	Epoch       string `json:"epoch"`
	ExpectedSeq uint64 `json:"expectedSeq"`
	LatestSeq   uint64 `json:"latestSeq"`
}

// ReqFrame is an RPC request from the client.
type ReqFrame struct {
	Type      string          `json:"type"`
	ID        string          `json:"id"`
	CommandID string          `json:"commandId,omitempty"`
	Method    string          `json:"method"`
	Params    json.RawMessage `json:"params,omitempty"`
}

// RPCError describes a structured error returned inside a ResFrame.
type RPCError struct {
	Code    string `json:"code"`
	Message string `json:"message"`
}

// ResFrame is an RPC response to a ReqFrame.
type ResFrame struct {
	Type   string    `json:"type"`
	ID     string    `json:"id"`
	OK     bool      `json:"ok"`
	Result any       `json:"result,omitempty"`
	Error  *RPCError `json:"error,omitempty"`
}

// ThemeSummary describes the desktop's active theme, glass, and background settings.
type ThemeSummary struct {
	Appearance         string            `json:"appearance"`
	PaletteID          string            `json:"paletteId"`
	GlassEnabled       bool              `json:"glassEnabled"`
	GlassOpacity       float32           `json:"glassOpacity"`
	BackgroundKind     string            `json:"backgroundKind,omitempty"`
	BackgroundPreset   string            `json:"backgroundPreset,omitempty"`
	BackgroundOpacity  float32           `json:"backgroundOpacity"`
	BackgroundBlur     float32           `json:"backgroundBlur"`
	HasBackgroundImage bool              `json:"hasBackgroundImage"`
	Colors             map[string]string `json:"colors"`
}

// NewEpoch generates a random hex identifier for an event buffer epoch.
func NewEpoch() string {
	var b [8]byte
	if _, err := rand.Read(b[:]); err != nil {
		return hex.EncodeToString([]byte(time.Now().Format("20060102150405.000")))
	}
	return hex.EncodeToString(b[:])
}

// EventBuffer is a thread-safe bounded ring buffer of sequenced EventFrames
// scoped to a single server epoch.
type EventBuffer struct {
	mu       sync.RWMutex
	epoch    string
	capacity int
	items    []EventFrame
	head     int
	count    int
	seq      uint64
}

// NewEventBuffer creates a bounded EventBuffer with the given capacity.
func NewEventBuffer(capacity int) *EventBuffer {
	if capacity <= 0 {
		capacity = 1024
	}
	return &EventBuffer{
		epoch:    NewEpoch(),
		capacity: capacity,
		items:    make([]EventFrame, capacity),
	}
}

// Epoch returns the current epoch identifier.
func (b *EventBuffer) Epoch() string {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.epoch
}

// LatestSeq returns the highest sequence number appended so far.
func (b *EventBuffer) LatestSeq() uint64 {
	b.mu.RLock()
	defer b.mu.RUnlock()
	return b.seq
}

// Append assigns the next monotonic sequence number to the event and stores it
// in the ring buffer, overwriting the oldest entry if full.
func (b *EventBuffer) Append(eventType string, payload map[string]any) EventFrame {
	b.mu.Lock()
	defer b.mu.Unlock()

	b.seq++
	frame := EventFrame{
		Type:      FrameEvent,
		Epoch:     b.epoch,
		Seq:       b.seq,
		EventType: eventType,
		Payload:   cloneMap(payload),
	}

	idx := (b.head + b.count) % b.capacity
	if b.count < b.capacity {
		b.items[idx] = frame
		b.count++
	} else {
		b.items[b.head] = frame
		b.head = (b.head + 1) % b.capacity
	}
	return frame
}

// Replay returns all buffered events with seq > lastSeq, or a GapFrame if the
// requested position is from a different epoch or has been evicted.
func (b *EventBuffer) Replay(clientEpoch string, lastSeq uint64) ([]EventFrame, *GapFrame, uint64) {
	b.mu.RLock()
	defer b.mu.RUnlock()

	if clientEpoch != "" && clientEpoch != b.epoch {
		expected := uint64(1)
		if b.count > 0 {
			expected = b.items[b.head].Seq
		}
		return nil, &GapFrame{
			Type:        FrameGap,
			Epoch:       b.epoch,
			ExpectedSeq: expected,
			LatestSeq:   b.seq,
		}, b.seq
	}

	if lastSeq >= b.seq {
		return nil, nil, b.seq
	}

	if b.count == 0 {
		return nil, nil, b.seq
	}

	oldestSeq := b.items[b.head].Seq
	if lastSeq+1 < oldestSeq {
		return nil, &GapFrame{
			Type:        FrameGap,
			Epoch:       b.epoch,
			ExpectedSeq: oldestSeq,
			LatestSeq:   b.seq,
		}, b.seq
	}

	out := make([]EventFrame, 0, b.seq-lastSeq)
	for i := 0; i < b.count; i++ {
		idx := (b.head + i) % b.capacity
		ev := b.items[idx]
		if ev.Seq > lastSeq {
			out = append(out, ev)
		}
	}
	return out, nil, b.seq
}

func cloneMap(src map[string]any) map[string]any {
	if src == nil {
		return nil
	}
	dst := make(map[string]any, len(src))
	for k, v := range src {
		dst[k] = v
	}
	return dst
}

type ledgerEntry struct {
	commandID string
	res       ResFrame
	expiresAt time.Time
}

// IdempotencyLedger caches RPC responses keyed by commandId with bounded
// capacity and TTL so retried mutations never execute twice.
type IdempotencyLedger struct {
	mu      sync.Mutex
	maxSize int
	ttl     time.Duration
	now     func() time.Time
	entries map[string]*list.Element
	order   *list.List // front = newest, back = oldest
}

// NewIdempotencyLedger creates a bounded, TTL-evicting IdempotencyLedger.
func NewIdempotencyLedger(maxSize int, ttl time.Duration) *IdempotencyLedger {
	if maxSize <= 0 {
		maxSize = 1024
	}
	if ttl <= 0 {
		ttl = 10 * time.Minute
	}
	return &IdempotencyLedger{
		maxSize: maxSize,
		ttl:     ttl,
		now:     time.Now,
		entries: make(map[string]*list.Element),
		order:   list.New(),
	}
}

// Get returns a cached ResFrame for commandID if present and not expired.
func (l *IdempotencyLedger) Get(commandID string) (ResFrame, bool) {
	if commandID == "" {
		return ResFrame{}, false
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	l.evictExpiredLocked(l.now())
	elem, ok := l.entries[commandID]
	if !ok {
		return ResFrame{}, false
	}
	entry := elem.Value.(*ledgerEntry)
	return entry.res, true
}

// Set stores a ResFrame under commandID, evicting expired or oldest entries if needed.
func (l *IdempotencyLedger) Set(commandID string, res ResFrame) {
	if commandID == "" {
		return
	}
	l.mu.Lock()
	defer l.mu.Unlock()

	now := l.now()
	l.evictExpiredLocked(now)

	if elem, ok := l.entries[commandID]; ok {
		entry := elem.Value.(*ledgerEntry)
		entry.res = res
		entry.expiresAt = now.Add(l.ttl)
		l.order.MoveToFront(elem)
		return
	}

	for l.order.Len() >= l.maxSize {
		oldest := l.order.Back()
		if oldest == nil {
			break
		}
		l.removeElementLocked(oldest)
	}

	entry := &ledgerEntry{
		commandID: commandID,
		res:       res,
		expiresAt: now.Add(l.ttl),
	}
	elem := l.order.PushFront(entry)
	l.entries[commandID] = elem
}

func (l *IdempotencyLedger) evictExpiredLocked(now time.Time) {
	for {
		oldest := l.order.Back()
		if oldest == nil {
			return
		}
		entry := oldest.Value.(*ledgerEntry)
		if !now.Before(entry.expiresAt) {
			l.removeElementLocked(oldest)
			continue
		}
		return
	}
}

func (l *IdempotencyLedger) removeElementLocked(elem *list.Element) {
	entry := elem.Value.(*ledgerEntry)
	delete(l.entries, entry.commandID)
	l.order.Remove(elem)
}
