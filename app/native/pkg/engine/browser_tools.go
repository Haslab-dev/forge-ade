package engine

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	"github.com/Haslab-dev/RakitKode/tools"
	"github.com/hasdev/forge-ade/core/forgemcp"
)

// RegisterInternalBrowserTools registers ForgeADE's built-in browser testing
// tools directly into the internal RakitKode ToolRegistry so internal agents
// and subagents can test frontend applications without Playwright or external MCP.
func (e *Engine) RegisterInternalBrowserTools() int {
	if e == nil || e.ToolReg == nil || e.BrowserUse == nil {
		return 0
	}
	srv := forgemcp.NewServer(e.WorkspaceRoot)
	srv.RegisterBrowserTools(e.BrowserUse)

	exported := srv.ExportTools()
	for _, item := range exported {
		t := item.Tool
		h := item.Handler
		if h == nil {
			continue
		}
		readOnly := isReadOnlyBrowserTool(t.Name)
		scope := "session"
		if readOnly {
			scope = "none"
		}
		handler := h
		toolName := t.Name
		e.ToolReg.Register(tools.ToolSpec{
			Name:            toolName,
			Description:     t.Description,
			Parameters:      t.InputSchema,
			Cost:            "medium",
			ReadOnly:        readOnly,
			NeedsApproval:   false,
			SideEffectScope: scope,
			Timeout:         90 * time.Second,
			Category:        "web",
			Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
				res, err := handler(ctx, args)
				if err != nil {
					return nil, err
				}
				return formatMCPResultForInternalTool(res)
			},
		})
	}
	return len(exported)
}

func isReadOnlyBrowserTool(name string) bool {
	switch name {
	case "forge_browser_status", "forge_browser_snapshot", "forge_browser_screenshot", "forge_browser_diagnostics":
		return true
	default:
		return false
	}
}

func formatMCPResultForInternalTool(res *forgemcp.ToolCallResult) (interface{}, error) {
	if res == nil {
		return map[string]any{"ok": true}, nil
	}
	var texts []string
	var hasImage bool
	for _, c := range res.Content {
		switch c.Type {
		case "text":
			if strings.TrimSpace(c.Text) != "" {
				texts = append(texts, c.Text)
			}
		case "image":
			hasImage = true
		}
	}
	joined := strings.TrimSpace(strings.Join(texts, "\n"))
	if res.IsError {
		if joined == "" {
			joined = "browser tool failed"
		}
		return nil, fmt.Errorf("%s", joined)
	}
	if hasImage {
		out := map[string]any{
			"captured":  true,
			"mime_type": "image/png",
		}
		if joined != "" {
			out["screenshot_path"] = joined
		}
		return out, nil
	}
	if joined == "" {
		return map[string]any{"ok": true}, nil
	}
	var parsed map[string]any
	if json.Unmarshal([]byte(joined), &parsed) == nil && parsed != nil {
		return parsed, nil
	}
	return map[string]any{"output": joined}, nil
}
