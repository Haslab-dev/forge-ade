package ui

import (
	"bytes"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/paint"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

func (a *AppUI) activePaintCanvas() *paint.Canvas {
	if a.Engine != nil && a.Engine.PaintMgr != nil {
		return a.Engine.PaintMgr.Active()
	}
	return nil
}

func (a *AppUI) getPaintPreviewImage(canvas *paint.Canvas) ui.ImageSource {
	if canvas == nil {
		return nil
	}
	ver := canvas.GetVersion()
	if a.paintCachedImg != nil && a.paintCachedVersion == ver && a.paintCachedBg == a.paintTransparentBg {
		return a.paintCachedImg
	}

	var comp *image.NRGBA
	if a.paintTransparentBg {
		comp = compositeOverCheckerboard(canvas.Composite(), 16)
	} else {
		comp = canvas.CompositeWithBg(canvas.BgColor)
	}
	src := ui.NewBitmap(comp)
	if src == nil {
		return a.paintCachedImg
	}
	a.paintCachedImg = src
	a.paintCachedVersion = ver
	a.paintCachedBg = a.paintTransparentBg
	return src
}

func compositeOverCheckerboard(fg *image.NRGBA, cell int) *image.NRGBA {
	b := fg.Bounds()
	out := image.NewNRGBA(b)
	const (
		c1R, c1G, c1B = uint32(232), uint32(234), uint32(238)
		c2R, c2G, c2B = uint32(206), uint32(210), uint32(218)
	)
	if cell <= 0 {
		cell = 16
	}
	w := b.Dx()
	for y := b.Min.Y; y < b.Max.Y; y++ {
		rowSrc := fg.PixOffset(b.Min.X, y)
		rowDst := out.PixOffset(b.Min.X, y)
		yParity := (y / cell) & 1
		for i := 0; i < w; i++ {
			off := rowSrc + i*4
			outOff := rowDst + i*4
			sa := uint32(fg.Pix[off+3])
			if sa == 255 {
				out.Pix[outOff] = fg.Pix[off]
				out.Pix[outOff+1] = fg.Pix[off+1]
				out.Pix[outOff+2] = fg.Pix[off+2]
				out.Pix[outOff+3] = 255
				continue
			}
			bgR, bgG, bgB := c1R, c1G, c1B
			if (((b.Min.X + i) / cell) & 1) != yParity {
				bgR, bgG, bgB = c2R, c2G, c2B
			}
			if sa == 0 {
				out.Pix[outOff] = uint8(bgR)
				out.Pix[outOff+1] = uint8(bgG)
				out.Pix[outOff+2] = uint8(bgB)
				out.Pix[outOff+3] = 255
				continue
			}
			inv := 255 - sa
			out.Pix[outOff] = uint8((uint32(fg.Pix[off])*sa + bgR*inv + 127) / 255)
			out.Pix[outOff+1] = uint8((uint32(fg.Pix[off+1])*sa + bgG*inv + 127) / 255)
			out.Pix[outOff+2] = uint8((uint32(fg.Pix[off+2])*sa + bgB*inv + 127) / 255)
			out.Pix[outOff+3] = 255
		}
	}
	return out
}

// renderStudioPaintViewer renders the revamped CR-S07 / CR-S08 Paint Mode:
// - Zero bulky top text toolbar (all controls live in the 36px Studio Header)
// - Neutral studio mat backdrop
// - Floating translucent left Micro Tool Dock (B, A, E, G, I, L, Color Swatch)
// - Subtle bottom-center Canvas Info Pill (1024 × 1024 · 100% · v4)
// - Right 256px Live-Thumbnail Layers Panel + Brush Dynamics card
func (a *AppUI) renderStudioPaintViewer(c *ui.Context, tc theme.ThemeColors, project *corestudio.StudioProject) {
	st := a.studioState()
	a.syncActivePaintBundle()
	canvas := a.activePaintCanvas()
	active := st.activeManifest()

	matBg := tc.StudioMat
	if st.ShowDarkMat && !a.ThemeMgr.IsDark() {
		matBg = tc.StudioMatAlt
	}

	ui.Row(c.Key("studio-paint-root")).Grow(1).FillHeight().Children(func() {
		// Center Canvas Viewport
		ui.Box(c.Key("studio-paint-viewport")).Grow(1).FillHeight().Background(matBg).Clip().Children(func() {
			img := a.getPaintPreviewImage(canvas)
			ui.Box(c.Key("studio-paint-center")).Fill().Padding(24, 24, 48, 72).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				if img != nil {
					frame := ui.Box(c.Key("studio-paint-frame")).Fill().Radius(8).
						BorderWidth(1).BorderColor(tc.Border).Clip().
						AlignItems(ui.Center).Justify(ui.Center)
					if frame.Clicked() && canvas != nil {
						mx, my, ok := frame.PointerPosition()
						if ok {
							a.handlePaintCanvasClick(mx, my, canvas, frame.Bounds(), st)
						}
					}
					frame.Children(func() {
						ui.Image(c, img).Fit(ui.Contain).Fill()
					})
				} else {
					ui.Text(c, "Ask AI Co-Creator on the left to paint or start drawing with Brush (B).").
						FontSize(12).TextColor(tc.TextMuted)
				}
			})

			// Floating Vertical Micro Tool Dock
			a.renderStudioPaintDock(c, tc)

			// Bottom-center non-intrusive Canvas Info Pill
			dim := "1024 × 1024"
			if canvas != nil {
				dim = fmt.Sprintf("%d × %d", canvas.Width, canvas.Height)
			}
			ver := "v1"
			if active != nil && active.Kind == corestudio.KindPaint {
				ver = fmt.Sprintf("v%d", active.ActiveVersion)
			}
			ui.Row(c.Key("studio-paint-info-anchor")).Absolute().Left(0).Right(0).Bottom(12).
				Justify(ui.Center).Children(func() {
				ui.Row(c.Key("studio-paint-info-pill")).Height(24).Padding(0, 12).Radius(999).
					Background(tc.HudBg).BorderWidth(1).BorderColor(tc.BorderSubtle).AlignItems(ui.Center).Children(func() {
					ui.Text(c, fmt.Sprintf("%s · %d%% · %s", dim, int(st.PaintZoom*100+0.5), ver)).
						FontSize(10).FontWeight(600).TextColor(tc.TextMuted)
				})
			})
		})

		// Right 256px Live-Thumbnail Layers Panel + Brush Dynamics
		a.renderStudioPaintLayersPanel(c, tc, canvas)
	})
	_ = project
}

