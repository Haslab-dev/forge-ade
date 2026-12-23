package forgemcp

import (
	"context"
	"encoding/json"
	"fmt"
	"image"
	"image/color"
	"path/filepath"
	"strings"

	"github.com/hasdev/forge-ade/core/paint"
)

// RegisterPaintTools registers Clip-Studio-style layered drawing tools for pure agent-driven illustration.
func (s *Server) RegisterPaintTools(pm *paint.Manager) {
	if pm == nil {
		return
	}

	s.RegisterTool(Tool{
		Name:        "forge_paint_create",
		Description: "Create or reset the Studio Paint canvas with the given dimensions and background color.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"width":    map[string]interface{}{"type": "integer", "description": "Canvas width in pixels (default 1024, max 2048)"},
				"height":   map[string]interface{}{"type": "integer", "description": "Canvas height in pixels (default 1024, max 2048)"},
				"bg_color": map[string]interface{}{"type": "string", "description": "Background hex color (default #FFFFFF)"},
				"force":    map[string]interface{}{"type": "boolean", "description": "Explicitly confirm destructive reset even if layers are locked"},
			},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		force := boolFromArg(args, "force", false)
		if existing := pm.Active(); existing != nil && existing.HasLockedLayers() && !force {
			return nil, fmt.Errorf("canvas reset refused: locked layers exist (%s); unlock them or pass force=true after user confirmation", strings.Join(existing.LockedLayerIDs(), ", "))
		}
		w := clampPaintDim(intFromArg(args, "width", 1024))
		h := clampPaintDim(intFromArg(args, "height", 1024))
		bg := color.NRGBA{R: 255, G: 255, B: 255, A: 255}
		if hex := getString(args, "bg_color"); hex != "" {
			if parsed, err := paint.ParseHexColor(hex); err == nil {
				bg = parsed
			}
		}
		c := pm.Reset(w, h, bg)
		return jsonPaintResult(map[string]any{
			"ok":     true,
			"width":  c.Width,
			"height": c.Height,
			"layers": c.ListLayers(),
		}), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_layer_create",
		Description: "Create a new raster layer (e.g. sketch, lineart, base_color, shadow, highlight) and select it as active.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"name":          map[string]interface{}{"type": "string", "description": "Layer name"},
				"blend_mode":    map[string]interface{}{"type": "string", "description": "normal, multiply, screen, overlay, or add"},
				"opacity":       map[string]interface{}{"type": "number", "description": "Layer opacity from 0.0 to 1.0 (default 1.0)"},
				"clip_to_below": map[string]interface{}{"type": "boolean", "description": "Mask this layer by the alpha of the non-clipped base layer below it"},
			},
			"required": []string{"name"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		name := getString(args, "name")
		mode := paint.BlendMode(strings.ToLower(getString(args, "blend_mode")))
		op := 1.0
		if v, ok := getFloat(args, "opacity"); ok {
			op = v
		}
		clip := boolFromArg(args, "clip_to_below", false)
		info := pm.Active().AddLayer(name, mode, op, clip)
		return jsonPaintResult(info), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_layer_select",
		Description: "Select an existing layer by ID or name to draw onto.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"layer": map[string]interface{}{"type": "string", "description": "Layer ID or name"},
			},
			"required": []string{"layer"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		target := getString(args, "layer")
		if err := pm.Active().SelectLayer(target); err != nil {
			return nil, err
		}
		return jsonPaintResult(map[string]any{"ok": true, "layers": pm.Active().ListLayers()}), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_layer_update",
		Description: "Update layer visibility, opacity, blend mode, clip_to_below, or name.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"layer":         map[string]interface{}{"type": "string", "description": "Layer ID or name"},
				"visible":       map[string]interface{}{"type": "boolean"},
				"opacity":       map[string]interface{}{"type": "number"},
				"blend_mode":    map[string]interface{}{"type": "string"},
				"clip_to_below": map[string]interface{}{"type": "boolean"},
				"name":          map[string]interface{}{"type": "string"},
				"locked":        map[string]interface{}{"type": "boolean"},
			},
			"required": []string{"layer"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		target := getString(args, "layer")
		var vis *bool
		if v, ok := args["visible"].(bool); ok {
			vis = &v
		}
		var op *float64
		if v, ok := getFloat(args, "opacity"); ok {
			op = &v
		}
		var mode *paint.BlendMode
		if m := getString(args, "blend_mode"); m != "" {
			bm := paint.BlendMode(strings.ToLower(m))
			mode = &bm
		}
		var clip *bool
		if v, ok := args["clip_to_below"].(bool); ok {
			clip = &v
		}
		var name *string
		if n := getString(args, "name"); n != "" {
			name = &n
		}
		if err := pm.Active().SetLayerProps(target, vis, op, mode, clip, name); err != nil {
			return nil, err
		}
		if locked, ok := args["locked"].(bool); ok {
			if err := pm.Active().SetLayerLocked(target, locked); err != nil {
				return nil, err
			}
		}
		return jsonPaintResult(map[string]any{"ok": true, "layers": pm.Active().ListLayers()}), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_layer_list",
		Description: "List all layers in the Studio Paint canvas from bottom to top.",
		InputSchema: map[string]interface{}{"type": "object", "properties": map[string]interface{}{}},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		c := pm.Active()
		return jsonPaintResult(map[string]any{
			"width":  c.Width,
			"height": c.Height,
			"layers": c.ListLayers(),
		}), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_draw_stroke",
		Description: "Draw a smooth anti-aliased Catmull-Rom brush stroke on the active layer. Supports ink (tapered), pencil, airbrush, watercolor, and eraser.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"points": map[string]interface{}{
					"type":        "array",
					"description": "Array of {x, y, pressure?} points along the stroke",
					"items": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"x":        map[string]interface{}{"type": "number"},
							"y":        map[string]interface{}{"type": "number"},
							"pressure": map[string]interface{}{"type": "number"},
						},
						"required": []string{"x", "y"},
					},
				},
				"brush":      map[string]interface{}{"type": "string", "description": "ink, pencil, airbrush, watercolor, flat (directional painterly), smudge (blend), or eraser"},
				"size":       map[string]interface{}{"type": "number", "description": "Brush diameter in pixels (default 4)"},
				"color":      map[string]interface{}{"type": "string", "description": "Hex color e.g. #1E1E24"},
				"opacity":    map[string]interface{}{"type": "number", "description": "Opacity 0.0..1.0 (default 1.0)"},
				"taper_in":   map[string]interface{}{"type": "number", "description": "Start taper fraction 0..0.5 (default 0.15 for ink)"},
				"taper_out":  map[string]interface{}{"type": "number", "description": "End taper fraction 0..0.5 (default 0.15 for ink)"},
				"symmetry_x": map[string]interface{}{"type": "boolean", "description": "Mirror stroke horizontally across canvas center"},
			},
			"required": []string{"points"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		pts, err := parsePaintPoints(args["points"])
		if err != nil {
			return nil, err
		}
		brush := paint.BrushType(strings.ToLower(getString(args, "brush")))
		if brush == "flat_painterly" {
			brush = paint.BrushFlat
		}
		if brush == "" {
			brush = paint.BrushInk
		}
		size := 4.0
		if v, ok := getFloat(args, "size"); ok && v > 0 {
			size = v
		}
		col := color.NRGBA{R: 30, G: 30, B: 36, A: 255}
		if hex := getString(args, "color"); hex != "" {
			parsed, err := paint.ParseHexColor(hex)
			if err != nil {
				return nil, err
			}
			col = parsed
		}
		opacity := 1.0
		if v, ok := getFloat(args, "opacity"); ok {
			opacity = v
		}
		taperIn := 0.0
		taperOut := 0.0
		if brush == paint.BrushInk {
			taperIn, taperOut = 0.15, 0.15
		}
		if v, ok := getFloat(args, "taper_in"); ok {
			taperIn = v
		}
		if v, ok := getFloat(args, "taper_out"); ok {
			taperOut = v
		}
		symX := boolFromArg(args, "symmetry_x", false)

		err = pm.Active().DrawStroke(paint.StrokeOpts{
			Brush:     brush,
			Size:      size,
			Color:     col,
			Opacity:   opacity,
			TaperIn:   taperIn,
			TaperOut:  taperOut,
			SymmetryX: symX,
		}, pts)
		if err != nil {
			return nil, err
		}
		return jsonPaintResult(map[string]any{"ok": true, "points": len(pts)}), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_fill_bezier",
		Description: "Fill a smooth closed Catmull-Rom shape on the active layer (ideal for hair, skin, clothes, cel-shading).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"points": map[string]interface{}{
					"type":        "array",
					"description": "Closed polygon/spline control points [{x, y}, ...]",
					"items": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"x": map[string]interface{}{"type": "number"},
							"y": map[string]interface{}{"type": "number"},
						},
						"required": []string{"x", "y"},
					},
				},
				"color":      map[string]interface{}{"type": "string", "description": "Hex fill color e.g. #FFD6D6"},
				"symmetry_x": map[string]interface{}{"type": "boolean"},
			},
			"required": []string{"points", "color"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		pts, err := parsePaintPoints(args["points"])
		if err != nil {
			return nil, err
		}
		col, err := paint.ParseHexColor(getString(args, "color"))
		if err != nil {
			return nil, err
		}
		symX := boolFromArg(args, "symmetry_x", false)
		if err := pm.Active().DrawBezierFill(pts, col, symX); err != nil {
			return nil, err
		}
		return jsonPaintResult(map[string]any{"ok": true}), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_flood_fill",
		Description: "Flood-fill an enclosed region on the active layer starting at (x, y).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"x":         map[string]interface{}{"type": "integer"},
				"y":         map[string]interface{}{"type": "integer"},
				"color":     map[string]interface{}{"type": "string"},
				"tolerance": map[string]interface{}{"type": "integer", "description": "Color tolerance 0..255 (default 24)"},
			},
			"required": []string{"x", "y", "color"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		x := intFromArg(args, "x", 0)
		y := intFromArg(args, "y", 0)
		tol := uint8(intFromArg(args, "tolerance", 24))
		col, err := paint.ParseHexColor(getString(args, "color"))
		if err != nil {
			return nil, err
		}
		if err := pm.Active().FloodFill(x, y, col, tol); err != nil {
			return nil, err
		}
		return jsonPaintResult(map[string]any{"ok": true}), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_draw_ellipse",
		Description: "Draw an anti-aliased filled or stroked ellipse on the active layer (ideal for anime irises, pupils, eye catchlights, head guides, buttons).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"cx":          map[string]interface{}{"type": "number", "description": "Center X"},
				"cy":          map[string]interface{}{"type": "number", "description": "Center Y"},
				"rx":          map[string]interface{}{"type": "number", "description": "Horizontal radius"},
				"ry":          map[string]interface{}{"type": "number", "description": "Vertical radius"},
				"color":       map[string]interface{}{"type": "string", "description": "Hex color (supports #RRGGBBAA)"},
				"fill":        map[string]interface{}{"type": "boolean", "description": "True for solid fill, false for outline (default true)"},
				"stroke_size": map[string]interface{}{"type": "number", "description": "Outline width when fill=false (default 3)"},
				"symmetry_x":  map[string]interface{}{"type": "boolean", "description": "Mirror horizontally across canvas center"},
			},
			"required": []string{"cx", "cy", "rx", "ry", "color"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		cx, _ := getFloat(args, "cx")
		cy, _ := getFloat(args, "cy")
		rx, _ := getFloat(args, "rx")
		ry, _ := getFloat(args, "ry")
		col, err := paint.ParseHexColor(getString(args, "color"))
		if err != nil {
			return nil, err
		}
		fill := boolFromArg(args, "fill", true)
		strokeSize := 3.0
		if v, ok := getFloat(args, "stroke_size"); ok && v > 0 {
			strokeSize = v
		}
		symX := boolFromArg(args, "symmetry_x", false)
		if err := pm.Active().DrawEllipse(cx, cy, rx, ry, col, fill, strokeSize, symX); err != nil {
			return nil, err
		}
		return jsonPaintResult(map[string]any{"ok": true}), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_gradient",
		Description: "Paint a linear or radial gradient on the active layer (great on clipped shadow/highlight or background layers).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"x1":     map[string]interface{}{"type": "number"},
				"y1":     map[string]interface{}{"type": "number"},
				"x2":     map[string]interface{}{"type": "number"},
				"y2":     map[string]interface{}{"type": "number"},
				"color1": map[string]interface{}{"type": "string", "description": "Start hex color (supports #RRGGBBAA)"},
				"color2": map[string]interface{}{"type": "string", "description": "End hex color (supports #RRGGBBAA)"},
				"radial": map[string]interface{}{"type": "boolean", "description": "True for radial gradient from (x1,y1) to (x2,y2)"},
			},
			"required": []string{"x1", "y1", "x2", "y2", "color1", "color2"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		x1, _ := getFloat(args, "x1")
		y1, _ := getFloat(args, "y1")
		x2, _ := getFloat(args, "x2")
		y2, _ := getFloat(args, "y2")
		c1, err := paint.ParseHexColor(getString(args, "color1"))
		if err != nil {
			return nil, err
		}
		c2, err := paint.ParseHexColor(getString(args, "color2"))
		if err != nil {
			return nil, err
		}
		radial := boolFromArg(args, "radial", false)
		if err := pm.Active().DrawGradient(x1, y1, x2, y2, c1, c2, radial); err != nil {
			return nil, err
		}
		return jsonPaintResult(map[string]any{"ok": true}), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_blur_layer",
		Description: "Apply a smooth Gaussian blur to the active layer (ideal on clipped shadow/highlight/blush layers for soft painterly transitions).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"radius": map[string]interface{}{"type": "number", "description": "Blur radius in pixels (1..40, default 8)"},
			},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		rad := 8.0
		if v, ok := getFloat(args, "radius"); ok && v > 0 {
			rad = v
		}
		if err := pm.Active().BlurLayer(rad); err != nil {
			return nil, err
		}
		return jsonPaintResult(map[string]any{"ok": true, "radius": rad}), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_draw_batch",
		Description: "Execute multiple drawing operations (stroke, fill_bezier, ellipse) on the active layer in a single fast call (ideal for hair strands, eyelashes, eye assembly, or cel-shading passes).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"ops": map[string]interface{}{
					"type":        "array",
					"description": "List of operations: {op: 'stroke'|'fill_bezier'|'ellipse', ...fields matching the single tool}",
					"items":       map[string]interface{}{"type": "object"},
				},
			},
			"required": []string{"ops"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		rawOps, ok := args["ops"].([]interface{})
		if !ok || len(rawOps) == 0 {
			return nil, fmt.Errorf("ops must be a non-empty array")
		}
		c := pm.Active()
		done := 0
		for i, item := range rawOps {
			opMap, ok := item.(map[string]interface{})
			if !ok {
				continue
			}
			kind := strings.ToLower(getString(opMap, "op"))
			switch kind {
			case "stroke":
				pts, err := parsePaintPoints(opMap["points"])
				if err != nil {
					return nil, fmt.Errorf("op[%d] stroke: %w", i, err)
				}
				b := paint.BrushType(strings.ToLower(getString(opMap, "brush")))
				if b == "flat_painterly" {
					b = paint.BrushFlat
				}
				if b == "" {
					b = paint.BrushInk
				}
				sz := 4.0
				if v, ok := getFloat(opMap, "size"); ok && v > 0 {
					sz = v
				}
				col := color.NRGBA{R: 30, G: 30, B: 36, A: 255}
				if hex := getString(opMap, "color"); hex != "" {
					if parsed, err := paint.ParseHexColor(hex); err == nil {
						col = parsed
					}
				}
				op := 1.0
				if v, ok := getFloat(opMap, "opacity"); ok {
					op = v
				}
				ti, to := 0.0, 0.0
				if b == paint.BrushInk {
					ti, to = 0.15, 0.15
				}
				if v, ok := getFloat(opMap, "taper_in"); ok {
					ti = v
				}
				if v, ok := getFloat(opMap, "taper_out"); ok {
					to = v
				}
				if err := c.DrawStroke(paint.StrokeOpts{
					Brush: b, Size: sz, Color: col, Opacity: op,
					TaperIn: ti, TaperOut: to, SymmetryX: boolFromArg(opMap, "symmetry_x", false),
				}, pts); err != nil {
					return nil, err
				}
				done++
			case "fill_bezier":
				pts, err := parsePaintPoints(opMap["points"])
				if err != nil {
					return nil, fmt.Errorf("op[%d] fill_bezier: %w", i, err)
				}
				col, err := paint.ParseHexColor(getString(opMap, "color"))
				if err != nil {
					return nil, fmt.Errorf("op[%d] fill_bezier color: %w", i, err)
				}
				if err := c.DrawBezierFill(pts, col, boolFromArg(opMap, "symmetry_x", false)); err != nil {
					return nil, err
				}
				done++
			case "ellipse":
				cx, _ := getFloat(opMap, "cx")
				cy, _ := getFloat(opMap, "cy")
				rx, _ := getFloat(opMap, "rx")
				ry, _ := getFloat(opMap, "ry")
				col, err := paint.ParseHexColor(getString(opMap, "color"))
				if err != nil {
					return nil, fmt.Errorf("op[%d] ellipse color: %w", i, err)
				}
				ss := 3.0
				if v, ok := getFloat(opMap, "stroke_size"); ok && v > 0 {
					ss = v
				}
				if err := c.DrawEllipse(cx, cy, rx, ry, col, boolFromArg(opMap, "fill", true), ss, boolFromArg(opMap, "symmetry_x", false)); err != nil {
					return nil, err
				}
				done++
			default:
				return nil, fmt.Errorf("op[%d]: unknown op %q (use stroke, fill_bezier, or ellipse)", i, kind)
			}
		}
		return jsonPaintResult(map[string]any{"ok": true, "executed": done}), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_snapshot",
		Description: "Capture the current composited canvas (or a zoomed crop region) as a PNG image so you can visually inspect proportions, lineart, and colors.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"x":      map[string]interface{}{"type": "integer"},
				"y":      map[string]interface{}{"type": "integer"},
				"width":  map[string]interface{}{"type": "integer"},
				"height": map[string]interface{}{"type": "integer"},
				"grid":   map[string]interface{}{"type": "boolean", "description": "Overlay a 128px coordinate grid & center symmetry line for spatial accuracy (default true)"},
			},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		var region *image.Rectangle
		w := intFromArg(args, "width", 0)
		h := intFromArg(args, "height", 0)
		if w > 0 && h > 0 {
			x := intFromArg(args, "x", 0)
			y := intFromArg(args, "y", 0)
			r := image.Rect(x, y, x+w, y+h)
			region = &r
		}
		showGrid := boolFromArg(args, "grid", true)
		b64, rw, rh, err := pm.Active().SnapshotPNGBase64WithGrid(region, showGrid)
		if err != nil {
			return nil, err
		}
		res := ImageResult(b64, "image/png")
		meta, _ := json.Marshal(map[string]any{
			"width":  rw,
			"height": rh,
			"layers": pm.Active().ListLayers(),
		})
		res.Content = append(res.Content, ContentItem{Type: "text", Text: string(meta)})
		return res, nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_paint_export",
		Description: "Export the composited Studio Paint canvas to a PNG or JPEG file.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path":    map[string]interface{}{"type": "string", "description": "Destination file path (.png or .jpg/.jpeg)"},
				"format":  map[string]interface{}{"type": "string", "description": "png or jpeg (inferred from path if omitted)"},
				"quality": map[string]interface{}{"type": "integer", "description": "JPEG quality 1..100 (default 92)"},
			},
			"required": []string{"path"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		dest := getString(args, "path")
		if dest == "" {
			return nil, fmt.Errorf("path is required")
		}
		if !filepath.IsAbs(dest) {
			dest = filepath.Join(s.resolveWorkspaceCtx(ctx), dest)
		}
		format := strings.ToLower(getString(args, "format"))
		if format == "" {
			ext := strings.ToLower(filepath.Ext(dest))
			if ext == ".jpg" || ext == ".jpeg" {
				format = "jpeg"
			} else {
				format = "png"
			}
		}
		if format == "jpeg" || format == "jpg" {
			q := intFromArg(args, "quality", 92)
			if err := pm.Active().ExportJPEG(dest, q, color.NRGBA{R: 255, G: 255, B: 255, A: 255}); err != nil {
				return nil, err
			}
		} else {
			if err := pm.Active().ExportPNG(dest); err != nil {
				return nil, err
			}
		}
		return jsonPaintResult(map[string]any{"ok": true, "path": dest, "format": format}), nil
	})
}

