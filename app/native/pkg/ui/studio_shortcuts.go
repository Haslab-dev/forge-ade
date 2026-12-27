package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

// handleStudioShortcuts processes the CR-S11 Studio Keyboard Shortcut Matrix.
func (a *AppUI) handleStudioShortcuts(c *ui.Context) {
	if a.Mode != ModeStudio {
		return
	}
	st := a.studioState()

	// ⌥1 / ⌥2 / ⌥3 — switch between Canvas / Paint / Vault
	if c.Shortcut(ui.Alt, ui.Key1) {
		a.setStudioSubMode(corestudio.SubModeCanvas)
	}
	if c.Shortcut(ui.Alt, ui.Key2) {
		a.setStudioSubMode(corestudio.SubModePaint)
	}
	if c.Shortcut(ui.Alt, ui.Key3) {
		a.setStudioSubMode(corestudio.SubModeVault)
	}

	// ⌘B — collapse/expand AI Co-Creator (Zen Stage)
	if c.Shortcut(ui.Cmd, ui.KeyB) || c.Shortcut(ui.Ctrl, ui.KeyB) {
		a.StudioChatCollapsed = !a.StudioChatCollapsed
	}

	// ⌘\ — collapse/expand right Inspector / Layers panel
	if c.Shortcut(ui.Cmd, ui.KeyBackslash) || c.Shortcut(ui.Ctrl, ui.KeyBackslash) {
		if st.SubMode == corestudio.SubModePaint {
			st.ShowLayersPanel = !st.ShowLayersPanel
		} else if st.SubMode == corestudio.SubModeCanvas {
			st.ShowInspector = !st.ShowInspector
		}
	}

	// ⌘E — open contextual Export modal
	if c.Shortcut(ui.Cmd, ui.KeyE) || c.Shortcut(ui.Ctrl, ui.KeyE) {
		st.ShowExportModal = !st.ShowExportModal
		st.ExportStatusMsg = ""
	}

	// ⌘S — save snapshot version v(N+1) (including full Paint layers & cover thumbnail)
	if c.Shortcut(ui.Cmd, ui.KeyS) || c.Shortcut(ui.Ctrl, ui.KeyS) {
		if m := st.activeManifest(); m != nil && st.Store != nil {
			if m.Kind == corestudio.KindPaint {
				next := m.ActiveVersion + 1
				if err := a.saveActivePaintBundle(fmt.Sprintf("Paint Snapshot v%d", next)); err == nil {
					a.queueToast(ui.Toast{Title: fmt.Sprintf("Saved Paint v%d", next), Type: "success"})
				}
			} else {
				next := m.ActiveVersion + 1
				if _, err := st.Store.CreateVersion(m.ID, fmt.Sprintf("Snapshot v%d", next), "Manual save (⌘S)", "", nil, st.DraftParams, nil, nil, nil); err == nil {
					a.queueHTMLThumbnailCapture(corestudio.StudioIndexEntry{
						ID:            m.ID,
						Kind:          m.Kind,
						ActiveVersion: next,
						CoverPath:     st.Store.CoverPath(m.ID),
					}, true)
					a.queueToast(ui.Toast{Title: fmt.Sprintf("Saved snapshot v%d", next), Type: "success"})
				}
			}
		}
	}

	// Canvas-specific shortcuts
	if st.SubMode == corestudio.SubModeCanvas {
		if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyF) || c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyF) {
			st.ShowFilmstrip = !st.ShowFilmstrip
		}
		if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyP) || c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyP) {
			st.PresentMode = !st.PresentMode
			a.StudioChatCollapsed = st.PresentMode
		}
		return
	}

	// Paint-specific shortcuts (ignore single-key tools when a text input is focused)
	if st.SubMode == corestudio.SubModePaint {
		if c.Shortcut(ui.Cmd, ui.Key0) || c.Shortcut(ui.Ctrl, ui.Key0) {
			st.PaintZoom = 1.0
			st.PaintPanX, st.PaintPanY = 0, 0
		}
		if c.Shortcut(ui.Cmd|ui.Shift, ui.KeyZ) || c.Shortcut(ui.Ctrl|ui.Shift, ui.KeyZ) {
			if canvas := a.activePaintCanvas(); canvas != nil {
				canvas.Redo()
			}
		} else if c.Shortcut(ui.Cmd, ui.KeyZ) || c.Shortcut(ui.Ctrl, ui.KeyZ) {
			if canvas := a.activePaintCanvas(); canvas != nil {
				canvas.Undo()
			}
		}
		if c.FocusTakesText() {
			return
		}
		if c.Shortcut(0, ui.KeyB) {
			st.ActiveTool = PaintToolBrush
		}
		if c.Shortcut(0, ui.KeyA) {
			st.ActiveTool = PaintToolAirbrush
		}
		if c.Shortcut(0, ui.KeyE) {
			st.ActiveTool = PaintToolEraser
		}
		if c.Shortcut(0, ui.KeyG) {
			st.ActiveTool = PaintToolFill
		}
		if c.Shortcut(0, ui.KeyI) {
			st.ActiveTool = PaintToolEyedropper
		}
		if c.Shortcut(0, ui.KeyL) {
			st.ActiveTool = PaintToolLasso
		}
		if c.Shortcut(0, ui.KeyMinus) {
			st.BrushSize = max(1, st.BrushSize-4)
		}
		if c.Shortcut(0, ui.KeyEqual) {
			st.BrushSize = min(256, st.BrushSize+4)
		}
	}
}
