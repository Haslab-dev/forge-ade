# CR-03: Search, Symbols, Files, Folders & `@` Mentions

- **Status**: Planned
- **Date**: 2026-12-06
- **Scope**: `app/native/pkg/palette/`, `app/native/pkg/ui/`

## Problem Statement
1. **Quick Open (`Cmd+P` / `PaletteManager`)**: `FilteredFiles` reads `ws.Files` without `RLock`; `renderPaletteModal` computes all 3 modes every frame and `FilteredSymbols` runs synchronously on UI thread; `SelectedIndex` is not reset when query narrows; `switchExplorerWorkspace` doesn't update `Palette.Workspace`; `openSearchResult` opens in Side Preview instead of main editor when editing; `Cmd+K`/`Cmd+P` miss `cmdOrCtrl`.
2. **Sidebar & Project Search**: `"Files"` mode in `renderFileSearch` runs content grep instead of filename search; `runEditorSearch` ignores `activeExplorerWorkspace()` and rejects 1-char queries; `openSearchHitAtLine` and `jumpDocumentToLine` call `GoTo` after `Select` (collapsing highlight) and don't ensure `EditorPaneOpen = true`; `runEditorReplaceAll` omits `SetDirectories`.
3. **`@` Mentions & Outline**: `mentionMatches` calls `FilteredFiles()` (affected by Explorer's filter box) instead of `ws.Files`; `activeMentionToken` triggers inside emails (`a@b.com`); split composer lacks `@`/`/` menus; `renderOutlinePane` re-parses the full buffer every frame instead of using `cachedOutlineItemsForDoc`.

## Changes
- Add `ws.SnapshotFiles()` / `RLock` in `PaletteManager.FilteredFiles`, gate palette filtering to active mode, reset `SelectedIndex` on query change, sync `Palette.Workspace` on explorer switch, fix `openSearchResult` & `cmdOrCtrl`.
- Implement real filename/folder search for `"Files"` mode in `editor_search.go`, support 1-char queries, use `activeExplorerWorkspace()`, preserve selection on jump, and call `SetDirectories` before replace-all.
- Fix `mentionMatches` to read workspace files directly, add word-boundary check in `activeMentionToken`, wire slash/mention menus in split composer, and use `cachedOutlineItemsForDoc` in `renderOutlinePane`.

## Verification
- `go build ./... && go vet ./...`
- `go test ./app/native/... ./core/...`
