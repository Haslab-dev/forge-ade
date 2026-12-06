# CR-09: Studio Mode Project & Session Isolation (`~/.forge-ade`)

- **Status**: Applied
- **Date**: 2026-12-07
- **Scope**: `app/native/pkg/ui/`

## Problem Statement
Studio Mode (`ModeStudio`) shares `AgentState.ActiveSessionID` and initializes `StudioWorkspacePath` to the Agent's `rootDir`, causing Studio Mode to open coding sessions from other Agent projects and mix workspaces when switching between Agent Mode and Studio Mode.

## Changes
- Initialize `StudioWorkspacePath` and `Studio` manager to `~/.forge-ade` (`studioForgeRoot()`) instead of Agent's `rootDir`.
- Track `AgentActiveSessionID` and `StudioActiveSessionID` separately in `AppUI`; `setMode` saves and restores each mode's active session and workspace independently so Studio never opens coding sessions from Agent projects and Agent never inherits Studio sessions.
- Add a first-class default `"Studio"` project group in the sidebar (`FolderPath: ~/.forge-ade`, same pinned level as `"General"`), with dedicated `TablerSparkles` icon and `handleNewStudioTask` / `NewAgentTaskInProject` isolation.
- In `selectAgentSession`, if in `ModeStudio` and the user clicks a non-Studio coding session, switch cleanly to `ModeAgent` while preserving `StudioActiveSessionID`.

## Verification
- `go build ./... && go vet ./...`
- `go test ./app/native/pkg/ui`
- `go build -o build/forge-ade ./app/native/cmd/forge-ade`
