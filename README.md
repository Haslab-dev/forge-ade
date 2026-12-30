# ForgeADE-Arca

**Native AI Development Environment (ADE)** ported from Go (`forge-ade` / MyGo + `RakitKode`) to **TS-native Arca (`0.3.0`)** with **Apple Metal GPU UI** (`pkg/ui` + `pkg/native`), **174 Tabler SVG vector icons**, reusable **ArcaX UI Kit**, **zero-idle-CPU spring/ease animations**, and capability-audited `core/` packages.

## Features
- **Reusable ArcaX UI Kit (`app/native/src/components/kit`):** `KitButton`, `KitIconButton`, `KitBadge`, `KitEmptyState`, `KitModalShell`, `KitPopoverCard`, `KitResizeHandle` with hover/active feedback, macOS cursors, and floating tooltips.
- **174 Tabler + Brand SVG Icons (`app/native/assets/icons` + `app/native/pkg/icons`):** Rasterized into a 256-slot Retina 2x Metal icon atlas (`stroke` + `fill` + custom `viewBox` support) alongside Geist fonts, brand icons, and notification audio assets.
- **Zero-Idle-CPU Native Animations (`pkg/ui/src/anim.arca`):** Spring physics (`Switch`, `anim_spring`), eased modal/popover/drawer entrance (`anim_enter`), smooth hover/active color transitions (`transition-colors duration-150`), breathing `animate-pulse` streaming indicators, and smooth scroll-to-bottom glide (`scroll_smooth_step`) — automatically dropping back to `0.0%` idle CPU when settled.
- **Horizontal + Vertical Scrolling:** Native trackpad `dx`/`dy` + `Shift+Wheel` support across tabs (`HScroll`), Kanban lanes, Code Editor, Git Diff viewer, and drawers with slim scrollbar thumbs.
- **Internal RakitKode Engine (`core/rakitkode`):** Agent Mode, Bot Mode, Editor Mode, Kanban, Studio v2, Git Client, Settings (Obsidian Dark / Midnight Iris / Warm Stone Light), streaming chat deltas, and multi-harness ACP support.
- **Headless CLIs:** `app/cli/forge-mcp` (154 KB) and `app/cli/forge-agent` (113 KB).

## Build & Visual Feedback Loop

```bash
arca pkg audit
arca check app/native/src/main.arca
arca build --backend=c -O3 -o build/forge-ade-arca app/native/src/main.arca
arca build --backend=c -O3 -o app/cli/forge-mcp/build/forge-mcp app/cli/forge-mcp/src/main.arca
arca build --backend=c -O3 -o app/cli/forge-agent/build/forge-agent app/cli/forge-agent/src/main.arca

# Run unit tests (261 checks)
arca run tests/port_core_test.arca
arca run tests/port_studio_test.arca
arca run tests/port_ui_anim_test.arca

# Launch live desktop app or capture any scene offscreen (Retina 2x PNG)
./build/forge-ade-arca
./build/forge-ade-arca --capture-scene agent /tmp/forge_agent.png
./build/forge-ade-arca --capture-scene agent-light /tmp/forge_light.png
./build/forge-ade-arca --capture-scene model-popover /tmp/forge_model.png
```
