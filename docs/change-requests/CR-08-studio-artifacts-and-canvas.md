# CR-08: Studio Mode Artifacts Isolation, Remove Redundant Footer Nav & `@` Mention Artifacts

- **Status**: Applied
- **Date**: 2026-12-06
- **Scope**: `app/native/pkg/ui/`

## Problem Statement
1. **Redundant Slides Footer Navigation**: `renderStudioUnifiedCanvasViewer` renders a bottom `slides-thumbnails-strip` (`01 ... 02 ... 03 ...`) duplicating top-bar arrows and in-slide `◀ ▶` navigation.
2. **Session `.md` Leaks in Artifacts**: `studioArtifactDirs` scans `~/.forge-ade` root directly, causing session UUID `.md` files and `board_instructions.md` to appear in the Artifacts panel.
3. **Dedicated `~/.forge-ade/artifacts` & Studio Skills/Tools**: Studio Mode should store all generated slides, motion, 3D, images, and videos inside `~/.forge-ade/artifacts/` and instruct Studio skills/tools to always target `~/.forge-ade/artifacts/`.
4. **`@` Mentioning Artifacts in Studio Mode**: Studio Agent sessions should be able to `@` mention files inside `~/.forge-ade/artifacts/` (e.g. `@.../slides-pitch.html`).

## Changes
- Remove `slides-thumbnails-strip` footer navigation from `studio_view.go`.
- Move Studio target/output directories to `~/.forge-ade/artifacts/{slides,motion,3d,images,videos}`, remove `~/.forge-ade` root from `studioArtifactDirs`, and filter out UUID `.md` session files.
- Update `decorateStudioPrompt` instructions to reference `~/.forge-ade/artifacts/`.
- Include `studioScanArtifactFiles` results in `mentionMatches` (`composer_menu.go`) when `a.Mode == ModeStudio`.

## Verification
- `go build ./... && go vet ./...`
- `go test ./app/native/pkg/ui`
- `go build -o build/forge-ade ./app/native/cmd/forge-ade`
