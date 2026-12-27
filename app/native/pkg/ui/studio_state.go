package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo/ui"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

// StudioPaintTool identifies the active tool in the Paint floating micro dock.
type StudioPaintTool string

const (
	PaintToolBrush      StudioPaintTool = "brush"      // B
	PaintToolAirbrush   StudioPaintTool = "airbrush"   // A
	PaintToolEraser     StudioPaintTool = "eraser"     // E
	PaintToolFill       StudioPaintTool = "fill"       // G
	PaintToolEyedropper StudioPaintTool = "eyedropper" // I
	PaintToolLasso      StudioPaintTool = "lasso"      // L
)

// StudioState holds all UI state for ForgeADE Studio v2 (CR-FORGE-STUDIO-2026-03).
type StudioState struct {
	Store            *corestudio.StudioStore
	SubMode          corestudio.StudioSubMode // "canvas" | "paint" | "vault"
	ActiveArtifactID string

	// Canvas controls
	CanvasViewMode  string // "preview" | "split" | "code"
	AspectRatio     string // "responsive" | "16:9" | "9:16" | "1:1"
	ShowDarkMat     bool
	ShowWireframe   bool
	ShowInspector   bool
	ShowFilmstrip   bool
	CameraPreset    string
	CanvasFPS       int
	SlideIndex      int
	SlideCount      int
	MotionPlaying   bool
	MotionTimeSec   float64
	MotionDuration  float64
	MotionLoop      bool
	PinModeActive   bool
	Pins            []corestudio.CanvasPinNote
	SelectedParam   map[string]any
	DraftParams     []corestudio.StudioParamDef
	ParamsDirty     bool
	CodeEditorText  string
	CodeReloadAt    time.Time
	TargetLayerName string
	PresentMode     bool

	// Paint controls
	ActiveTool            StudioPaintTool
	BrushSize             float64
	BrushOpacity          float64
	BrushFlow             float64
	BrushPressure         float64
	PaintColorHex         string
	RecentSwatches        []string
	ShowColorPopover      bool
	PaintZoom             float64
	PaintPanX             float32
	PaintPanY             float32
	ShowLayersPanel       bool
	ShowBrushDynamics     bool
	ShowLayerMenuID       string
	PaintCompareBefore    bool
	PaintUndoStackNote    string
	LoadedPaintArtifactID string
	LoadedPaintVersion    int
	isDrawingStroke       bool
	lastDrawX             float64
	lastDrawY             float64

	// Vault controls
	VaultFilterKind corestudio.ArtifactKind // "" = All
	VaultStarred    bool
	VaultQuery      string
	VaultViewMode   string // "grid" | "list"
	VaultSort       string // "newest" | "name" | "size"
	VaultSelectedID string
	VaultPreviewVer int
	VaultTagInput   string
	VaultTitleDraft string
	VaultEditingID  string

	// Export modal & cross-mode actions
	ShowExportModal  bool
	ExportBusy       bool
	ExportStatusMsg  string
	ExportToRepoDir  string
	ShowRepoExport   bool
	ShowNewArtifact  bool
	NewArtifactTitle string
	NewArtifactKind  corestudio.ArtifactKind

	// AI Co-Creator micro UI state
	ShowTokenPopoverID string
	SnapshotDiffVer    int

	// Cached decoded thumbnails (bounded LRU-style map)
	thumbMu      sync.Mutex
	thumbCache   map[string]cachedStudioThumb
	thumbPending map[string]bool
	thumbFailed  map[string]bool
	thumbSem     chan struct{}

	// Cached Paint layer thumbnails (invalidated on canvas.GetVersion() change)
	paintLayerThumbVer   uint64
	paintLayerThumbCache map[string]ui.ImageSource

	// Cached export capabilities (probed once, never per frame)
	exportCapsOnce sync.Once
	exportCaps     corestudio.ExportCapabilities

	// Cached code viewer content (mtime-based, never os.ReadFile every frame)
	codeCachePath      string
	codeCacheModTime   time.Time
	codeCacheSize      int64
	codeCacheText      string
	codeCacheTruncated bool
	codeCacheErr       string
}

type cachedStudioThumb struct {
	modTime       time.Time
	statCheckedAt time.Time
	src           ui.ImageSource
	missing       bool
}

const (
	maxStudioThumbCache = 64
	studioThumbStatTTL  = 2 * time.Second
)

// newStudioState initializes Studio v2 state backed by ~/.forge-ade/studio/
// and runs non-destructive legacy migration from ~/.forge-ade/artifacts/.
func newStudioState() *StudioState {
	home, _ := os.UserHomeDir()
	root := filepath.Join(home, ".forge-ade", "studio")
	legacy := filepath.Join(home, ".forge-ade", "artifacts")
	return newStudioStateAt(root, legacy)
}