func (a *AppUI) handlePaintCanvasClick(mx, my float32, canvas *paint.Canvas, bounds ui.Rect, st *StudioState) {
	if bounds.W <= 0 || bounds.H <= 0 {
		return
	}
	cx := int(float64(mx-bounds.X) / float64(bounds.W) * float64(canvas.Width))
	cy := int(float64(my-bounds.Y) / float64(bounds.H) * float64(canvas.Height))
	if cx < 0 || cx >= canvas.Width || cy < 0 || cy >= canvas.Height {
		return
	}

	col, err := paint.ParseHexColor(st.PaintColorHex)
	if err != nil {
		col = color.NRGBA{R: 56, G: 189, B: 248, A: 255}
	}

	switch st.ActiveTool {
	case PaintToolEyedropper:
		comp := canvas.Composite()
		px := comp.NRGBAAt(cx, cy)
		st.PaintColorHex = fmt.Sprintf("#%02X%02X%02X", px.R, px.G, px.B)
		recordRecentSwatch(st, st.PaintColorHex)
	case PaintToolFill:
		if err := canvas.FloodFill(cx, cy, col, 24); err != nil {
			a.queueToast(ui.Toast{Title: "Layer locked", Description: err.Error(), Type: "error"})
		}
	case PaintToolEraser:
		_ = canvas.DrawStroke(paint.StrokeOpts{
			Brush:   paint.BrushEraser,
			Size:    st.BrushSize,
			Opacity: st.BrushOpacity,
		}, []paint.Point{{X: float64(cx), Y: float64(cy)}, {X: float64(cx + 1), Y: float64(cy + 1)}})
	case PaintToolAirbrush:
		_ = canvas.DrawStroke(paint.StrokeOpts{
			Brush:   paint.BrushAirbrush,
			Size:    st.BrushSize,
			Color:   col,
			Opacity: st.BrushOpacity,
		}, []paint.Point{{X: float64(cx), Y: float64(cy)}, {X: float64(cx + 1), Y: float64(cy + 1)}})
	default: // Brush
		_ = canvas.DrawStroke(paint.StrokeOpts{
			Brush:   paint.BrushInk,
			Size:    st.BrushSize,
			Color:   col,
			Opacity: st.BrushOpacity,
		}, []paint.Point{{X: float64(cx), Y: float64(cy)}, {X: float64(cx + 1), Y: float64(cy + 1)}})
	}
}

