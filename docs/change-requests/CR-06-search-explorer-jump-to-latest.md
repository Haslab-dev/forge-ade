# CR-06: Project & Explorer Search (Files, Folders, Content, Symbols) + Non-Blocking Jump to Latest

- **Status**: Applied
- **Date**: 2026-12-06
- **Scope**: `app/native/pkg/ui/`

## Problem Statement
1. **Search in Project (`⇧⌘F`) "No matches" bug**: `scheduleEditorSearch` relies on `time.AfterFunc` -> `Window.Update` without setting `FileSearchBusy = true` immediately or invalidating reliably, causing stale `"No matches"` display. Also lacks `Files` and `Symbols` tabs in `Search in Project`.
2. **Explorer Pane Search**: Explorer (`renderFilesPane`) only has a flat filename filter box, with no dedicated Search for `Files & Folders`, `Content`, and `Symbols`.
3. **Jump to Latest blocker**: `Jump to latest` renders as a centered full-width overlay pill at `Bottom(120)`, blocking the composer attachments and multiline input.

## Changes
- Fix `scheduleEditorSearch` to set `FileSearchBusy = true` immediately and debounce inside the background search goroutine with `ctx` cancellation; add `Files`, `Content`, and `Symbols` mode tabs to `Search in Project` (`project_search.go`) and `c.Key("ps-query")` + `AutoFocus()`.
- Add `Files` (matching files & folders), `Content`, and `Symbols` search modes directly in Explorer (`explorer.go`) with clickable results that open files/lines in the main editor.
- Replace the centered `Jump to latest` pill (`agent_view.go`) with a compact right-aligned (`Bottom(140).Right(24)`) `36x36` circular `TablerArrowDown` button featuring a GPU-accelerated rotating `ConicGradient` running border animation (`AnimationFrameRate(30)`).

## Verification
- `go build ./... && go vet ./...`
- `go test ./app/native/... ./core/...`
- `go build -o build/forge-ade ./app/native/cmd/forge-ade`
