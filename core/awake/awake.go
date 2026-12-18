// Package awake manages a reference-counted sleep-prevention assertion so
// long-running agent turns keep the machine awake without leaking assertions.
package awake

import (
	"fmt"
	"os"
	"os/exec"
	"runtime"
	"sync"
)

// Holder starts and stops a single OS sleep-prevention assertion.
type Holder interface {
	Start() error
	Stop()
}

// Guard is a lightweight, concurrency-safe reference-counted keep-awake controller.
// It holds the OS awake only while at least one lease is active.
type Guard struct {
	mu      sync.Mutex
	count   int
	holder  Holder
	newHold func() Holder
}

// NewGuard returns a Guard backed by the current platform holder
// (macOS `caffeinate -i -w <pid>`, no-op elsewhere).
func NewGuard() *Guard {
	return &Guard{newHold: newPlatformHolder}
}

// NewGuardWith returns a Guard using a custom Holder factory (for tests).
func NewGuardWith(factory func() Holder) *Guard {
	return &Guard{newHold: factory}
}

// Active reports whether at least one work lease is currently held.
func (g *Guard) Active() bool {
	g.mu.Lock()
	defer g.mu.Unlock()
	return g.count > 0
}

// Acquire prevents idle sleep until the returned release func is called.
// Safe for concurrent callers; calling release multiple times is a no-op.
func (g *Guard) Acquire() func() {
	g.mu.Lock()
	g.count++
	if g.count == 1 && g.newHold != nil {
		h := g.newHold()
		if h != nil && h.Start() == nil {
			g.holder = h
		}
	}
	g.mu.Unlock()

	var once sync.Once
	return func() {
		once.Do(func() {
			g.mu.Lock()
			defer g.mu.Unlock()
			if g.count > 0 {
				g.count--
			}
			if g.count == 0 && g.holder != nil {
				g.holder.Stop()
				g.holder = nil
			}
		})
	}
}

// StopAll forcibly stops any active assertion (call on clean shutdown).
func (g *Guard) StopAll() {
	g.mu.Lock()
	defer g.mu.Unlock()
	g.count = 0
	if g.holder != nil {
		g.holder.Stop()
		g.holder = nil
	}
}

type caffeinateHolder struct {
	cmd *exec.Cmd
}

func (h *caffeinateHolder) Start() error {
	if runtime.GOOS != "darwin" {
		return nil
	}
	cmd := exec.Command("caffeinate", "-i", "-w", fmt.Sprintf("%d", os.Getpid()))
	if err := cmd.Start(); err != nil {
		return err
	}
	h.cmd = cmd
	return nil
}

func (h *caffeinateHolder) Stop() {
	if h.cmd == nil || h.cmd.Process == nil {
		return
	}
	_ = h.cmd.Process.Kill()
	_ = h.cmd.Wait()
	h.cmd = nil
}

type noopHolder struct{}

func (noopHolder) Start() error { return nil }
func (noopHolder) Stop()        {}

func newPlatformHolder() Holder {
	if runtime.GOOS == "darwin" {
		return &caffeinateHolder{}
	}
	return noopHolder{}
}
