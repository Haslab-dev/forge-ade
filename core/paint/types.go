package paint

import (
	"image"
	"image/color"
	"sync"
)

// BlendMode defines how a layer composites onto layers below it.
type BlendMode string

const (
	BlendNormal   BlendMode = "normal"
	BlendMultiply BlendMode = "multiply"
	BlendScreen   BlendMode = "screen"
	BlendOverlay  BlendMode = "overlay"
	BlendAdd      BlendMode = "add"
)

// BrushType selects the brush rasterization profile.
type BrushType string

const (
	BrushPencil     BrushType = "pencil"
	BrushInk        BrushType = "ink"
	BrushAirbrush   BrushType = "airbrush"
	BrushWatercolor BrushType = "watercolor"
	BrushFlat       BrushType = "flat"
	BrushSmudge     BrushType = "smudge"
	BrushEraser     BrushType = "eraser"
)

// Point represents a 2D coordinate along a stroke with optional pressure (0..1).
// If Pressure <= 0, automatic start/end tapering is used.
type Point struct {
	X        float64 `json:"x"`
	Y        float64 `json:"y"`
	Pressure float64 `json:"pressure,omitempty"`
}

// StrokeOpts configures a brush stroke.
type StrokeOpts struct {
	Brush     BrushType   `json:"brush"`
	Size      float64     `json:"size"`
	Color     color.NRGBA `json:"color"`
	Opacity   float64     `json:"opacity"`  // 0..1
	TaperIn   float64     `json:"taperIn"`  // 0..0.5 fraction of stroke length
	TaperOut  float64     `json:"taperOut"` // 0..0.5 fraction of stroke length
	Hardness  float64     `json:"hardness"` // 0..1
	SymmetryX bool        `json:"symmetryX"`
}

// Layer is a single raster layer in the paint stack.
type Layer struct {
	ID          string       `json:"id"`
	Name        string       `json:"name"`
	Visible     bool         `json:"visible"`
	Locked      bool         `json:"locked"`
	Opacity     float64      `json:"opacity"` // 0..1
	BlendMode   BlendMode    `json:"blendMode"`
	ClipToBelow bool         `json:"clipToBelow"`
	Image       *image.NRGBA `json:"-"`
}

// LayerInfo is a lightweight, JSON-safe summary of a Layer.
type LayerInfo struct {
	ID          string    `json:"id"`
	Name        string    `json:"name"`
	Visible     bool      `json:"visible"`
	Locked      bool      `json:"locked"`
	Opacity     float64   `json:"opacity"`
	BlendMode   BlendMode `json:"blendMode"`
	ClipToBelow bool      `json:"clipToBelow"`
	Active      bool      `json:"active"`
}

type undoSnapshot struct {
	layerID string
	img     *image.NRGBA
	bytes   int
}

const (
	maxUndoEntries = 25
	maxUndoBytes   = 32 * 1024 * 1024 // 32 MB cap per stack
)

// Canvas is a thread-safe multi-layer raster painting document.
type Canvas struct {
	mu            sync.RWMutex
	Width         int
	Height        int
	BgColor       color.NRGBA
	Layers        []*Layer
	ActiveLayerID string
	SymmetryX     bool
	Version       uint64

	nextLayerSeq int
	undoStack    []undoSnapshot
	redoStack    []undoSnapshot
	batchActive  bool
	batchSaved   map[string]bool
}
