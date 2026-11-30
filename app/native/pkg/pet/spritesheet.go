package pet

import (
	"bytes"
	"fmt"
	"image"
	"image/draw"
	_ "image/gif"
	_ "image/png"
	"io"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	_ "golang.org/x/image/webp"
)

// SpriteSheet holds a decoded sprite sheet image and per-row frame rectangles.
type SpriteSheet struct {
	RGBA  *image.RGBA
	CellW int
	CellH int
	FPS   int
	Rows  [][]image.Rectangle
}

// ParseSpriteSheet decodes a sprite sheet image (WebP, PNG, or GIF),
// auto-detects its grid if cols/rows are 0, and extracts non-empty cells per row.
func ParseSpriteSheet(data []byte, cols, rows, fps int) (*SpriteSheet, error) {
	src, _, err := image.Decode(bytes.NewReader(data))
	if err != nil {
		return nil, fmt.Errorf("decode spritesheet: %w", err)
	}
	b := src.Bounds()
	rgba := image.NewRGBA(image.Rect(0, 0, b.Dx(), b.Dy()))
	draw.Draw(rgba, rgba.Bounds(), src, b.Min, draw.Src)

	w, h := rgba.Bounds().Dx(), rgba.Bounds().Dy()
	if cols <= 0 {
		cols = detectGridCount(rgba, w, h, true)
	}
	if rows <= 0 {
		rows = detectGridCount(rgba, w, h, false)
	}
	if fps <= 0 {
		fps = 8
	}
	cellW := w / cols
	cellH := h / rows
	if cellW <= 0 || cellH <= 0 {
		return nil, fmt.Errorf("invalid spritesheet grid %dx%d for %dx%d", cols, rows, w, h)
	}

	var rowFrames [][]image.Rectangle
	for r := 0; r < rows; r++ {
		var cells []image.Rectangle
		for c := 0; c < cols; c++ {
			rect := image.Rect(c*cellW, r*cellH, (c+1)*cellW, (r+1)*cellH)
			if !rectEmpty(rgba, rect) {
				cells = append(cells, rect)
			}
		}
		if len(cells) > 0 {
			rowFrames = append(rowFrames, cells)
		}
	}
	if len(rowFrames) == 0 {
		rowFrames = [][]image.Rectangle{{rgba.Bounds()}}
	}

	return &SpriteSheet{
		RGBA:  rgba,
		CellW: cellW,
		CellH: cellH,
		FPS:   fps,
		Rows:  rowFrames,
	}, nil
}

// RowDuration returns the playback duration of a sprite-sheet row.
func (s *SpriteSheet) RowDuration(rowIdx int) time.Duration {
	if s == nil || len(s.Rows) == 0 || s.FPS <= 0 {
		return 0
	}
	idx := rowIdx % len(s.Rows)
	return time.Duration(len(s.Rows[idx])) * time.Second / time.Duration(s.FPS)
}

// NewRowDecoder returns a ui.VideoDecoder that plays the frames of rowIdx.
func (s *SpriteSheet) NewRowDecoder(rowIdx int) (*SpriteRowDecoder, error) {
	if s == nil || len(s.Rows) == 0 {
		return nil, fmt.Errorf("spritesheet has no frames")
	}
	idx := rowIdx % len(s.Rows)
	if idx < 0 {
		idx = 0
	}
	return &SpriteRowDecoder{
		sheet:    s,
		frames:   s.Rows[idx],
		frame:    image.NewRGBA(image.Rect(0, 0, s.CellW, s.CellH)),
		frameDur: time.Second / time.Duration(s.FPS),
	}, nil
}

// SpriteRowDecoder implements ui.VideoDecoder for a single row of a SpriteSheet.
type SpriteRowDecoder struct {
	mu       sync.Mutex
	sheet    *SpriteSheet
	frames   []image.Rectangle
	idx      int
	frame    *image.RGBA
	frameDur time.Duration
}

