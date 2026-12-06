# CR-01: Sub-agent Behaviour & Agent Persona Reliability

- **Status**: Planned
- **Date**: 2026-12-06
- **Scope**: `app/native/pkg/agent/`, `app/native/pkg/ui/`

## Problem Statement
1. **Data races & panics**: `AppUI.activeSubagents` mutates `a.subagentFirstSeen` without synchronization while called from both UI render and background pet ticker (`app.go:1571`). `snapshotSubagents` and UI surfaces read live `*AgentSession` fields after dropping `as.mu`.
2. **Persona persistence & dispatch bugs**: `AgentSession.PersonaID` is omitted from `diskSessionRaw` / `LoadSessionsFromDisk` / `SaveSessionToDisk`, never synced across `syncActiveSession` / `NewSession` / `ForkSession`, and dropped in `TriggerInternalTurn` when `sess.PersonaID == ""` while `as.ActivePersonaID != ""`. Bot Home Chat ignores `BotProfile.SystemPrompt` / `Limitations`, and `ExecuteHandoff` does not set `newSess.PersonaID`.
3. **Sub-agent lifecycle & status bugs**: `StopWorker` sets `Status = "stopped"`, which `HandleTurnDone` overwrites to `"idle"`, falsely waking the parent coordinator and moving Kanban tasks to `in_review`. `StopSubagent` only stops RakitKode internal subagents, not hybrid workers.
4. **UI inconsistencies & perf**: `activeSubagents` / `collectStatusData` omit running hybrid workers; `subagentStatus` maps `failed`/`stopped`/`awaiting-approval` to `"Idle"`; `renderWorktreeWorkerStartedCard` renders green `"Done"` for idle/stopped; `matchSubagentForTool` collides on multiple completed subagents of the same role; `loadAgyTranscriptMessages` runs `os.ReadFile` per-frame; `renderStatusPillFaceCircle` uses `ui.RGBA(1, 1, 1, 0.92)` instead of `ui.RGBA(255, 255, 255, 0.92)`.

## Changes
- Protect `subagentFirstSeen` with a mutex and prune stale entries.
- Persist `PersonaID` in `diskSessionRaw`, sync in `syncActiveSession` / `NewSession` / `ForkSession`, and honor `as.ActivePersonaID` fallback in `TriggerInternalTurn`.
- Preserve `"stopped"` status in `HandleTurnDone` / raw-LLM defer and skip `notifyParentWorkerSettled` when cancelled/stopped.
- Inject `BotProfile.FormatPersonaInstructions()` in Bot Home Chat sessions and set `newSess.PersonaID` in `ExecuteHandoff`.
- Support hybrid workers in `StopSubagent` and `collectStatusData`, fix `subagentStatus` / `renderWorktreeWorkerStartedCard` status labels, fix `snapshotSubagents` worktree branch & transcript caching, and fix `renderStatusPillFaceCircle` white eye color.

## Verification
- `go build ./... && go vet ./...`
- `go test ./app/native/... ./core/...`
