package engine

import (
	"context"
	"time"

	"github.com/Haslab-dev/RakitKode/tools"
	"github.com/hasdev/forge-ade/core/forgemcp"
)

// RegisterInternalPaintTools registers ForgeADE's built-in Studio Paint drawing
// tools directly into the internal RakitKode ToolRegistry so Studio agents can
// draw onto layered canvases and export PNG/JPEG files.
func (e *Engine) RegisterInternalPaintTools() int {
	if e == nil || e.ToolReg == nil || e.PaintMgr == nil {
		return 0
	}
	srv := forgemcp.NewServer(e.WorkspaceRoot)
	srv.RegisterPaintTools(e.PaintMgr)

	exported := srv.ExportTools()
	for _, item := range exported {
		t := item.Tool
		h := item.Handler
		if h == nil {
			continue
		}
		readOnly := t.Name == "forge_paint_layer_list" || t.Name == "forge_paint_snapshot"
		scope := "session"
		if readOnly {
			scope = "none"
		}
		handler := h
		e.ToolReg.Register(tools.ToolSpec{
			Name:            t.Name,
			Description:     t.Description,
			Parameters:      t.InputSchema,
			Cost:            "low",
			ReadOnly:        readOnly,
			NeedsApproval:   false,
			SideEffectScope: scope,
			Timeout:         30 * time.Second,
			Category:        "studio",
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
