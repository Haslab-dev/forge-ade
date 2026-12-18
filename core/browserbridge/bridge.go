// Package browserbridge routes MCP browser actions directly to the desktop
// client owning a private Preview tab, without writing payloads into shared
// transcript or event streams.
package browserbridge

import (
	"context"
	"crypto/rand"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"time"
)

// CancelTool names the request sent when a caller cancels an in-flight call.
const CancelTool = "browser_cancel"

const errDisconnectedMsg = "the browser desktop disconnected before confirming this action"

// Request is one RPC envelope dispatched from an agent tool to a desktop tab.
type Request struct {
	Type     string          `json:"type"`
	ID       string          `json:"id"`
	AgentID  string          `json:"agentId"`
	Tool     string          `json:"tool"`
	Args     json.RawMessage `json:"args"`
	Deadline int64           `json:"deadline"`
}

// Result is the response returned by the desktop owning the tab.
type Result struct {
	Value json.RawMessage `json:"value,omitempty"`
	Error string          `json:"error,omitempty"`
}

// Desktop represents one connected UI client capable of hosting private tabs.
type Desktop struct {
	Send func(context.Context, Request) error
	Done <-chan struct{}
}

type pendingCall struct {
	desktop   *Desktop
	agentID   string
	reply     chan Result
	abandoned bool
}

// Bridge manages connected desktops, in-flight browser calls, and per-agent
// busy tracking (including calls abandoned on timeout until the desktop confirms end).
type Bridge struct {
	mu       sync.Mutex
	desktops []*Desktop
	waiting  map[string]pendingCall
	busy     map[string]bool
	owners   map[string]*Desktop
}

// New returns an initialized Bridge.
func New() *Bridge {
	return &Bridge{
		waiting: make(map[string]pendingCall),
		busy:    make(map[string]bool),
		owners:  make(map[string]*Desktop),
	}
}

// Connect registers a desktop client and returns a disconnect cleanup func.
func (b *Bridge) Connect(d *Desktop) func() {
	b.mu.Lock()
	b.desktops = append(b.desktops, d)
	b.mu.Unlock()
	return func() {
		b.mu.Lock()
		defer b.mu.Unlock()
		for agentID, owner := range b.owners {
			if owner == d {
				delete(b.owners, agentID)
			}
		}
		for id, p := range b.waiting {
			if p.desktop == d {
				b.settleLocked(id, p, Result{Error: errDisconnectedMsg})
			}
		}
		for i, cur := range b.desktops {
			if cur == d {
				b.desktops = append(b.desktops[:i], b.desktops[i+1:]...)
				break
			}
		}
	}
}

// Busy reports whether agentID still has an in-flight or unconfirmed abandoned call.
func (b *Bridge) Busy(agentID string) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	return b.busy[agentID]
}

// Call dispatches a browser tool request to the desktop owning agentID's tab
// (or the latest connected desktop if none owns it yet) and waits for Reply.
func (b *Bridge) Call(ctx context.Context, agentID, tool string, args json.RawMessage) (Result, error) {
	id, err := newCallID()
	if err != nil {
		return Result{}, err
	}
	b.mu.Lock()
	d := b.owners[agentID]
	if d == nil && len(b.desktops) > 0 {
		d = b.desktops[len(b.desktops)-1]
		b.owners[agentID] = d
	}
	if d == nil {
		b.mu.Unlock()
		return Result{}, errors.New("no browser desktop connected")
	}
	reply := make(chan Result, 1)
	b.waiting[id] = pendingCall{desktop: d, agentID: agentID, reply: reply}
	b.busy[agentID] = true
	b.mu.Unlock()

	deadline := time.Now().Add(30 * time.Second).UnixMilli()
	if dl, ok := ctx.Deadline(); ok {
		deadline = dl.UnixMilli()
	}
	req := Request{Type: "browser.call", ID: id, AgentID: agentID, Tool: tool, Args: args, Deadline: deadline}
	if err := d.Send(ctx, req); err != nil {
		b.mu.Lock()
		if p, ok := b.waiting[id]; ok {
			b.settleLocked(id, p, Result{Error: err.Error()})
		}
		b.mu.Unlock()
		return Result{}, err
	}

	select {
	case res := <-reply:
		return res, nil
	case <-ctx.Done():
		b.mu.Lock()
		if p, ok := b.waiting[id]; ok {
			p.abandoned = true
			b.waiting[id] = p
		}
		b.mu.Unlock()
		_ = d.Send(context.Background(), Request{Type: "browser.cancel", ID: id, AgentID: agentID, Tool: CancelTool})
		return Result{}, ctx.Err()
	}
}

// Reply delivers a desktop's result for call ID, clearing busy state once settled.
func (b *Bridge) Reply(id string, res Result) bool {
	b.mu.Lock()
	defer b.mu.Unlock()
	p, ok := b.waiting[id]
	if !ok {
		return false
	}
	b.settleLocked(id, p, res)
	return true
}

func (b *Bridge) settleLocked(id string, p pendingCall, res Result) {
	delete(b.waiting, id)
	stillBusy := false
	for _, other := range b.waiting {
		if other.agentID == p.agentID {
			stillBusy = true
			break
		}
	}
	if !stillBusy {
		delete(b.busy, p.agentID)
	}
	if !p.abandoned {
		select {
		case p.reply <- res:
		default:
		}
	}
}

func newCallID() (string, error) {
	var buf [8]byte
	if _, err := rand.Read(buf[:]); err != nil {
		return "", fmt.Errorf("generate call id: %w", err)
	}
	return "br-" + hex.EncodeToString(buf[:]), nil
}