func (a *AppUI) studioExportPaintFile(canvas *paint.Canvas, project *corestudio.StudioProject, format string) {
	if canvas == nil {
		return
	}
	home, _ := os.UserHomeDir()
	ext := ".png"
	title := "Export Paint Canvas as PNG"
	btn := "Export PNG"
	if format == "jpeg" {
		ext = ".jpg"
		title = "Export Paint Canvas as JPEG"
		btn = "Export JPEG"
	}
	stem := studioSafeStem(project, "artwork")
	defaultPath := filepath.Join(home, "Downloads", stem+ext)
	destPath, err := mygo.Dialog.Save(mygo.SaveDialogOptions{
		Parent:      a.Window,
		Title:       title,
		DefaultPath: defaultPath,
		ButtonLabel: btn,
	})
	if err != nil || destPath == "" {
		return
	}
	lower := strings.ToLower(destPath)
	if format == "jpeg" {
		if !strings.HasSuffix(lower, ".jpg") && !strings.HasSuffix(lower, ".jpeg") {
			destPath += ".jpg"
		}
		err = canvas.ExportJPEG(destPath, 92, color.NRGBA{R: 255, G: 255, B: 255, A: 255})
	} else {
		if !strings.HasSuffix(lower, ".png") {
			destPath += ".png"
		}
		err = canvas.ExportPNG(destPath)
	}
	if err != nil {
		a.runOnUI(func() {
			a.queueToast(ui.Toast{Title: "Export Failed", Description: err.Error(), Type: "error"})
			a.invalidateUI()
		})
		return
	}
	mygo.Shell.ShowItemInFolder(destPath)
	a.runOnUI(func() {
		a.queueToast(ui.Toast{Title: "Exported " + strings.ToUpper(format), Description: filepath.Base(destPath), Type: "success"})
		a.invalidateUI()
	})
}

