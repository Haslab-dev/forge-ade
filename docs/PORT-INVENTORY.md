# ForgeADE Blood port inventory

Sumber kebenaran: `/Users/hy4-mac-002/hasdev/personal/forge-ade`.
Target: repo ini. Dokumen stale (`ARCHITECTURE.md`, `PARITY.md`, native README) tidak dipakai sebagai spesifikasi.

## Skala

| Lapisan | Native | Blood sebelum fondasi ini |
|---|---:|---:|
| UI non-test | 115 file / ~79k LOC | 20 file / ~6.8k LOC |
| `app/native` | ~124k LOC | — |
| `core/` | 35 paket / ~57k LOC | 21 file / ~3.2k LOC |
| RakitKode | ~69k LOC | 16 file / ~4.8k LOC |

## Mode dan routing native

- `ModeAgent`, `ModeEditor`, `ModeSettings`, `ModeStudio`, `ModeBots`
- Board, Git, dan Automations adalah subview Agent, bukan mode proses terpisah
- Settings full-screen tanpa rail
- Ganti mode terjadi di jendela yang sama

## Geometri native

| Token | Nilai |
|---|---|
| Rail | 56 |
| Header / top cap | 36 |
| Rail macOS cap | 40 |
| Sidebar | 248, overlay 220–420 |
| Drawer | 344, clamp 280…min(750, 60%) |
| Drawer overlay | Right 10 / Top 44 / Bottom 10, radius 14 |
| Chat gutter | 32 |
| Chat lanes | 736 / 928 |
| Bots nav / inspector | 252 / 292 |
| Settings nav | 224 |
| Studio chat / filmstrip | 300 / 82 |
| Editor footer | 24 |

## Persistensi

- `~/.forge-ade/ui-prefs.json` harus mempertahankan semua kunci native
- Sesi Agent: `~/.forge-ade/sessions/<project>/<id>.json` + `info.json`
- ACP: `~/.forge-ade/acp_sessions.json`
- Board: `{workspace}/.forge/board_tasks.json`
- Bots: `bots.json`, `bot_groups.json`

## Batas Blood

- Editor MyGo harus dibangun di atas `v.editor`
- WKWebView butuh FFI; `View.surface` hanya lubang layout
- Terminal: `pty` + `vt`, bukan Ghostty
- Desktop hanya klik kiri
- TLS Blood unaudited; HTTPS tetap `curl`

## Golden matrix

Lihat `docs/GOLDEN-MATRIX.md`. Render Blood: `tools/headless_views.sh`.
