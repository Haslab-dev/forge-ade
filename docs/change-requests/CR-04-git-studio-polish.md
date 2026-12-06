# CR-04: Git Client & Studio Mode Polish & Performance

- **Status**: Planned
- **Date**: 2026-12-06
- **Scope**: `app/native/pkg/git/`, `app/native/pkg/engine/`, `app/native/pkg/ui/`, `core/git/`

## Problem Statement
1. **Git Client**: `renderGitChangesSurface` omits Merge Conflicts UI and Discard action; `SelectedDiffPath` stays stale after staging/discarding; `GitManager` swallows errors on Stage/Unstage/Discard, lacks `gitOpsBusy` guard on individual rows, and reads `gm.engine` outside `gm.mu`; `CommitDesc` is a single-line `TextInput` and `canCommit` checks stale `snap.CommitSummary`; `checkoutBranch`/`createBranch` swallow errors and close modal prematurely; `worktree_manager_modal` / `review_bar` / `worktree_strip` run sync git commands on UI thread.
2. **Studio Mode**: `studioQueuePrompt` mutates `AppUI` fields off the UI thread; `wfInputWrap` nests `ui.TextInput` (double border); `seedStr` snaps back while editing; `NewDefaultStep` collides IDs after deletion; 3-pane workflow overflows narrow windows; gallery `"Use as Ref"` collides with `row.Clicked()`; `renderStudioHeader` and `native-wf-topbar` duplicate buttons; `StudioPreviewPath` persists across domain switches; `renderStudioCodeView` reads disk every frame.

## Changes
- Add Conflicts & Discard UI to `renderGitChangesSurface`, clear/reselect stale `SelectedDiffPath`, surface git errors & guard concurrent ops in `GitManager`, use multiline `TextArea` for `CommitDesc`, check live `gm.CommitSummary`, capture `CombinedOutput` on git commands, and fix worktree switch via `a.switchWorkspace`.
- Dispatch `studioQueuePrompt` UI updates safely, fix `wfInputWrap` with `TextInputBase`, stabilize seed & step IDs, make Studio 3-pane layout responsive, guard gallery clicks, deduplicate topbar actions, clear `StudioPreviewPath` on domain switch, and cache code view file reads.

## Verification
- `go build ./... && go vet ./...`
- `go test ./app/native/... ./core/...`