// syncActivePaintBundle hydrates the PaintMgr canvas with the real layer PNGs
// (or cover.png fallback) whenever the active Studio v2 Paint artifact or version changes.
func (a *AppUI) syncActivePaintBundle() {
	st := a.studioState()
	if st == nil || st.Store == nil || a.Engine == nil || a.Engine.PaintMgr == nil {
		return
	}
	active := st.activeManifest()
	if active == nil || active.Kind != corestudio.KindPaint {
		return
	}
	if st.LoadedPaintArtifactID == active.ID && st.LoadedPaintVersion == active.ActiveVersion {
		return
	}

	canvas := a.Engine.PaintMgr.Active()
	if canvas == nil {
		return
	}
	artDir := st.Store.ArtifactDir(active.ID)
	var loaded []*paint.Layer
	docW, docH := 0, 0

	for _, meta := range active.Layers {
		if meta.File == "" {
			continue
		}
		raw, err := os.ReadFile(filepath.Join(artDir, filepath.FromSlash(meta.File)))
		if err != nil || len(raw) == 0 {
			continue
		}
		img, err := paint.DecodeNRGBA(raw)
		if err != nil {
			continue
		}
		if img.Bounds().Dx() > docW {
			docW = img.Bounds().Dx()
		}
		if img.Bounds().Dy() > docH {
			docH = img.Bounds().Dy()
		}
		bm := paint.BlendMode(strings.ToLower(meta.BlendMode))
		if bm == "" {
			bm = paint.BlendNormal
		}
		op := meta.Opacity
		if op <= 0 || op > 1 {
			op = 1.0
		}
		loaded = append(loaded, &paint.Layer{
			ID:          meta.ID,
			Name:        meta.Name,
			Visible:     meta.Visible,
			Locked:      meta.Locked,
			Opacity:     op,
			BlendMode:   bm,
			ClipToBelow: meta.Clipped,
			Image:       img,
		})
	}

	// Fallback to cover.png if layers array was empty or missing files.
	if len(loaded) == 0 {
		if raw, err := os.ReadFile(st.Store.CoverPath(active.ID)); err == nil && len(raw) > 0 {
			if img, err := paint.DecodeNRGBA(raw); err == nil {
				docW, docH = img.Bounds().Dx(), img.Bounds().Dy()
				loaded = append(loaded, &paint.Layer{
					ID:        "layer-1",
					Name:      "Layer 1",
					Visible:   true,
					Opacity:   1.0,
					BlendMode: paint.BlendNormal,
					Image:     img,
				})
			}
		}
	}

	if len(loaded) == 0 {
		st.LoadedPaintArtifactID = active.ID
		st.LoadedPaintVersion = active.ActiveVersion
		return
	}

	// Ensure every layer matches canvas dimensions using row-safe copy (never flat Pix copy).
	if docW <= 0 {
		docW = active.Width
	}
	if docH <= 0 {
		docH = active.Height
	}
	if docW <= 0 {
		docW = 1024
	}
	if docH <= 0 {
		docH = 1024
	}
	for _, l := range loaded {
		sw, sh := l.Image.Bounds().Dx(), l.Image.Bounds().Dy()
		if sw != docW || sh != docH {
			resized := image.NewNRGBA(image.Rect(0, 0, docW, docH))
			copyH := min(sh, docH)
			copyBytes := min(sw, docW) * 4
			for y := 0; y < copyH; y++ {
				copy(resized.Pix[y*resized.Stride:y*resized.Stride+copyBytes], l.Image.Pix[y*l.Image.Stride:y*l.Image.Stride+copyBytes])
			}
			l.Image = resized
		}
	}

	canvas.ResetWithLayers(docW, docH, color.NRGBA{R: 255, G: 255, B: 255, A: 255}, loaded)
	st.LoadedPaintArtifactID = active.ID
	st.LoadedPaintVersion = active.ActiveVersion
	st.TargetLayerName = loaded[len(loaded)-1].Name
	a.paintCachedVersion = 0
	a.paintCachedImg = nil
}

// saveActivePaintBundle persists all Paint layers + flattened cover thumbnail
// as a new immutable version v(N+1) in the Studio v2 store.
func (a *AppUI) saveActivePaintBundle(label string) error {
	st := a.studioState()
	active := st.activeManifest()
	canvas := a.activePaintCanvas()
	if st == nil || st.Store == nil || active == nil || active.Kind != corestudio.KindPaint || canvas == nil {
		return nil
	}
	infos := canvas.ListLayers()
	metas := make([]corestudio.PaintLayerMeta, 0, len(infos))
	pngs := make(map[string][]byte, len(infos))
	for _, li := range infos {
		data, err := canvas.EncodeLayerPNG(li.ID)
		if err != nil {
			continue
		}
		pngs[li.ID] = data
		metas = append(metas, corestudio.PaintLayerMeta{
			ID:        li.ID,
			Name:      li.Name,
			BlendMode: string(li.BlendMode),
			Opacity:   li.Opacity,
			Visible:   li.Visible,
			Locked:    li.Locked,
			Clipped:   li.ClipToBelow,
		})
	}
	var coverBuf bytes.Buffer
	_ = png.Encode(&coverBuf, canvas.CompositeWithBg(canvas.BgColor))
	v, err := st.Store.CreateVersion(active.ID, label, "Saved from Paint Mode (⌘S)", "", nil, nil, coverBuf.Bytes(), metas, pngs)
	if err != nil {
		return err
	}
	st.LoadedPaintArtifactID = active.ID
	st.LoadedPaintVersion = v.Number
	return nil
}
