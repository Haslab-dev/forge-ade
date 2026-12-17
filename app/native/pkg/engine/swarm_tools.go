package engine

import (
	"context"
	"time"

	"github.com/Haslab-dev/RakitKode/tools"
	"github.com/hasdev/forge-ade/core/forgemcp"
)

// RegisterInternalSwarmTools registers ForgeADE's swarm orchestration tools
// (swarm_spawn_worker, swarm_status, swarm_collect_worker, etc.) directly into
// the internal RakitKode ToolRegistry so internal Orchestrator Bots can spawn
// parallel multi-workspace / worktree workers without needing an external MCP hop.
func (e *Engine) RegisterInternalSwarmTools(bridge forgemcp.SwarmBridge) int {
	if e == nil || e.ToolReg == nil || bridge == nil {
		return 0
	}
	srv := forgemcp.NewServer(e.WorkspaceRoot)
	srv.RegisterSwarmTools(bridge)

	exported := srv.ExportTools()
	for _, item := range exported {
		t := item.Tool
		h := item.Handler
		if h == nil {
			continue
		}
		readOnly := t.Name == "swarm_list_agents" || t.Name == "swarm_status" || t.Name == "swarm_collect_worker"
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
			Timeout:         60 * time.Second,
			Category:        "orchestration",
			Handler: func(ctx context.Context, args map[string]interface{}) (interface{}, error) {
				res, err := handler(ctx, args)
				if err != nil {
					return nil, err
				}
				return formatMCPResultForInternalTool(res)
			},
		})
	}
	if e.AgentMgr != nil {
		e.AgentMgr.ClearAllPinnedTools()
	}
	return len(exported)
}
