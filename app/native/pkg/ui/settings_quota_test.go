package ui

import (
	"testing"
	"time"

	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/terminal"
)

func TestRestartAllAntigravitySessionsSkipsStoppedCLISessions(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	wsDir := t.TempDir()
	cliMgr := agent.NewAgentCLIManagerLazy(wsDir, nil)

	started := time.Now().Add(-1 * time.Hour)
	stopped := &agent.AgentCLISession{
		ID:        "cli-agy-stopped",
		AgentID:   "antigravity",
		AgentName: "Antigravity CLI",
		Title:     "Old task",
		Command:   "agy",
		Cwd:       wsDir,
		Status:    "completed",
		StartedAt: started,
		EndedAt:   started.Add(5 * time.Minute),
		Terminal:  terminal.NewTerminalStateDeferred(wsDir),
	}
	staleRunning := &agent.AgentCLISession{
		ID:        "cli-agy-stale",
		AgentID:   "antigravity",
		AgentName: "Antigravity CLI",
		Title:     "Stale task",
		Command:   "agy",
		Cwd:       wsDir,
		Status:    "running", // Exited deferred terminal with no live process
		StartedAt: started,
		Terminal:  terminal.NewTerminalStateDeferred(wsDir),
	}

	cliMgr.Sessions[stopped.ID] = stopped
	cliMgr.Sessions[staleRunning.ID] = staleRunning

	app := &AppUI{CLIMgr: cliMgr}
	app.restartAllAntigravitySessionsSync("")

	if stopped.Status != "completed" || stopped.Terminal.Term() != nil {
		t.Fatalf("completed CLI session must not be restarted (status=%q term=%v)", stopped.Status, stopped.Terminal.Term())
	}
	if staleRunning.Terminal.Term() != nil || !staleRunning.StartedAt.Equal(started) {
		t.Fatalf("exited deferred CLI session must not be restarted (startedAt=%v term=%v)", staleRunning.StartedAt, staleRunning.Terminal.Term())
	}
}
