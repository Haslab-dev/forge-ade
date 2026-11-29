package forgemcp

import (
	"context"
	"encoding/base64"
	"encoding/json"
	"fmt"
	"os"

	"github.com/hasdev/forge-ade/core/browseruse"
)

// RegisterBrowserTools registers all Browser-Use tools for web interaction.
func (s *Server) RegisterBrowserTools(bm *browseruse.Manager) {
	if bm == nil {
		return
	}

	s.RegisterTool(Tool{
		Name: "forge_browser_open",
		Description: "Open a URL in ForgeADE's browser and return the page outline with interactive element refs. " +
			"The page renders live inside ForgeADE's browser viewer.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"url": map[string]interface{}{
					"type":        "string",
					"description": "Full URL to open (e.g. 'https://github.com' or 'localhost:3000')",
				},
			},
			"required": []string{"url"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		url := getString(args, "url")
		if url == "" {
			return nil, fmt.Errorf("url is required")
		}
		res, err := bm.Navigate(ctx, url)
		if err != nil {
			return nil, fmt.Errorf("browser navigate failed: %w", err)
		}
		data, _ := json.MarshalIndent(res, "", "  ")
		return TextResult(string(data)), nil
	})

	s.RegisterTool(Tool{
		Name: "forge_browser_snapshot",
		Description: "Extract an accessibility & DOM text outline of the current browser page with element references (e.g. @e1, @e2). " +
			"Use these refs to click or type into elements.",
		InputSchema: map[string]interface{}{
			"type":       "object",
			"properties": map[string]interface{}{},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		snapshot, err := bm.Snapshot(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to take browser snapshot: %w", err)
		}
		return TextResult(snapshot), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_browser_screenshot",
		Description: "Capture a full visual screenshot of the current browser page. Returns visual image data for multimodal vision models plus the saved PNG path.",
		InputSchema: map[string]interface{}{
			"type":       "object",
			"properties": map[string]interface{}{},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		shotPath, err := bm.Screenshot(ctx)
		if err != nil {
			return nil, fmt.Errorf("failed to take browser screenshot: %w", err)
		}
		raw, readErr := os.ReadFile(shotPath)
		if readErr != nil {
			return nil, fmt.Errorf("failed to read browser screenshot %s: %w", shotPath, readErr)
		}
		b64 := base64.StdEncoding.EncodeToString(raw)
		res := ImageResult(b64, "image/png")
		res.Content = append(res.Content, ContentItem{
			Type: "text",
			Text: shotPath,
		})
		return res, nil
	})

	s.RegisterTool(Tool{
		Name: "forge_browser_click",
		Description: "Click an interactive element in the browser by its reference label (e.g. '@e12' from a snapshot) " +
			"or by coordinate (x, y).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"ref": map[string]interface{}{
					"type":        "string",
					"description": "Element reference ID (e.g. '@e4') from snapshot",
				},
				"x": map[string]interface{}{
					"type":        "number",
					"description": "Optional X coordinate for direct click",
				},
				"y": map[string]interface{}{
					"type":        "number",
					"description": "Optional Y coordinate for direct click",
				},
			},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		ref := getString(args, "ref")
		if ref != "" {
			res, err := bm.Click(ctx, ref)
			if err != nil {
				return nil, err
			}
			data, _ := json.MarshalIndent(res, "", "  ")
			return TextResult(string(data)), nil
		}

		if xVal, okX := args["x"].(float64); okX {
			if yVal, okY := args["y"].(float64); okY {
				res, err := bm.ClickAt(ctx, xVal, yVal)
				if err != nil {
					return nil, err
				}
				data, _ := json.MarshalIndent(res, "", "  ")
				return TextResult(string(data)), nil
			}
		}

		return nil, fmt.Errorf("either 'ref' or ('x' and 'y') coordinates must be provided")
	})

	s.RegisterTool(Tool{
		Name: "forge_browser_type",
		Description: "Type text into a focused or referenced input field in the browser. " +
			"Optionally submit/press Enter after typing.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"ref": map[string]interface{}{
					"type":        "string",
					"description": "Target element reference (e.g. '@e3') from snapshot",
				},
				"text": map[string]interface{}{
					"type":        "string",
					"description": "Text string to type into the input",
				},
				"submit": map[string]interface{}{
					"type":        "boolean",
					"description": "Whether to press Enter after typing (defaults to false)",
				},
			},
			"required": []string{"ref", "text"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		ref := getString(args, "ref")
		text := getString(args, "text")
		submit := false
		if sVal, ok := args["submit"].(bool); ok {
			submit = sVal
		}
		res, err := bm.Type(ctx, ref, text, submit)
		if err != nil {
			return nil, err
		}
		data, _ := json.MarshalIndent(res, "", "  ")
		return TextResult(string(data)), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_browser_status",
		Description: "Get the current status, active URL, and title of ForgeADE's browser viewer.",
		InputSchema: map[string]interface{}{
			"type":       "object",
			"properties": map[string]interface{}{},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		status := bm.Status()
		data, _ := json.MarshalIndent(status, "", "  ")
		return TextResult(string(data)), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_browser_key",
		Description: "Press a keyboard key in the active browser page (e.g. 'enter', 'tab', 'escape', 'arrowdown', 'backspace').",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"key": map[string]interface{}{
					"type":        "string",
					"description": "Key name to press (enter, tab, escape, backspace, delete, space, arrowup, arrowdown, arrowleft, arrowright, home, end, pageup, pagedown)",
				},
			},
			"required": []string{"key"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		key := getString(args, "key")
		if key == "" {
			return nil, fmt.Errorf("key is required")
		}
		res, err := bm.Key(ctx, key)
		if err != nil {
			return nil, err
		}
		data, _ := json.MarshalIndent(res, "", "  ")
		return TextResult(string(data)), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_browser_scroll",
		Description: "Scroll the active browser page in a direction (up, down, left, right, top, bottom).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"direction": map[string]interface{}{
					"type":        "string",
					"description": "Scroll direction: up, down, left, right, top, or bottom",
				},
				"amount": map[string]interface{}{
					"type":        "number",
					"description": "Scroll steps (~100px each, default 5)",
				},
			},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		dir := getString(args, "direction")
		if dir == "" {
			dir = "down"
		}
		amount := 5
		if a, ok := getFloat(args, "amount"); ok && a > 0 {
			amount = int(a)
		}
		res, err := bm.Scroll(ctx, dir, amount)
		if err != nil {
			return nil, err
		}
		data, _ := json.MarshalIndent(res, "", "  ")
		return TextResult(string(data)), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_browser_eval",
		Description: "Evaluate JavaScript inside the active browser page to inspect DOM/state, computed styles, or run frontend assertions.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"script": map[string]interface{}{
					"type":        "string",
					"description": "JavaScript expression or async function body to execute in the page",
				},
			},
			"required": []string{"script"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		script := getString(args, "script")
		if script == "" {
			return nil, fmt.Errorf("script is required")
		}
		val, err := bm.Eval(ctx, script)
		if err != nil {
			return nil, err
		}
		data, _ := json.MarshalIndent(map[string]interface{}{"result": val}, "", "  ")
		return TextResult(string(data)), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_browser_wait",
		Description: "Wait until a CSS selector, text ('text:...'), or snapshot ref appears and is visible on the page.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"target": map[string]interface{}{
					"type":        "string",
					"description": "Target selector ('css:.btn', 'text:Welcome', '@e1', or bare selector/text)",
				},
				"timeout_ms": map[string]interface{}{
					"type":        "number",
					"description": "Maximum wait duration in milliseconds (default 5000)",
				},
			},
			"required": []string{"target"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		target := getString(args, "target")
		if target == "" {
			return nil, fmt.Errorf("target is required")
		}
		timeoutMs := 5000
		if t, ok := getFloat(args, "timeout_ms"); ok && t > 0 {
			timeoutMs = int(t)
		}
		res, err := bm.WaitFor(ctx, target, timeoutMs)
		if err != nil {
			return nil, err
		}
		data, _ := json.MarshalIndent(res, "", "  ")
		return TextResult(string(data)), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_browser_diagnostics",
		Description: "Inspect frontend runtime diagnostics captured from the page: console.error, console.warn, uncaught exceptions, unhandled rejections, and failed fetch/XHR requests.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"clear": map[string]interface{}{
					"type":        "boolean",
					"description": "Clear captured diagnostics after reading (defaults to false)",
				},
			},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		clear, _ := args["clear"].(bool)
		res, err := bm.Diagnostics(ctx, clear)
		if err != nil {
			return nil, err
		}
		data, _ := json.MarshalIndent(res, "", "  ")
		return TextResult(string(data)), nil
	})

	s.RegisterTool(Tool{
		Name: "forge_browser_run",
		Description: "Execute a multi-step frontend test/automation sequence in a single call. " +
			"Supported actions: navigate, wait, click, type, key, scroll, eval, assert_text, assert_selector, assert_no_errors, diagnostics, snapshot, screenshot.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"steps": map[string]interface{}{
					"type":        "array",
					"description": "Ordered list of browser actions/assertions to execute",
					"items": map[string]interface{}{
						"type": "object",
						"properties": map[string]interface{}{
							"action":     map[string]interface{}{"type": "string"},
							"url":        map[string]interface{}{"type": "string"},
							"ref":        map[string]interface{}{"type": "string"},
							"target":     map[string]interface{}{"type": "string"},
							"text":       map[string]interface{}{"type": "string"},
							"submit":     map[string]interface{}{"type": "boolean"},
							"key":        map[string]interface{}{"type": "string"},
							"direction":  map[string]interface{}{"type": "string"},
							"amount":     map[string]interface{}{"type": "number"},
							"script":     map[string]interface{}{"type": "string"},
							"timeout_ms": map[string]interface{}{"type": "number"},
							"clear":      map[string]interface{}{"type": "boolean"},
						},
						"required": []string{"action"},
					},
				},
			},
			"required": []string{"steps"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		rawSteps, ok := args["steps"]
		if !ok || rawSteps == nil {
			return nil, fmt.Errorf("steps array is required")
		}
		encoded, err := json.Marshal(rawSteps)
		if err != nil {
			return nil, fmt.Errorf("invalid steps: %w", err)
		}
		var steps []browseruse.ActionStep
		if err := json.Unmarshal(encoded, &steps); err != nil {
			return nil, fmt.Errorf("invalid steps schema: %w", err)
		}
		res, runErr := bm.RunSteps(ctx, steps)
		data, _ := json.MarshalIndent(res, "", "  ")
		if runErr != nil {
			return &ToolCallResult{
				Content: []ContentItem{{Type: "text", Text: string(data)}},
				IsError: true,
			}, nil
		}
		return TextResult(string(data)), nil
	})
}
