# CR-07: Pane Snapshot Persistence & Lazy ACP Write/Read/Edit File Preview

- **Status**: Applied
- **Date**: 2026-12-06
- **Scope**: `app/native/pkg/ui/`

## Problem Statement
1. **Closed editor tabs reopen when switching Agent tabs**: In `switchWorkspaceInternal` (`app.go:3811, 3859`), whenever `len(a.Editor.OpenTabPaths) == 0`, it unconditionally calls `FirstFile()` and opens a tab—even when `WorkspaceEditorSnapshots[newKey]` exists with 0 tabs because the user explicitly closed all tabs before switching to Agent B and back to Agent A.
2. **ACP `Write` / `Read` / `Edit` blocks not inspectable**: ACP agents often emit `Read` with meta-only output (`"4166 lines, 136273 bytes"`) or `Write`/`Edit` without inline `content`/`old_string`/`new_string`, leaving the expanded tool block empty or un-previewable.

## Changes
- Track `hadSnapshot` in `switchWorkspaceInternal` (`app.go`) and only auto-open `FirstFile()` when `!hadSnapshot && a.isEditorActive()`.
- Add lazy, async, per-`tool.ID` cached file/diff preview (`toolFilePreviewCache`) triggered **only when `thisTool.Expanded == true`** (zero per-frame or collapsed-transcript overhead) for ACP `Read` (meta-only), `Write`, and `Edit` blocks, complete with `[Open]` in `renderToolReadBlock` / `DiffView`.

## Verification
- `go build ./... && go vet ./...`
- `go test ./app/native/...`
- `go build -o build/forge-ade ./app/native/cmd/forge-ade`
