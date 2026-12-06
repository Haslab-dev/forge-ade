# CR-02: Editor, File Explorer & Pane Open Fixes

- **Status**: Planned
- **Date**: 2026-12-06
- **Scope**: `app/native/pkg/editor/`, `app/native/pkg/workspace/`, `app/native/pkg/ui/`

## Problem Statement
1. **Explorer bugs**: `isFolderExpanded` reads `a.Workspace.FilterQuery` instead of `a.activeExplorerWorkspace()`. `Refresh()` resets `loadedDirs` on every tick and `renderExplorerTree` runs `ensureLoaded` synchronously on the UI thread. `renderFilesPane` and `renderSideFilePane` lack `closedThis` guards so clicking `×` immediately re-selects the closed tab. Local workspace indexing hides dotfiles, images/PDFs/videos, and empty folders. `buildFileTree` corrupts `ssh://` `FullPath`s with `filepath.Join`. New File/Folder modals ignore `activeExplorerWorkspace()` and folder renames leave stale open tabs.
2. **ModeEditor vs Mix-Pane split-brain**: 7 call sites assign `a.Mode = ModeEditor` directly instead of `a.setMode(ModeEditor)`.
3. **Split-pane & Tab bugs**: `renderEditorContent` checks `panePath == em.ActivePath` instead of `paneIdx == em.ActivePane`; `renderMinimap` and `renderBreadcrumbs` have static keys in splits; tab clicks don't update `em.Panes[em.ActivePane]`; `EnsureViewerTab` fails in split panes (`GetDoc == nil`); `CloseOthers`/`CloseToRight`/`CloseAll` leave ghost split panes and leak LSP `DidClose`.
4. **Open/Close/Reload bugs**: `OpenFile` appends tabs before `ReadFile` succeeds; `Cmd+W` skips `closeEditorTab` (leaking terminal PTYs); `ReloadIfChangedOnDisk` drops BOM/CRLF/Original/DiffBase updates; `renderEditorConfirmModal` doesn't clear pending state on backdrop dismiss; `em.ApplyTheme` and `AutoFocus` run every frame.

## Changes
- Fix `isFolderExpanded`, `closedThis` guards, `buildFileTree` `ssh://` handling, dotfiles/media/empty-dir indexing, async `LoadDir` state, and New/Rename modal workspace & folder-tab updates.
- Route all `a.Mode = ModeEditor` sites through `a.setMode(ModeEditor)`.
- Fix `isActivePane := paneIdx == em.ActivePane`, key `renderMinimap`/`renderBreadcrumbs` per pane, sync `em.Panes[em.ActivePane]` on tab selection, handle viewer tabs in splits, prune panes & call `LSP.DidClose` on bulk close.
- Guard `OpenFile` on read error, route `Cmd+W` through `closeEditorTab`, fix `ReloadIfChangedOnDisk` normalization, clear confirm modal state on close, and avoid redundant per-frame `AutoFocus`.

## Verification
- `go build ./... && go vet ./...`
- `go test ./app/native/... ./core/...`
