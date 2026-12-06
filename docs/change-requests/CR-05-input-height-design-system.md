# CR-05: Composer Input Height & Design System Consistency

- **Status**: Planned
- **Date**: 2026-12-06
- **Scope**: `app/native/pkg/ui/`, `app/native/pkg/theme/`

## Problem Statement
1. **Composer input height/state loss ("input tidak keluar height (baris)")**: `TextAreaBase` and its parent `ui.Row` in `renderComposerCard` have no `c.Key(...)`, so conditional siblings (`slashActive`, `mentionActive`, `AttachedFiles`/`snippets`) shift sibling indices and reset `TextAreaBase`'s internal wrapped-height/focus/caret state. `card.Clip()` + in-flow `renderComposerMenu` can shrink `card` on shorter panes. Clicking `composer-rest-bar` doesn't focus `TextAreaBase`. Side Chat `TextAreaBase` in `drawer.go` clears `sess.Input` instead of `k.SetText("")`.
2. **Design system inconsistencies**: Hardcoded `ui.RGBA` / hex colors in `modals.go`, `project_switcher_modal.go`, `studio_view.go`, and `tc.Surface` text on `tc.Accent` buttons in `git_pr_worktrees.go` / `worktree_manager_modal.go`. Direct `c.Theme()` calls bypassing `a.ThemeMgr.Colors()` in `resize_handle.go`, `sidebar.go`, `agent_view.go`, `terminal_view.go`.

## Changes
- Key `TextAreaBase` and its wrapper row in `renderComposerCard`, float `renderComposerMenu` cleanly above the composer card, focus on `composer-rest-bar` click, fix Side Chat `k.SetText("")`, and style `CreateBody` `TextAreaBase` in `git_pr_worktrees.go`.
- Replace hardcoded colors with semantic `tc.*` tokens (`tc.AccentForeground`, `tc.Success`, `tc.Canvas`, `tc.Surface`) and unify `a.ThemeMgr.Colors()` usage.

## Verification
- `go build ./... && go vet ./...`
- `go test ./app/native/... ./core/...`
