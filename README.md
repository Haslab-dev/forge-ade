# forge-ade-blood

Single-package **Blood** (`v0.0.23`) port of **ForgeADE** (native AI Development Environment) and its embedded **RakitKode** internal agent engine.

References:
- ForgeADE (Go + MyGo): `/Users/hy4-mac-002/hasdev/personal/forge-ade`
- RakitKode (Go): `/Users/hy4-mac-002/hasdev/personal/rakitkode`
- Blood Language: <https://github.com/anomalyco/blood>

## Architecture

Everything lives in **one Blood package** (`package.blood` at the repository root) using Blood's native ecosystem (`pkg/ui`, `pkg/ui/app`, `pkg/fuzzy`):

```text
forge_ade_blood/
├── package.blood                 # Single root package manifest (ui, ui.app, fuzzy)
├── main.blood                    # Entry point: CLI dispatch or native desktop GUI
├── src/
│   ├── cli.blood                 # Headless CLI (run, doctor, status, search, sessions, skills, memory)
│   ├── ui/
│   │   └── app.blood             # Native desktop GUI (pkg/ui + ui.app.Runner)
│   ├── core/                     # ForgeADE domain layer
│   │   ├── theme.blood           # v2 Obsidian Dark & Warm Stone Light tokens & geometry
│   │   ├── workspace.blood       # BFS file index, ignore rules, fuzzy filter, grep, CRUD
│   │   ├── git.blood             # git status porcelain, diffs, stage/unstage, commit, log
│   │   ├── board.blood           # Kanban board manager & JSON persistence
│   │   ├── settings.blood        # Settings tabs, custom slash commands, hooks, provider drafts
│   │   ├── commitmsg.blood       # AI commit message prompt, scrubber, deterministic fallback
│   │   ├── fuzzy.blood           # Basename-aware fuzzy matcher over pkg/fuzzy
│   │   └── engine.blood          # ForgeEngine composition root (~/.forge-ade compatible)
│   └── rakit/                    # RakitKode internal agent engine (ported into same package)
│       ├── store.blood           # Store root ($RAKIT_HOME / ~/.rakit) & BLAKE3 project slug
│       ├── events.blood          # Tier-1 event name contract & zero-RC EventBus
│       ├── permission.blood      # Plan/Build/Edit/Yolo/Auto pipeline & compound bash splitter
│       ├── loop_detector.blood   # Sliding-window LoopDetector, doom-loop guard, ThrashState
│       ├── llm_types.blood       # Roles, messages, profiles, pricing, context windows, errors
│       ├── llm_client.blood      # Go-compatible providers_config.json + profiles.json, curl HTTP, tool_calls
│       ├── memory.blood          # Persistent workspace/global memory (memory.json + MEMORY.md)
│       ├── skills.blood          # SKILL.md YAML frontmatter parser & multi-root discovery
│       ├── hooks.blood           # Lifecycle hooks matcher & exit-code-2 blocking runner
│       ├── checkpoint.blood      # File snapshot capture & restore (/undo, /rewind)
│       ├── tools.blood           # Ordered tool registry, legacy aliases, core tools
│       ├── agent_types.blood     # ContentBlock, AgentMessage, 7 built-in personas, Session
│       ├── agent_manager.blood   # Session lifecycle, prompt building, LLM turn execution
│       └── engine.blood          # RakitEngine facade & permission/hook/loop-checked tool runner
└── tests/
    ├── rakit_tests.blood         # RakitKode unit & integration tests
    └── core_tests.blood          # ForgeADE core & TempDir checkpoint tests
```

## Build, Check, Test & Run

Ensure Blood is on your `PATH`:

```sh
export PATH="$HOME/.blood/bin:$PATH"
```

```sh
blood check
blood test
blood build forge_ade_blood.main -o build/forge-ade-blood
```

### Usage

```sh
# Launch native desktop GUI (ForgeADE v2 Obsidian Slate)
./build/forge-ade-blood /path/to/workspace

# Headless CLI commands
./build/forge-ade-blood --help
./build/forge-ade-blood doctor .
./build/forge-ade-blood status .
./build/forge-ade-blood search "obsidian_dark" .
./build/forge-ade-blood sessions .
./build/forge-ade-blood skills .
./build/forge-ade-blood memory .
./build/forge-ade-blood run --model gpt-4o "summarize this repository"
```

## Data Compatibility

Reads the same `~/.forge-ade/` configuration layout as Go ForgeADE / RakitKode:
- `providers_config.json` (JSON array of provider profiles, or wrapped object)
- `profiles.json` (active `provider_id` and `model`)
- `integrations.json`, `agent_sessions.json`, `board_tasks.json`
- Discovers `SKILL.md` bundles across `~/.agents/skills`, `~/.claude/skills`, `~/.dsh/skills`, and workspace `.forge/skills` / `.agents/skills` / `.dsh/skills`

## Honest Port Scope vs Reference Go Repos

The Go reference repositories total ~200k LOC (`forge-ade` ~147k LOC including ~79k LOC of MyGo views, `rakitkode` ~53k LOC). This port delivers a clean, fully compiling, tested, single-package Blood architecture covering the core RakitKode agent engine, ForgeADE domain layer, Go-compatible config loading, headless CLI, and native `pkg/ui` desktop shell (Agent AI, Editor, Git Client, Kanban Board, Settings).

Advanced Go-only subsystems not yet ported include:
- Multi-tab PTY terminal (`pkg/pty`/`pkg/vt` integration)
- LSP client, Syntax-highlighted code editor & tree-sitter integration
- Remote HTTP/WebSocket server, SSH/SFTP, and Tailscale pairing
- ACP external CLI drivers (Claude Code / Codex / Antigravity / OpenCode)
- MCP stdio/HTTP client bridge, Browser Use, Computer Use, Studio/Media viewers, and Accounts/Quota polling
- Live SSE streaming token-by-token delivery and multi-step automatic `tool_calls` execution loop inside `send_message`
