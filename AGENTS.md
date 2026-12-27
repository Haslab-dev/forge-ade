# AGENTS.md

Notes for AI coding agents working in this repository.

> [!IMPORTANT]
> **PRIMARY ACTIVE TARGET: `app/native/`**
> All active development, UI/UX polishing, bug fixes, and feature additions MUST be done directly in **`app/native/`** (pure-Go MyGo desktop application).
> The legacy Wails v3 webview version has been permanently archived to the branch **`archive-webview`**. The main branch is 100% focused on pure-Go native desktop architecture.

## Architecture

- **Primary Desktop App**: `app/native/` (Pure Go + MyGo GPU UI).
  - Composition root & engine wiring: `app/native/pkg/engine/`
  - UI layer (Screens, Modals, Viewers, UI Kit): `app/native/pkg/ui/` (`ui_kit.go`, `ui_modal_kit.go`, feature-scoped screens without `v1`/`v2` suffixes)
  - Internal editor & diff: `github.com/egoist/mygo/ui/editor`
  - Document & media viewers: `pdf_viewer.go`, `deck_viewer.go`, `browser_viewer.go`
  - Domain sub-packages: `app/native/pkg/{agent, editor, git, terminal, settings, theme, icons, fuzzy, workspace, database, palette, studio}`
- **Shared Domain Core**: `core/` (UI-agnostic packages: `accounts`, `acp`, `agentclirc`, `agentsession`, `automations`, `awake`, `board`, `browserbridge`, `browseruse`, `commitmsg`, `computeruse`, `dbviewer`, `discovery`, `editor`, `explorer`, `forgemcp`, `fsutil`, `git`, `music`, `paint`, `ports`, `quota`, `remote`, `remotefs`, `secrets`, `studio`, `taskinbox`, `terminal`, `watcher`, `workspace`).
  - Rule: `core/**` MUST NOT import `app/**` or GUI libraries.
  - Persistence: All JSON/state/credential writes MUST use `core/fsutil.WriteFileAtomic`.
- **Agent Engine**: `github.com/Haslab-dev/RakitKode` (external module managing LLM streaming, tools, skills, plugins, memory, MCP, and events bus).
- **Headless CLIs**: `app/cli/` (`forge-agent`, `forge-mcp`).
- **Archived Reference**: Branch `archive-webview` (legacy Wails v3 + React 19 / Vite).

## Non-negotiables

- Focus active work on `app/native/`. Keep single-binary zero-overhead architecture intact. Realistic steady-state RAM target is **80–120MB** (glass/image backgrounds, terminal PTY scrollback, and editor buffers legitimately hold bitmaps; the old <30MB figure was never achievable for this feature set). Keep per-frame allocations low (~400–500 allocs idle frames) and cap unbounded buffers (scrollback, image LRU, paint undo bytes).
- Styling in native uses semantic token utilities (`tc.Surface`, `tc.Border`, `tc.Accent`, `tc.Text`, `tc.ShadowMd`, `theme.FontMono`, `theme.LineHeight*`, …) and Crisp Rounded UI Kit primitives (`KitButton`, `KitIconButton`, `renderKitModal`, `renderKitPopover`). Never hardcode raw hex/RGB/RGBA colors, raw `"monospace"` font strings, or pixel-value `LineHeight` multipliers (enforced by `design_tokens_lint_test.go`).
- Background goroutines in `app/native/pkg/ui/` should use `a.goSafe(...)` and `a.lifecycleContext()` so panics are recovered and child tasks/processes terminate cleanly on `AppUI.Close()`.
- Keep wire contracts intact.
- Workflow Kanban Board: project tasks and backlog are tracked in `.forge/board_tasks.json`. Monitored in real time by `core/board/watcher.go`.

## Verify before finishing

```sh
# 1. Build and vet all packages
go build ./... && go vet ./... && gofmt -l .

# 2. Run unit tests
go test ./app/native/...
go test ./core/...

# 3. Build native binary
go build -o build/forge-ade ./app/native/cmd/forge-ade
```

## Conventions

- Commits: conventional commits (`feat(native): …`, `fix(ui): …`, `feat(core): …`, `chore: …`).
- Go business logic belongs in `core/` or `app/native/pkg/<domain>/`.
- Three different things are called "session" (PTY terminal session, agentsession CLI runner, agent chat session) — see `docs/ARCHITECTURE.md`.
