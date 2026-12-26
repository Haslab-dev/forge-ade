# ForgeADE-Arca

**Native AI Development Environment (ADE)** ported from Go (`forge-ade` + `RakitKode`) to **Arca** (`0.2027.01`) with **Apple Metal GPU UI** (`pkg/ui` + `pkg/native`) and capability-audited sans-I/O `core/` packages.

## Features
- **Internal RakitKode Engine (`core/rakitkode`):** Agent Mode, Bot Mode, Editor Mode, session history, streaming chat deltas, provider routing (`openai`, `anthropic`, `gemini`, `glm`, `ollama`, `pandu-micro`), and 4 permission modes.
- **Left-Rail Native Metal UI (`app/native`):** Minimal parity UI/UX focusing on **Agent Mode**, **Bot Mode**, **Editor Mode**, **History Sessions**, and **Streaming Chat** with rounded-rect Liquid Glass cards.
- **Live Stdio MCP Server (`app/cli/forge-mcp`):** Responds to `initialize`, `tools/list`, and `tools/call` over real stdin/stdout.