func newStudioStateAt(storeRoot, legacyArtifactsDir string) *StudioState {
	store := corestudio.NewStudioStore(storeRoot)
	_ = store.Init(legacyArtifactsDir)

	st := &StudioState{
		Store:           store,
		SubMode:         corestudio.SubModeCanvas,
		CanvasViewMode:  "preview",
		AspectRatio:     "responsive",
		ShowDarkMat:     true,
		ShowInspector:   false,
		ShowFilmstrip:   true,
		CameraPreset:    "Camera 1",
		CanvasFPS:       60,
		MotionDuration:  15,
		MotionLoop:      true,
		ActiveTool:      PaintToolBrush,
		BrushSize:       18,
		BrushOpacity:    0.92,
		BrushFlow:       0.85,
		BrushPressure:   1.0,
		PaintColorHex:   "#38BDF8",
		RecentSwatches:  []string{"#38BDF8", "#F8FAFC", "#0F172A", "#F43F5E", "#F59E0B", "#22C55E", "#A78BFA", "#FB923C"},
		PaintZoom:       1.0,
		ShowLayersPanel: true,
		VaultViewMode:   "grid",
		VaultSort:       "newest",
		NewArtifactKind: corestudio.Kind3D,
		ExportToRepoDir: "web/public/demos",
		thumbCache:      map[string]cachedStudioThumb{},
		thumbPending:    map[string]bool{},
		thumbFailed:     map[string]bool{},
		thumbSem:        make(chan struct{}, 2),
	}

	entries := store.List("", false, "")
	if len(entries) > 0 {
		st.ActiveArtifactID = entries[0].ID
		st.VaultSelectedID = entries[0].ID
	}
	return st
}

func (a *AppUI) studioState() *StudioState {
	if a.StudioUI == nil {
		a.StudioUI = newStudioState()
	}
	return a.StudioUI
}

func (st *StudioState) activeManifest() *corestudio.ArtifactManifest {
	if st == nil || st.Store == nil || st.ActiveArtifactID == "" {
		return nil
	}
	m, err := st.Store.Get(st.ActiveArtifactID)
	if err != nil {
		return nil
	}
	return m
}

func (st *StudioState) openArtifact(id string) *corestudio.ArtifactManifest {
	if st == nil || st.Store == nil || id == "" {
		return nil
	}
	m, err := st.Store.Get(id)
	if err != nil {
		return nil
	}
	st.ActiveArtifactID = m.ID
	st.VaultSelectedID = m.ID
	st.VaultPreviewVer = m.ActiveVersion
	st.AspectRatio = m.AspectRatio
	if st.AspectRatio == "" {
		st.AspectRatio = "responsive"
	}
	st.DraftParams = append([]corestudio.StudioParamDef(nil), m.Params...)
	st.ParamsDirty = false
	st.Pins = nil
	if m.Kind == corestudio.KindPaint {
		st.SubMode = corestudio.SubModePaint
	} else {
		st.SubMode = corestudio.SubModeCanvas
	}
	return m
}

func (st *StudioState) getExportCapabilities() corestudio.ExportCapabilities {
	if st == nil {
		return corestudio.DetectExportCapabilities()
	}
	st.exportCapsOnce.Do(func() {
		st.exportCaps = corestudio.DetectExportCapabilities()
	})
	return st.exportCaps
}

func (st *StudioState) loadThumb(path string) ui.ImageSource {
	if st == nil || path == "" {
		return nil
	}
	now := time.Now()
	st.thumbMu.Lock()
	if cached, ok := st.thumbCache[path]; ok && now.Sub(cached.statCheckedAt) < studioThumbStatTTL {
		src := cached.src
		st.thumbMu.Unlock()
		return src
	}
	st.thumbMu.Unlock()

	fi, err := os.Stat(path)
	if err != nil || fi.Size() == 0 {
		st.thumbMu.Lock()
		if len(st.thumbCache) >= maxStudioThumbCache {
			clear(st.thumbCache)
		}
		st.thumbCache[path] = cachedStudioThumb{statCheckedAt: now, missing: true}
		st.thumbMu.Unlock()
		return nil
	}

	st.thumbMu.Lock()
	if cached, ok := st.thumbCache[path]; ok && !cached.missing && cached.modTime.Equal(fi.ModTime()) {
		cached.statCheckedAt = now
		st.thumbCache[path] = cached
		src := cached.src
		st.thumbMu.Unlock()
		return src
	}
	st.thumbMu.Unlock()

	raw, err := os.ReadFile(path)
	if err != nil {
		return nil
	}
	src, err := ui.DecodeBitmap(raw)
	if err != nil {
		return nil
	}
	st.thumbMu.Lock()
	if len(st.thumbCache) >= maxStudioThumbCache {
		clear(st.thumbCache)
	}
	st.thumbCache[path] = cachedStudioThumb{modTime: fi.ModTime(), statCheckedAt: now, src: src}
	st.thumbMu.Unlock()
	return src
}

