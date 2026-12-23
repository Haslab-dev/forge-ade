package forgemcp

import (
	"context"
	"os"
	"path/filepath"
	"testing"

	"github.com/hasdev/forge-ade/core/paint"
)

func TestRegisterPaintToolsAndWorkflow(t *testing.T) {
	tmp := t.TempDir()
	srv := NewServer(tmp)
	pm := paint.NewManager()
	srv.RegisterPaintTools(pm)

	call := func(name string, args map[string]any) *ToolCallResult {
		t.Helper()
		h, ok := srv.handlers[name]
		if !ok {
			t.Fatalf("missing handler for %s", name)
		}
		res, err := h(context.Background(), args)
		if err != nil {
			t.Fatalf("%s failed: %v", name, err)
		}
		return res
	}

	call("forge_paint_create", map[string]any{"width": 256, "height": 256, "bg_color": "#FFFFFF"})
	call("forge_paint_layer_create", map[string]any{"name": "lineart", "blend_mode": "normal"})
	call("forge_paint_draw_stroke", map[string]any{
		"brush":      "ink",
		"size":       4,
		"color":      "#222228",
		"symmetry_x": true,
		"points": []any{
			map[string]any{"x": 80.0, "y": 90.0},
			map[string]any{"x": 100.0, "y": 110.0},
		},
	})
	call("forge_paint_layer_create", map[string]any{"name": "base_skin", "blend_mode": "normal"})
	call("forge_paint_fill_bezier", map[string]any{
		"color": "#FFE0D8",
		"points": []any{
			map[string]any{"x": 80.0, "y": 60.0},
			map[string]any{"x": 176.0, "y": 60.0},
			map[string]any{"x": 176.0, "y": 180.0},
			map[string]any{"x": 80.0, "y": 180.0},
		},
	})

	snap := call("forge_paint_snapshot", map[string]any{})
	if len(snap.Content) == 0 || snap.Content[0].Type != "image" {
		t.Fatalf("expected image snapshot content, got %+v", snap.Content)
	}

	pngOut := filepath.Join(tmp, "char.png")
	jpgOut := filepath.Join(tmp, "char.jpg")
	call("forge_paint_export", map[string]any{"path": pngOut, "format": "png"})
	call("forge_paint_export", map[string]any{"path": jpgOut, "format": "jpeg", "quality": 90})

	if _, err := os.Stat(pngOut); err != nil {
		t.Fatalf("expected exported png: %v", err)
	}
	if _, err := os.Stat(jpgOut); err != nil {
		t.Fatalf("expected exported jpg: %v", err)
	}

	if err := pm.Active().SetLayerLocked("lineart", true); err != nil {
		t.Fatalf("SetLayerLocked failed: %v", err)
	}
	if _, err := srv.handlers["forge_paint_create"](context.Background(), map[string]any{"width": 128, "height": 128}); err == nil {
		t.Fatal("expected forge_paint_create to refuse destructive reset when locked layers exist")
	}
	if _, err := srv.handlers["forge_paint_create"](context.Background(), map[string]any{"width": 128, "height": 128, "force": true}); err != nil {
		t.Fatalf("expected forced forge_paint_create to succeed, got %v", err)
	}
}