func jsonPaintResult(v any) *ToolCallResult {
	b, _ := json.MarshalIndent(v, "", "  ")
	return TextResult(string(b))
}

func clampPaintDim(v int) int {
	if v < 64 {
		return 64
	}
	if v > 2048 {
		return 2048
	}
	return v
}

func intFromArg(m map[string]interface{}, key string, def int) int {
	if v, ok := getFloat(m, key); ok {
		return int(v)
	}
	return def
}

func boolFromArg(m map[string]interface{}, key string, def bool) bool {
	if v, ok := m[key].(bool); ok {
		return v
	}
	return def
}

func parsePaintPoints(raw interface{}) ([]paint.Point, error) {
	arr, ok := raw.([]interface{})
	if !ok || len(arr) == 0 {
		return nil, fmt.Errorf("points must be a non-empty array")
	}
	pts := make([]paint.Point, 0, len(arr))
	for _, item := range arr {
		m, ok := item.(map[string]interface{})
		if !ok {
			continue
		}
		x, okX := getFloat(m, "x")
		y, okY := getFloat(m, "y")
		if !okX || !okY {
			continue
		}
		p, _ := getFloat(m, "pressure")
		pts = append(pts, paint.Point{X: x, Y: y, Pressure: p})
	}
	if len(pts) == 0 {
		return nil, fmt.Errorf("no valid {x, y} points provided")
	}
	return pts, nil
}