// Next decodes the next frame in the row, returning io.EOF after the last frame.
func (d *SpriteRowDecoder) Next() (ui.VideoFrame, error) {
	d.mu.Lock()
	defer d.mu.Unlock()
	if d.idx >= len(d.frames) {
		return ui.VideoFrame{}, io.EOF
	}
	rect := d.frames[d.idx]
	draw.Draw(d.frame, d.frame.Bounds(), d.sheet.RGBA, rect.Min, draw.Src)
	d.idx++
	return ui.VideoFrame{
		Image:    d.frame,
		Duration: d.frameDur,
	}, nil
}

// Rewind resets playback to the first frame of the row.
func (d *SpriteRowDecoder) Rewind() error {
	d.mu.Lock()
	defer d.mu.Unlock()
	d.idx = 0
	return nil
}

func detectGridCount(rgba *image.RGBA, w, h int, isCols bool) int {
	dim := h
	if isCols {
		dim = w
	}
	best := 1
	for _, n := range []int{12, 10, 9, 8, 6, 5, 4, 3, 2} {
		if dim%n != 0 {
			continue
		}
		step := dim / n
		if step < 32 {
			continue
		}
		allEmpty := true
		for i := 1; i < n; i++ {
			pos := i * step
			if isCols {
				if !colTransparent(rgba, pos, h) {
					allEmpty = false
					break
				}
			} else {
				if !rowTransparent(rgba, pos, w) {
					allEmpty = false
					break
				}
			}
		}
		if allEmpty {
			best = n
			break
		}
	}
	return best
}

func colTransparent(rgba *image.RGBA, x, h int) bool {
	for y := 0; y < h; y++ {
		if rgba.Pix[y*rgba.Stride+x*4+3] > 0 {
			return false
		}
	}
	return true
}

func rowTransparent(rgba *image.RGBA, y, w int) bool {
	off := y * rgba.Stride
	for x := 0; x < w; x++ {
		if rgba.Pix[off+x*4+3] > 0 {
			return false
		}
	}
	return true
}

func rectEmpty(rgba *image.RGBA, r image.Rectangle) bool {
	for y := r.Min.Y; y < r.Max.Y; y++ {
		off := y * rgba.Stride
		for x := r.Min.X; x < r.Max.X; x++ {
			if rgba.Pix[off+x*4+3] > 0 {
				return false
			}
		}
	}
	return true
}

func buildSpriteSheetPolicy(numRows int) *Policy {
	rowRef := func(r int) string {
		return "row:" + strconv.Itoa(r%numRows)
	}
	rules := []Rule{
		{ID: "greeting", File: rowRef(0), Pool: "Greeting", Weight: 100},
		{ID: "idle", File: rowRef(0), Pool: "Idle", Weight: 1000},
		{ID: "coding", File: rowRef(1), Pool: "Event", Weight: 150, WorkKind: "Coding", WorkWeight: 1000},
		{ID: "working", File: rowRef(2), Pool: "Event", Weight: 150, WorkKind: "Working", WorkWeight: 800},
		{ID: "click-1", File: rowRef(3), Pool: "Click", Weight: 100},
		{ID: "click-2", File: rowRef(4), Pool: "Click", Weight: 100},
		{ID: "dizzy", File: rowRef(4), Pool: "Event", Weight: 40, WorkKind: "Dizzy", WorkWeight: 1200},
		{ID: "high-five", File: rowRef(5), Pool: "Event", Weight: 250},
		{ID: "peek", File: rowRef(6), Pool: "Event", Weight: 200},
		{ID: "drag", File: rowRef(7), Pool: "Drag", Weight: 100},
		{ID: "exhausted", File: rowRef(8), Pool: "Idle", Weight: 40, WorkKind: "Exhausted", WorkWeight: 1200},
		{ID: "idle-sleep", File: rowRef(8), Pool: "Idle", Weight: 600, NightOnly: true},
		{ID: "snack", File: rowRef(5), Pool: "Event", Weight: 150, Meal: "Any", MealBoost: 500},
	}
	byID := make(map[string]Rule, len(rules))
	for _, r := range rules {
		byID[r.ID] = r
	}
	return &Policy{Rules: rules, byID: byID}
}

func parseSpriteRowRef(file string) (int, bool) {
	if !strings.HasPrefix(file, "row:") {
		return 0, false
	}
	n, err := strconv.Atoi(strings.TrimPrefix(file, "row:"))
	if err != nil || n < 0 {
		return 0, false
	}
	return n, true
}
