# ForgeADE

**Native AI Development Environment (ADE)** — Built for autonomous coding agents, multi-agent orchestration, integrated code editing, git workflows, remote SSH/SFTP, automations, and live quota management.

> **Bahasa Indonesia:** ForgeADE adalah AI Development Environment desktop pure-Go (`app/native/`) berbasis GPU UI engine (**MyGo**), dirancang sebagai single executable binary dengan startup instan dan tanpa ketergantungan runtime Electron atau Node.js.

![CI](https://github.com/Haslab-dev/forge-ade/actions/workflows/ci.yml/badge.svg?branch=main)
![Go Version](https://img.shields.io/badge/Go-1.24%2B-00ADD8?logo=go)
![Platform](https://img.shields.io/badge/Platform-macOS%20%7C%20Linux%20%7C%20Windows-555)
![Architecture](https://img.shields.io/badge/Target-Pure%20Go%20Native-success)

---

## Architecture

ForgeADE menggunakan arsitektur **Modular Monolith** dengan pemisahan tegas antara UI layer dan domain core:

```
┌──────────────────────────────────────────────────────────────────────────┐
│                       DELIVERY / APPLICATION LAYER                       │
│                                                                          │
│   app/native/ (Primary Desktop App)      app/cli/ (Headless CLIs)        │
│   ├── cmd/forge-ade                      ├── forge-agent                 │
│   └── pkg/                               └── forge-mcp                   │
│       ├── ui/       (MyGo GPU views, modals, viewers)                    │
│       ├── agent/    (internal runner, ACP client, CLI sessions)          │
│       ├── editor/   (virtualized buffer, LSP, diff, minimap)           │
│       ├── git/      (diff, status, branches, PRs, worktrees)             │
│       ├── terminal/ (PTY sessions, command snippets)                     │
│       └── settings/ (providers, accounts, themes, preferences)           │
└────────────────────────────────────┬─────────────────────────────────────┘
                                     │ imports
┌────────────────────────────────────▼─────────────────────────────────────┐
│                  core/ — SHARED UI-AGNOSTIC DOMAIN LAYER                 │
│                                                                          │
│   accounts · acp · agentclirc · agentsession · automations · board ·     │
│   browseruse · commitmsg · computeruse · dbviewer · discovery · editor · │
│   explorer · forgemcp · git · lsp · quota · remote · remotefs · safe ·   │
│   snapshots · studio · terminal · watcher · workspace                    │
└────────────────────────────────────┬─────────────────────────────────────┘
                                     │ imports
┌────────────────────────────────────▼─────────────────────────────────────┐
│            RakitKode Engine (github.com/Haslab-dev/RakitKode)            │
│   LLM streaming, Pandu-Micro local routing, deferred MCP tool loading,   │
│   skills catalog, memory, lifecycle hooks, and events bus.               │
└──────────────────────────────────────────────────────────────────────────┘
```

### Layering Rules
- `core/**` **tidak boleh** mengimpor `app/**` atau library GUI (`mygo`).
- `app/native/` mengonsumsi `core/**` dan `RakitKode` melalui composition root di `app/native/pkg/engine/`.
- Versi legacy Wails/React telah diarsipkan di branch `archive-webview`; branch `main` berfokus penuh pada `app/native/` dan `core/`.

---

## Core Capabilities

- **Multi-Engine Agent Workspace**
  - **Internal Agent**: mendukung OpenAI, Anthropic, Gemini, Zhipu / Z.AI GLM, Ollama, dan gateway kustom, dengan local-only Pandu-Micro routing serta deferred MCP tool loading.
  - **ACP & Agent CLIs**: integrasi Google Antigravity (`agy`), Claude Code, Codex, dan OpenCode dengan session resumption.
  - **Quick Session Finder (`⌘E`) & Collapsed Rail Hover**: pencarian session lintas project secara instan, auto-expand search sidebar, dan pop-up hover daftar session terbaru pada ikon project saat sidebar di-collapse.
  - **4 Permission Modes**, Prompt Stash (`Alt+S`), Prompt History (`↑`/`↓`), Reasoning Effort selector, serta live telemetry & TPS (`LastTurnTPS`).

- **Accounts & Live Quota Monitoring**
  - Satu panel terpadu **Accounts & Quota** di Settings untuk **Antigravity** (multi-account OAuth/CLI), **Zhipu / Z.AI Coding Plan** (via API key untuk Global & BigModel CN), **Claude Code**, dan **Codex**.
  - Monitoring real-time jendela 5-jam, kuota mingguan, dan kuota MCP/web tool lengkap dengan countdown reset serta project/chat account binding.

- **Native Code Editor, Review & Git Client**
  - Engine editor & diff bawaan (`github.com/egoist/mygo/ui/editor`) dengan default **Unified Diff**, minimap, syntax highlighting, dan integrasi LSP.
  - **Git Client Surface**: branch switcher, Fetch/Pull/Push, Changes & AI commit message, Commit History graph, Branches, Pull Requests, dan Worktrees.

- **Remote SSH & SFTP Files**
  - Koneksi SSH langsung dari explorer maupun menu header (`⋯`), lengkap dengan shortcut **New Local Terminal** (selalu ke shell lokal), **Open SSH**, **Disconnect SSH**, serta panel SFTP remote files (upload, download, create, rename, delete, dan edit file remote).

- **Automations, MCP Servers & Skills**
  - **Automations**: workflow terjadwal dengan visual canvas editor, approval gate, dan penyimpanan secrets aman.
  - **MCP Servers & Skills**: dukungan stdio/HTTP/SSE MCP servers dengan deferred loading dan auto-discovery `SKILL.md` (`.agents/skills/`, `~/.agents/skills/`, `~/.claude/skills/`).

- **Terminal & Rich Viewers**
  - Multi-tab PTY terminal dengan command snippets (`⌥S`) dan Ask Agent langsung dari error terminal.
  - In-App Browser (WebKit), PDF Viewer, Image Viewer (fit-to-viewport & zoom), serta Studio Presentation/Motion Viewer.

---

## Repository Layout

```text
forge-ade/
├── app/
│   ├── native/             # Primary pure-Go desktop app (MyGo GPU UI)
│   │   ├── cmd/forge-ade/  # Main binary entrypoint
│   │   └── pkg/            # ui, agent, editor, engine, git, terminal, settings, etc.
│   └── cli/                # Headless CLI tools (forge-agent, forge-mcp)
├── core/                   # Shared UI-agnostic Go domain packages
├── docs/                   # Architecture, ADRs, and design system docs
├── build/                  # Compiled binary output directory
└── Makefile                # Build & run targets
```

---

## Development Quickstart

### Prerequisites
- **Go 1.24+**
- **macOS** (Metal/WebKit), **Linux**, atau **Windows** (DirectX/WebView2)
- Tidak memerlukan Node.js, Bun, atau Electron

### Build & Run
```sh
# Jalankan langsung
GOWORK=off go run ./app/native/cmd/forge-ade

# Build binary ke build/forge-ade
GOWORK=off go build -o build/forge-ade ./app/native/cmd/forge-ade
./build/forge-ade
```

Atau menggunakan `Makefile`:
```sh
make native-run
make native-app
```

### Verify Before Committing
```sh
GOWORK=off go build ./... && GOWORK=off go vet ./... && gofmt -l app/native/ core/
GOWORK=off go test ./app/native/...
GOWORK=off go test ./core/...
```

---

## License

Didistribusikan di bawah lisensi Apache 2.0. Lihat [LICENSE](LICENSE) untuk detail lengkap.
