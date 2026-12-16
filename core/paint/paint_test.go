package paint

import (
	"image"
	"image/color"
	"image/jpeg"
	"image/png"
	"os"
	"path/filepath"
	"testing"
)

func TestCanvasLayersClipAndExport(t *testing.T) {
	c := NewCanvas(128, 128, color.NRGBA{R: 255, G: 255, B: 255, A: 255})

	// Base layer: draw a filled circle-like polygon in the center
	err := c.DrawBezierFill([]Point{
		{X: 40, Y: 40}, {X: 88, Y: 40}, {X: 88, Y: 88}, {X: 40, Y: 88},
	}, color.NRGBA{R: 255, G: 180, B: 190, A: 255}, false)
	if err != nil {
		t.Fatalf("DrawBezierFill failed: %v", err)
	}

	// Clipped shadow layer above base
	shadow := c.AddLayer("Shadow", BlendMultiply, 0.8, true)
	if !shadow.ClipToBelow {
		t.Fatal("expected ClipToBelow true")
	}

	// Draw a stroke that extends outside the base shape; clipping must mask the outside
	err = c.DrawStroke(StrokeOpts{
		Brush:    BrushInk,
		Size:     12,
		Color:    color.NRGBA{R: 120, G: 80, B: 160, A: 255},
		Opacity:  1.0,
		TaperIn:  0.2,
		TaperOut: 0.2,
	}, []Point{{X: 10, Y: 64}, {X: 64, Y: 64}, {X: 118, Y: 64}})
	if err != nil {
		t.Fatalf("DrawStroke failed: %v", err)
	}

	comp := c.Composite()
	// Pixel at (12, 64) is outside base shape -> should remain transparent due to ClipToBelow
	if got := comp.NRGBAAt(12, 64); got.A != 0 {
		t.Fatalf("expected clipped pixel outside base to have alpha 0, got %+v", got)
	}
	// Pixel at (64, 64) is inside both base & shadow -> should be opaque and darkened
	if got := comp.NRGBAAt(64, 64); got.A == 0 || got.R >= 255 {
		t.Fatalf("expected clipped pixel inside base to be composited, got %+v", got)
	}

	// Test Undo / Redo
	if !c.Undo() {
		t.Fatal("expected Undo to succeed")
	}
	compUndo := c.Composite()
	if got := compUndo.NRGBAAt(64, 64); got.R != 255 || got.G != 180 {
		t.Fatalf("expected Undo to restore base color (255,180,190), got %+v", got)
	}
	if !c.Redo() {
		t.Fatal("expected Redo to succeed")
	}

	// Export PNG and JPEG
	tmp := t.TempDir()
	pngPath := filepath.Join(tmp, "out.png")
	jpgPath := filepath.Join(tmp, "out.jpg")
	if err := c.ExportPNG(pngPath); err != nil {
		t.Fatalf("ExportPNG failed: %v", err)
	}
	if err := c.ExportJPEG(jpgPath, 90, color.NRGBA{R: 255, G: 255, B: 255, A: 255}); err != nil {
		t.Fatalf("ExportJPEG failed: %v", err)
	}

	pf, err := os.Open(pngPath)
	if err != nil {
		t.Fatal(err)
	}
	defer pf.Close()
	if _, err := png.Decode(pf); err != nil {
		t.Fatalf("invalid PNG output: %v", err)
	}

	jf, err := os.Open(jpgPath)
	if err != nil {
		t.Fatal(err)
	}
	defer jf.Close()
	if _, err := jpeg.Decode(jf); err != nil {
		t.Fatalf("invalid JPEG output: %v", err)
	}

	// Snapshot base64
	b64, w, h, err := c.SnapshotPNGBase64(&image.Rectangle{Min: image.Pt(32, 32), Max: image.Pt(96, 96)})
	if err != nil || b64 == "" || w != 64 || h != 64 {
		t.Fatalf("unexpected snapshot result: len=%d w=%d h=%d err=%v", len(b64), w, h, err)
	}
}

func TestFloodFillAndSymmetry(t *testing.T) {
	c := NewCanvas(100, 100, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	if err := c.FloodFill(50, 50, color.NRGBA{R: 100, G: 200, B: 255, A: 255}, 5); err != nil {
		t.Fatalf("FloodFill failed: %v", err)
	}
	comp := c.Composite()
	if got := comp.NRGBAAt(10, 10); got.R != 100 || got.G != 200 || got.B != 255 {
		t.Fatalf("expected flood fill at (10,10), got %+v", got)
	}

	c.AddLayer("Sym", BlendNormal, 1.0, false)
	if err := c.DrawStroke(StrokeOpts{
		Brush:     BrushPencil,
		Size:      6,
		Color:     color.NRGBA{R: 20, G: 20, B: 20, A: 255},
		Opacity:   1.0,
		SymmetryX: true,
	}, []Point{{X: 20, Y: 50}, {X: 25, Y: 50}}); err != nil {
		t.Fatalf("symmetry stroke failed: %v", err)
	}
	comp2 := c.Composite()
	if got := comp2.NRGBAAt(80, 50); got.R > 40 {
		t.Fatalf("expected mirrored stroke near x=80, got %+v", got)
	}
}