func (st *StudioState) isThumbPending(id string) bool {
	if st == nil {
		return false
	}
	st.thumbMu.Lock()
	defer st.thumbMu.Unlock()
	return st.thumbPending[id]
}

// queueHTMLThumbnailCapture renders cover.png for an HTML artifact in the background
// (max 2 concurrent headless Chrome renders) and calls onDone when finished.
func (a *AppUI) queueHTMLThumbnailCapture(e corestudio.StudioIndexEntry, force bool) {
	if e.Kind == corestudio.KindPaint {
		return
	}
	st := a.studioState()
	if st == nil || st.Store == nil {
		return
	}
	if !force && e.CoverPath != "" && fileExists(e.CoverPath) {
		return
	}
	htmlPath := st.Store.EntryHTMLPath(e.ID)
	if !fileExists(htmlPath) {
		return
	}

	st.thumbMu.Lock()
	if st.thumbPending == nil {
		st.thumbPending = map[string]bool{}
	}
	if st.thumbFailed == nil {
		st.thumbFailed = map[string]bool{}
	}
	if st.thumbSem == nil {
		st.thumbSem = make(chan struct{}, 2)
	}
	if st.thumbPending[e.ID] || (!force && st.thumbFailed[e.ID]) {
		st.thumbMu.Unlock()
		return
	}
	st.thumbPending[e.ID] = true
	if force {
		delete(st.thumbFailed, e.ID)
	}
	st.thumbMu.Unlock()

	id, ver, srcHTML := e.ID, e.ActiveVersion, htmlPath
	a.goSafe("studio-thumb-capture", func() {
		st.thumbSem <- struct{}{}
		defer func() { <-st.thumbSem }()

		pngBytes, err := corestudio.CaptureHTMLThumbnail(a.lifecycleContext(), srcHTML, 640, 360)
		st.thumbMu.Lock()
		delete(st.thumbPending, id)
		if err != nil {
			st.thumbFailed[id] = true
		} else {
			// Drop any cached image for this artifact's cover so UI reloads the fresh PNG.
			delete(st.thumbCache, st.Store.CoverPath(id))
		}
		st.thumbMu.Unlock()

		if err == nil && len(pngBytes) > 0 {
			_ = st.Store.UpdateCoverPNG(id, ver, pngBytes)
		}
		a.runOnUI(func() {
			a.invalidateUI()
		})
	})
}

// studioTargetBadgeLabel returns the active creative target pill text for the composer.
func (a *AppUI) studioTargetBadgeLabel() string {
	st := a.studioState()
	if st.SubMode == corestudio.SubModePaint {
		if canvas := a.activePaintCanvas(); canvas != nil {
			for _, l := range canvas.ListLayers() {
				if l.Active {
					name := strings.TrimSpace(l.Name)
					if strings.HasPrefix(strings.ToLower(name), "layer ") {
						return "Target: " + name
					}
					return "Target: Layer " + name
				}
			}
		}
		if st.TargetLayerName != "" {
			name := strings.TrimSpace(st.TargetLayerName)
			if strings.HasPrefix(strings.ToLower(name), "layer ") {
				return "Target: " + name
			}
			return "Target: Layer " + name
		}
		return "Target: Active Layer"
	}
	if m := st.activeManifest(); m != nil {
		return "Target: " + m.Title
	}
	return "Target: Active Canvas"
}

// formatStudioPinTokens formats spatial pin notes for injection into agent prompts.
func formatStudioPinTokens(pins []corestudio.CanvasPinNote) string {
	if len(pins) == 0 {
		return ""
	}
	out := ""
	for _, p := range pins {
		token := "@pin#" + itoaSimple(p.ID) + " (x:" + fmtFloat2(p.NormX) + ", y:" + fmtFloat2(p.NormY) + ")"
		if p.Comment != "" {
			token += " " + p.Comment
		}
		if out != "" {
			out += "\n"
		}
		out += token
	}
	return out
}

func itoaSimple(v int) string {
	if v == 0 {
		return "0"
	}
	neg := v < 0
	if neg {
		v = -v
	}
	var buf [12]byte
	i := len(buf)
	for v > 0 {
		i--
		buf[i] = byte('0' + v%10)
		v /= 10
	}
	if neg {
		i--
		buf[i] = '-'
	}
	return string(buf[i:])
}

func fmtFloat2(v float64) string {
	if v < 0 {
		v = 0
	}
	if v > 1 {
		v = 1
	}
	n := int(v*100 + 0.5)
	whole := n / 100
	frac := n % 100
	f1 := byte('0' + frac/10)
	f2 := byte('0' + frac%10)
	return itoaSimple(whole) + "." + string([]byte{f1, f2})
}

func colorToCSS(col ui.Color) string {
	if col.A == 255 {
		return fmt.Sprintf("#%02x%02x%02x", col.R, col.G, col.B)
	}
	return fmt.Sprintf("rgba(%d, %d, %d, %.3f)", col.R, col.G, col.B, float32(col.A)/255.0)
}
