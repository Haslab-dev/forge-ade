# CHANGE REQUEST — CR-FORGE-STUDIO-2026-03

## ForgeADE Studio v2: Universal Creative Canvas, AI Layer Paint Studio & Visual Artifact Vault

| Field | Detail |
| --- | --- |
| **CR ID** | `CR-FORGE-STUDIO-2026-03` |
| **Target Modules** | `core/studio/*`, `core/paint/*`, `core/forgemcp/tools_paint.go`, `app/native/pkg/ui/studio_*`, `app/native/pkg/theme/*` |
| **Runtime Target** | Pure-Go MyGo Desktop App (`build/forge-ade`) |
| **Date** | 23 December 2026 |
| **Priority** | **P0 — Strategic Feature & UX Revamp** |
| **Change Type** | **Subtractive UI Cleanup + Image/Video Generator Removal + Core Storage Refactor + Multi-Surface Creative Engine** |
| **Prerequisite Build** | `CR-FORGE-UI-2026-02.1` (ForgeADE v2.1 Shell & Tokens) |
| **Out-of-Scope (Preserve Intact)** | `core/quota/*`, `core/watcher/*`, `core/board/*`, `app/native/pkg/agent/*`, `app/native/pkg/engine/engine.go`, `app/native/pkg/terminal/*`, `nav_rail.go` core mode routing, `surfaces.go`, `bots_screen.go`, `editor_view.go` |

## Additional Mandate
- Remove legacy Studio **Image Generator** & **Video Generator** (ComfyUI workflow pipeline, node graph WebView, generation API settings sections).
- Consolidate Studio into a **3-Surface Creative Suite (`Canvas | Paint | Vault`)**.

## Implementation Batches
1. **Batch 1**: `core/studio/{types,store,migrate}.go`, theme tokens (`StudioMat`, `HudBg`), CR-S01 (remove double header, stale title, rail music icon, Git footer), CR-S02 (`36px` flush-top `studio_header.go`), CR-S03 (`studio_chat.go` with Visual Snapshot Cards, token hover popover, Pin & Target pills).
2. **Batch 2**: `core/studio/{bridge_shim,exporter}.go`, CR-S04 (`studio_canvas.go`, `studio_filmstrip.go`), CR-S05 (`studio_inspector.go`), CR-S06 (`studio_export_modal.go`).
3. **Batch 3**: `core/paint/` layer lock & batch undo, `core/forgemcp/tools_paint.go` layer-safe guards, CR-S07 (`studio_paint_dock.go`, revamped `studio_paint.go`), CR-S08 (`studio_paint_layers.go`).
4. **Batch 4**: CR-S09 (`studio_vault.go`), CR-S10 (`studio_bridge_actions.go`), CR-S11 (shortcuts & theme calibration), CR-S12 (`core/studio/store_test.go`, `core/studio/migrate_test.go`, `app/native/pkg/ui/studio_v2_test.go`).

## Verification Criteria
- `gofmt -l ./core/studio/... ./app/native/...`
- `go build ./...`
- `go vet ./core/... ./app/native/...`
- `go test -v -count=1 ./core/studio/...`
- `go test -v -count=1 ./app/native/pkg/theme/... ./app/native/pkg/ui/...`
- `go build -o build/forge-ade ./app/native/cmd/forge-ade`
