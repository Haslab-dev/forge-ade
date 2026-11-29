package forgemcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"

	"github.com/hasdev/forge-ade/core/computeruse"
)

// RegisterComputerTools registers all native macOS Computer-Use MCP tools.
func (s *Server) RegisterComputerTools(mgr *computeruse.Manager) {
	if mgr == nil {
		return
	}

	requireEnabled := func() error {
		if !mgr.IsEnabled() {
			return computeruse.ErrDisabled
		}
		return nil
	}

	s.RegisterTool(Tool{
		Name:        "forge_computer_status",
		Description: "Get live macOS Computer Use status, enabled state, screen dimensions, and Accessibility/Screen Recording permissions.",
		InputSchema: map[string]interface{}{
			"type":       "object",
			"properties": map[string]interface{}{},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		info := mgr.Settings()
		data, _ := json.MarshalIndent(info, "", "  ")
		return TextResult(string(data)), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_computer_windows",
		Description: "List visible on-screen normal-layer windows with title, app name, PID, and bounds.",
		InputSchema: map[string]interface{}{
			"type":       "object",
			"properties": map[string]interface{}{},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		if err := requireEnabled(); err != nil {
			return nil, err
		}
		windows, err := mgr.WindowList()
		if err != nil {
			return nil, err
		}
		data, _ := json.MarshalIndent(windows, "", "  ")
		return TextResult(string(data)), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_computer_screenshot",
		Description: "Capture a macOS desktop screenshot (full screen or optional region) and return base64 PNG image data plus the saved file path.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"x": map[string]interface{}{"type": "number", "description": "Optional region X coordinate"},
				"y": map[string]interface{}{"type": "number", "description": "Optional region Y coordinate"},
				"w": map[string]interface{}{"type": "number", "description": "Optional region width"},
				"h": map[string]interface{}{"type": "number", "description": "Optional region height"},
			},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		if err := requireEnabled(); err != nil {
			return nil, err
		}
		x, _ := getFloat(args, "x")
		y, _ := getFloat(args, "y")
		w, _ := getFloat(args, "w")
		h, _ := getFloat(args, "h")

		var shotPath, b64 string
		if w != 0 || h != 0 {
			region, err := computeruse.ValidateRegion(int(x), int(y), int(w), int(h))
			if err != nil {
				return nil, err
			}
			ws := s.GetWorkspace()
			if ws == "" {
				ws = os.TempDir()
			}
			var shotErr error
			shotPath, _, _, shotErr = mgr.Screenshot(ws, region)
			if shotErr != nil {
				return nil, shotErr
			}
			raw, readErr := os.ReadFile(shotPath)
			if readErr != nil {
				return nil, fmt.Errorf("failed to read screenshot %s: %w", shotPath, readErr)
			}
			b64 = base64.StdEncoding.EncodeToString(raw)
		} else {
			var shotErr error
			shotPath, b64, shotErr = mgr.ScreenshotBase64(ctx)
			if shotErr != nil {
				return nil, shotErr
			}
		}

		res := ImageResult(b64, "image/png")
		res.Content = append(res.Content, ContentItem{
			Type: "text",
			Text: shotPath,
		})
		return res, nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_computer_click",
		Description: "Click at screen coordinates (x, y) with optional mouse button (left|right|middle) and double-click.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"x":      map[string]interface{}{"type": "number", "description": "Target X coordinate"},
				"y":      map[string]interface{}{"type": "number", "description": "Target Y coordinate"},
				"button": map[string]interface{}{"type": "string", "description": "Mouse button: left (default), right, or middle"},
				"double": map[string]interface{}{"type": "boolean", "description": "Whether to double-click"},
			},
			"required": []string{"x", "y"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		if err := requireEnabled(); err != nil {
			return nil, err
		}
		x, okX := getFloat(args, "x")
		y, okY := getFloat(args, "y")
		if !okX || !okY {
			return nil, fmt.Errorf("x and y coordinates are required")
		}
		button := getString(args, "button")
		double, _ := args["double"].(bool)
		spec, err := computeruse.ValidateClick(int(x), int(y), button, double)
		if err != nil {
			return nil, err
		}
		if err := mgr.Click(spec); err != nil {
			return nil, err
		}
		return TextResult(fmt.Sprintf("Clicked %s at (%d, %d)", spec.Button, spec.X, spec.Y)), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_computer_move",
		Description: "Move the macOS mouse cursor to screen coordinates (x, y).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"x": map[string]interface{}{"type": "number", "description": "Target X coordinate"},
				"y": map[string]interface{}{"type": "number", "description": "Target Y coordinate"},
			},
			"required": []string{"x", "y"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		if err := requireEnabled(); err != nil {
			return nil, err
		}
		x, okX := getFloat(args, "x")
		y, okY := getFloat(args, "y")
		if !okX || !okY {
			return nil, fmt.Errorf("x and y coordinates are required")
		}
		if err := mgr.MoveCursor(x, y); err != nil {
			return nil, err
		}
		return TextResult(fmt.Sprintf("Moved cursor to (%.0f, %.0f)", x, y)), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_computer_drag",
		Description: "Drag with the left mouse button from (x1, y1) to (x2, y2).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"x1": map[string]interface{}{"type": "number", "description": "Start X coordinate"},
				"y1": map[string]interface{}{"type": "number", "description": "Start Y coordinate"},
				"x2": map[string]interface{}{"type": "number", "description": "End X coordinate"},
				"y2": map[string]interface{}{"type": "number", "description": "End Y coordinate"},
			},
			"required": []string{"x1", "y1", "x2", "y2"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		if err := requireEnabled(); err != nil {
			return nil, err
		}
		x1, okX1 := getFloat(args, "x1")
		y1, okY1 := getFloat(args, "y1")
		x2, okX2 := getFloat(args, "x2")
		y2, okY2 := getFloat(args, "y2")
		if !okX1 || !okY1 || !okX2 || !okY2 {
			return nil, fmt.Errorf("x1, y1, x2, and y2 coordinates are required")
		}
		if err := mgr.Drag(x1, y1, x2, y2); err != nil {
			return nil, err
		}
		return TextResult(fmt.Sprintf("Dragged from (%.0f, %.0f) to (%.0f, %.0f)", x1, y1, x2, y2)), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_computer_scroll",
		Description: "Scroll at screen coordinates (x, y) in a direction (up|down|left|right) by amount lines.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"x":         map[string]interface{}{"type": "number", "description": "Target X coordinate"},
				"y":         map[string]interface{}{"type": "number", "description": "Target Y coordinate"},
				"direction": map[string]interface{}{"type": "string", "description": "Scroll direction: up, down (default), left, or right"},
				"amount":    map[string]interface{}{"type": "number", "description": "Lines/rows to scroll (1-50, default 3)"},
			},
			"required": []string{"x", "y"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		if err := requireEnabled(); err != nil {
			return nil, err
		}
		x, okX := getFloat(args, "x")
		y, okY := getFloat(args, "y")
		if !okX || !okY {
			return nil, fmt.Errorf("x and y coordinates are required")
		}
		direction := getString(args, "direction")
		amount, _ := getFloat(args, "amount")
		spec, err := computeruse.ValidateScroll(int(x), int(y), direction, int(amount))
		if err != nil {
			return nil, err
		}
		if err := mgr.Scroll(spec); err != nil {
			return nil, err
		}
		return TextResult(fmt.Sprintf("Scrolled %s by %d at (%d, %d)", spec.Direction, spec.Amount, spec.X, spec.Y)), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_computer_type",
		Description: "Type UTF-8 text into the currently focused macOS control.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"text": map[string]interface{}{"type": "string", "description": "Text string to type"},
			},
			"required": []string{"text"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		if err := requireEnabled(); err != nil {
			return nil, err
		}
		text := getString(args, "text")
		if text == "" {
			return nil, fmt.Errorf("text is required")
		}
		if err := mgr.TypeText(text); err != nil {
			return nil, err
		}
		return TextResult(fmt.Sprintf("Typed %d characters", len(text))), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_computer_key",
		Description: "Press a key or key chord (e.g. 'Return', 'cmd+t', 'ctrl+shift+esc').",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"chord": map[string]interface{}{"type": "string", "description": "Key or modifier+key chord"},
			},
			"required": []string{"chord"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		if err := requireEnabled(); err != nil {
			return nil, err
		}
		chord := getString(args, "chord")
		if chord == "" {
			return nil, fmt.Errorf("chord is required")
		}
		if err := mgr.Key(chord); err != nil {
			return nil, err
		}
		return TextResult(fmt.Sprintf("Pressed key %q", chord)), nil
	})
}

func getFloat(m map[string]interface{}, key string) (float64, bool) {
	if m == nil {
		return 0, false
	}
	v, ok := m[key]
	if !ok || v == nil {
		return 0, false
	}
	switch n := v.(type) {
	case float64:
		return n, true
	case float32:
		return float64(n), true
	case int:
		return float64(n), true
	case int64:
		return float64(n), true
	default:
		return 0, false
	}
}
