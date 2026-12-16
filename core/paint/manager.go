package paint

import (
	"image/color"
	"sync"
)

// Manager coordinates the active paint Canvas shared between the Studio Paint UI
// and the AI agent's drawing tools.
type Manager struct {
	mu     sync.RWMutex
	canvas *Canvas
}

// NewManager creates a paint Manager with a default 1024x1024 canvas.
func NewManager() *Manager {
	return &Manager{
		canvas: NewCanvas(1024, 1024, color.NRGBA{R: 255, G: 255, B: 255, A: 255}),
	}
}

// Active returns the current Canvas, initializing one if nil.
func (m *Manager) Active() *Canvas {
	m.mu.Lock()
	defer m.mu.Unlock()
	if m.canvas == nil {
		m.canvas = NewCanvas(1024, 1024, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	}
	return m.canvas
}

// Reset creates a fresh Canvas of the given size and makes it active.
func (m *Manager) Reset(width, height int, bg color.NRGBA) *Canvas {
	m.mu.Lock()
	defer m.mu.Unlock()
	m.canvas = NewCanvas(width, height, bg)
	return m.canvas
}
