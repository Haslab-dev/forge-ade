package ui

import (
	"context"
	"fmt"
	"log"
	"math"
	"os"
	"path/filepath"
	"regexp"
	"strconv"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	nativestudio "github.com/hasdev/forge-ade/app/native/pkg/studio"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

// renderStudioSurface is the top-level native UI surface for Studio Mode v2
// (CR-FORGE-STUDIO-2026-03): single 36px flush-top header + 3 surfaces:
// Canvas | Paint | Vault. Legacy Image & Video Generators have been removed.
func (a *AppUI) renderStudioSurface(c *ui.Context) {
	tc := a.ThemeMgr.Colors()

	if a.Studio == nil {
		ws := ""
		if a.Workspace != nil {
			ws = a.Workspace.RootDir
		}
		a.initStudioManager(ws)
	}
	st := a.studioState()
	project := a.Studio.ActiveProject()

	ui.Box(c.Key("studio-v2-root")).Grow(1).FillHeight().Background(tc.Canvas).Children(func() {
		ui.Column(c).Fill().Children(func() {
			// Single unified 36px flush-top Studio header (CR-S01 / CR-S02)
			a.renderStudioHeader(c, tc)

			// Body adapts cleanly per sub-mode:
			// - Vault: full gallery canvas (zero left AI chat sidebar)
			// - Canvas / Paint: collapsible AI Co-Creator left panel + active creative surface
			if st.SubMode == corestudio.SubModeVault {
				a.closeStudioWebView()
				a.renderStudioVaultSurface(c, tc)
				return
			}

			minChatW, maxChatW := a.studioChatBounds(c)
			if a.StudioLeftChatWidth <= 0 {
				a.StudioLeftChatWidth = 300
			}
			a.StudioLeftChatWidth = min(max(a.StudioLeftChatWidth, minChatW), maxChatW)

			ui.Row(c.Key("studio-v2-body")).Grow(1).FillWidth().MinHeight(0).AlignItems(ui.Stretch).Children(func() {
				if !a.StudioChatCollapsed {
					a.renderStudioChatPanel(c, tc, a.StudioLeftChatWidth)
					RightResizeHandle(c, &a.StudioLeftChatWidth, minChatW, maxChatW, 300)
				} else {
					ui.Column(c.Key("studio-chat-reopen")).Width(36).FillHeight().Padding(8, 0).Gap(8).
						Background(tc.PaneSubtle).BorderWidth(0, 1, 0, 0).BorderColor(tc.BorderSubtle).
						AlignItems(ui.Center).Children(func() {
						expandBtn := IconButton(c, tc, icons.TablerChevronRight, 14)
						expandBtn.Tooltip("Show AI Co-Creator (⌘B)")
						if expandBtn.Clicked() {
							a.StudioChatCollapsed = false
						}
					})
				}

				if st.SubMode == corestudio.SubModePaint {
					a.closeStudioWebView()
					a.renderStudioPaintViewer(c, tc, project)
				} else {
					a.renderStudioCanvasSurface(c, tc, project)
				}
			})
		})

		// Overlay modals (contextual Export & New Artifact)
		a.renderStudioExportModal(c, tc)
		a.renderStudioNewArtifactModal(c, tc)
	})
}

// studioEnsureCanvasProject selects the first active canvas project (slides, motion, 3d, pdf, pptx)
// or seeds a canvas project if none exist.
func (a *AppUI) studioEnsureCanvasProject() {
	if a.Studio == nil {
		return
	}
	for _, p := range a.Studio.Projects() {
		if p.Type != corestudio.ArtifactTypeImage && p.Type != corestudio.ArtifactTypeVideo && p.Type != corestudio.ArtifactTypePaint {
			a.Studio.SelectProject(p.ID)
			return
		}
	}
	a.studioEnsureProjectForType(corestudio.ArtifactTypeSlides)
}

// studioEnsureProjectForType selects the first project of the given type or
// creates a seeded one; shared by the header domain tabs and the empty state.
func (a *AppUI) studioEnsureProjectForType(artType corestudio.ArtifactType) {
	if a.Studio == nil {
		return
	}
	for _, p := range a.Studio.Projects() {
		if p.Type == artType {
			a.Studio.SelectProject(p.ID)
			return
		}
	}
	switch artType {
	case corestudio.ArtifactTypeSlides:
		a.Studio.CreateProject("Presentation Deck", "16:9 Presentation", artType)
	case corestudio.ArtifactTypeMotion:
		a.Studio.CreateProject("Motion Composition", "Kinetic Motion with TTS", artType)
	case corestudio.ArtifactTypeCodeJS:
		a.Studio.CreateProject("3D Torus Knot", "Three.js Realtime Sandbox", artType)
	case corestudio.ArtifactTypePaint:
		a.Studio.CreateProject("Paint Studio", "Layered AI Illustration Canvas", artType)
	}
}

// clearStudioSpace resets the active Studio session and creates a fresh blank
// canvas/paint project of the current domain type.
func (a *AppUI) clearStudioSpace(c *ui.Context) {
	if a.Agent != nil {
		a.Agent.CancelStreaming()
		a.Agent.SelectSession("")
		a.Agent.InputText = ""
	}
	a.StudioActiveSessionID = ""
	a.StudioPromptInput = ""
	a.StudioPreviewPath = ""
	a.StudioSelectedSlideIdx = 0
	a.StudioTimelineTime = 0
	a.StudioTimelinePlaying = false
	a.StudioViewMode = "canvas"
	a.closeStudioWebView()

	if canvas := a.activePaintCanvas(); canvas != nil {
		_ = canvas.ClearLayer("")
		a.paintCachedVersion = 0
		a.paintCachedImg = nil
	}

	if a.Studio != nil {
		artType := corestudio.ArtifactTypeSlides
		if p := a.Studio.ActiveProject(); p != nil && p.Type != "" {
			artType = p.Type
		}
		title := "Blank Studio"
		switch artType {
		case corestudio.ArtifactTypePaint:
			title = "Blank Paint Canvas"
		case corestudio.ArtifactTypeSlides:
			title = "Blank Presentation"
		case corestudio.ArtifactTypeMotion:
			title = "Blank Motion"
		case corestudio.ArtifactTypeCodeJS:
			title = "Blank 3D Scene"
		case corestudio.ArtifactTypeImage:
			title = "Blank Image Workflow"
		case corestudio.ArtifactTypeVideo:
			title = "Blank Video Workflow"
		}
		if proj := a.Studio.CreateProject(title, "Clean blank studio space", artType); proj != nil {
			a.Studio.SelectProject(proj.ID)
		}
	}

	if c != nil {
		c.AddToast(ui.Toast{
			Title:       "Studio Space Cleared",
			Description: "Started a fresh blank canvas and reset the Studio session.",
			Type:        "info",
		})
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// studioChatBounds returns the window-aware min/max for the left chat pane so
// the viewer pane always keeps at least ~45% of the window (drawer clamp idiom).
func (a *AppUI) studioChatBounds(c *ui.Context) (float32, float32) {
	winW, _ := c.Size()
	availableW := winW
	if a.ShowLeftSidebar {
		availableW -= a.LeftSidebarWidth
	}
	if a.ShowRightDrawer {
		availableW -= a.RightDrawerWidth
	}
	minW, maxW := float32(280), float32(460)
	if a.StudioUI != nil && (a.StudioUI.CanvasViewMode == "split" || a.StudioUI.ShowInspector) {
		maxW = 360
	}
	if availableW > 0 && availableW*0.42 < maxW {
		maxW = max(minW, availableW*0.42)
	}
	return minW, maxW
}

// renderStudioEmptyState renders the viewer pane's landing state with
// quick-create chips for each creative domain.
func renderStudioEmptyState(c *ui.Context, tc theme.ThemeColors, a *AppUI) {
	ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Gap(16).Padding(24).Children(func() {
		ui.Column(c).Size(64, 64).Radius(16).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).
			AlignItems(ui.Center).Justify(ui.Center).Children(func() {
			ui.Icon(c, icons.TablerSparkles).Width(28).Height(28).TextColor(tc.Accent)
		})

		ui.Column(c).AlignItems(ui.Center).Gap(6).Children(func() {
			ui.Text(c, "No Active Project").FontSize(15).FontWeight(600).TextColor(tc.Text)
			ui.Text(c, "Start a generative canvas — the Studio Agent pairs with it automatically.").
				FontSize(12).TextColor(tc.TextMuted)
		})

		ui.Row(c).Wrap().Justify(ui.Center).MaxWidth(560).Gap(8).Children(func() {
			quick := func(key, label string, artType corestudio.ArtifactType, icon *ui.SVG) {
				btn := ui.Row(c.Key("empty-create-"+key)).Height(30).Padding(0, 12).Gap(6).Radius(6).
					Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
				btn.Children(func() {
					ui.Icon(c, icon).Width(13).Height(13).TextColor(tc.Accent)
					ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(tc.Text)
				})
				if btn.Hovered() {
					btn.Background(tc.ToolbarControlHover)
				}
				if btn.Clicked() {
					a.studioEnsureProjectForType(artType)
				}
			}
			quick("slides", "Slides", corestudio.ArtifactTypeSlides, icons.TablerPresentation)
			quick("motion", "Motion", corestudio.ArtifactTypeMotion, icons.TablerMovie)
			quick("3d", "3D Sandbox", corestudio.ArtifactTypeCodeJS, icons.TablerRotate)
			quick("paint", "Paint", corestudio.ArtifactTypePaint, icons.TablerBrush)
		})
	})
}

// renderStudioAgentHome renders the dedicated Studio Agent landing card when no messages exist yet.
func (a *AppUI) renderStudioAgentHome(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	as := a.Agent
	if as == nil {
		return
	}
	proj := a.Studio.ActiveProject()
	projTitle := "Studio Project"
	if proj != nil {
		projTitle = proj.Name
	}

	ui.Column(c).Grow(1).Fill().Padding(14, 16).Gap(12).Background(tc.Canvas).Children(func() {
		// Context Pairing Card
		ui.Column(c).Radius(8).Padding(12, 14).Gap(6).Background(tc.Surface).
			BorderWidth(1).BorderColor(tc.Border).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
				ui.Icon(c, icons.TablerSparkles).Width(14).Height(14).TextColor(tc.Accent)
				ui.Text(c, "Studio Agent: Pairing with "+projTitle).FontSize(12).FontWeight(700).TextColor(tc.Text)
			})
			ui.Text(c, "Direct commands given here update your slides, motion timelines, and 3D scenes live on the right pane.").
				FontSize(11).TextColor(tc.TextMuted).LineHeight(1.4)
		})

		// Quick Suggestion Chips
		ui.Row(c).Wrap().Gap(6).Children(func() {
			chip := func(label, prompt string) {
				btn := ui.Row(c.Key("studio-sugg-"+label)).Height(24).Padding(0, 8).Radius(12).
					Background(tc.ToolbarControl).BorderWidth(1).BorderColor(tc.ToolbarBorder).
					AlignItems(ui.Center).Cursor(ui.CursorPointer)
				btn.Children(func() {
					ui.Text(c, label).FontSize(10).FontWeight(500).TextColor(tc.Text)
				})
				if btn.Hovered() {
					btn.Background(tc.ToolbarControlHover)
				}
				if btn.Clicked() {
					as.InputText = prompt
					if as.Invalidate != nil {
						as.Invalidate()
					}
				}
			}

			if proj != nil && proj.Type == corestudio.ArtifactTypeSlides {
				chip("Landing Page HTML", "Create a modern responsive landing page in HTML with hero, features, and pricing")
				chip("+ Add Architecture Slide", "Create a new slide detailing system architecture and data flow")
				chip("Apply Swiss Minimalist", "Refactor slide typography to follow Swiss Minimalist tokens")
			} else if proj != nil && proj.Type == corestudio.ArtifactTypeMotion {
				chip("Kinetic Spring Headline", "Animate main title with spring bounce kinetics")
				chip("ElevenLabs Voice Sync", "Align speech timestamps to kinetic word highlights")
				chip("1080p 60fps Setup", "Configure 1080p 60fps canvas stage viewport")
			} else {
				chip("Torus Knot Mesh", "Render interactive 3D Torus Knot with metallic sheen")
				chip("Orbit Camera Controls", "Inject smooth damping orbit camera controls")
				chip("Catch & Heal Errors", "Audit Three.js scene for zero WebGL runtime errors")
			}
		})

		ui.Box(c).Grow(1)

		// Real multiline composer card
		a.renderComposerCard(c, tc, false)
	})
}

// StudioIntent represents the user's creative target intent detected from prompt.
type StudioIntent string

const (
	IntentSlides  StudioIntent = "slides"
	IntentMotion  StudioIntent = "motion"
	Intent3D      StudioIntent = "3d"
	IntentImage   StudioIntent = "image"
	IntentVideo   StudioIntent = "video"
	IntentGeneral StudioIntent = "general"
)

// detectStudioIntent parses natural language to automatically route to the right creative mode.
func detectStudioIntent(prompt string) StudioIntent {
	p := strings.ToLower(prompt)
	if strings.Contains(p, "motion") || strings.Contains(p, "kinetic") || strings.Contains(p, "animasi") ||
		strings.Contains(p, "remotion") || strings.Contains(p, "hyperframe") || strings.Contains(p, "elevenlabs") ||
		strings.Contains(p, "voice sync") || strings.Contains(p, "tts") || strings.Contains(p, "timeline") ||
		strings.Contains(p, "video text") {
		return IntentMotion
	}
	if strings.Contains(p, "threejs") || strings.Contains(p, "three.js") || strings.Contains(p, "webgl") ||
		strings.Contains(p, "orbit controls") || strings.Contains(p, "orbitcontrols") ||
		strings.Contains(p, "3d scene") || strings.Contains(p, "3d sandbox") || strings.Contains(p, "mesh") ||
		strings.Contains(p, "shader") || strings.Contains(p, "torus") || strings.Contains(p, "p5.js") ||
		strings.Contains(p, "pixijs") || strings.Contains(p, "r3f") {
		return Intent3D
	}
	if strings.Contains(p, "slide") || strings.Contains(p, "deck") || strings.Contains(p, "presentasi") ||
		strings.Contains(p, "presentation") || strings.Contains(p, "powerpoint") || strings.Contains(p, "keynote") ||
		strings.Contains(p, "pptx") || strings.Contains(p, "slidev") || strings.Contains(p, "pptxgenjs") {
		return IntentSlides
	}
	if strings.Contains(p, "generate image") || strings.Contains(p, "bikin gambar") || strings.Contains(p, "buat gambar") ||
		strings.Contains(p, "flux") || strings.Contains(p, "comfyui") || strings.Contains(p, "midjourney") ||
		strings.Contains(p, "text to image") {
		return IntentImage
	}
	if strings.Contains(p, "generate video") || strings.Contains(p, "bikin video") || strings.Contains(p, "buat video") ||
		strings.Contains(p, "veo") || strings.Contains(p, "kling") || strings.Contains(p, "runway") ||
		strings.Contains(p, "sora") || strings.Contains(p, "wan2") {
		return IntentVideo
	}
	return IntentGeneral
}

// detectPathFlavor determines the artifact flavor and corresponding studio project type.
func detectPathFlavor(path string) (string, corestudio.ArtifactType) {
	lower := strings.ToLower(path)
	ext := filepath.Ext(lower)
	if ext == ".pdf" {
		return "pdf", corestudio.ArtifactTypeSlides
	}
	if ext == ".pptx" {
		return "pptx", corestudio.ArtifactTypeSlides
	}
	if strings.Contains(lower, "motion") || ext == ".mp4" {
		return "motion", corestudio.ArtifactTypeMotion
	}
	if strings.Contains(lower, "3d") || strings.Contains(lower, "scene") || ext == ".js" || ext == ".ts" {
		return "3d", corestudio.ArtifactTypeCodeJS
	}
	if strings.Contains(lower, "slide") || strings.Contains(lower, "deck") || ext == ".md" {
		return "slides", corestudio.ArtifactTypeSlides
	}
	return "html", corestudio.ArtifactTypeSlides
}

// detectStudioFlavor checks the active artifact entry and project type to pick the right viewer mode.
func detectStudioFlavor(project *corestudio.StudioProject, data corestudio.ArtifactData) string {
	entry := strings.ToLower(data.EntryHTML)
	switch {
	case strings.HasSuffix(entry, ".pdf"):
		return "pdf"
	case strings.HasSuffix(entry, ".pptx"):
		return "pptx"
	case strings.Contains(entry, "motion") || strings.HasSuffix(entry, ".mp4"):
		return "motion"
	case strings.Contains(entry, "3d") || strings.Contains(entry, "scene") || strings.HasSuffix(entry, ".js"):
		return "3d"
	case strings.Contains(entry, "slide") || strings.Contains(entry, "deck"):
		return "slides"
	case strings.HasSuffix(entry, ".html") || strings.HasSuffix(entry, ".htm"):
		return "html"
	}
	if project != nil {
		switch project.Type {
		case corestudio.ArtifactTypeMotion:
			return "motion"
		case corestudio.ArtifactTypeCodeJS:
			return "3d"
		case corestudio.ArtifactTypeSlides:
			return "slides"
		}
	}
	return "slides"
}

func studioSafeStem(project *corestudio.StudioProject, assetPath string) string {
	name := ""
	if assetPath != "" {
		base := filepath.Base(assetPath)
		name = strings.TrimSuffix(base, filepath.Ext(base))
	}
	if name == "" && project != nil {
		name = strings.ToLower(strings.ReplaceAll(strings.TrimSpace(project.Name), " ", "-"))
	}
	if name == "" {
		name = "studio-canvas"
	}
	return name
}

// openStudioPreviewFile opens any local file in the Studio viewer for viewing
// only, without importing it into ~/.forge-ade artifacts or project history.
func (a *AppUI) openStudioPreviewFile(path string) {
	if path == "" {
		return
	}
	a.StudioPreviewPath = path
	a.studioWebviewReload = true
	if a.Mode != ModeStudio {
		a.setMode(ModeStudio)
	}
	a.studioEnsureCanvasProject()
	a.invalidateUI()
}

// closeStudioPreview exits viewer-only preview mode and returns to the active artifact.
func (a *AppUI) closeStudioPreview() {
	a.StudioPreviewPath = ""
	a.studioWebviewReload = true
	a.closeStudioWebView()
	a.invalidateUI()
}

// studioTimecode formats seconds as mm:ss.d for the timeline dock.
func studioTimecode(t float64) string {
	if t < 0 {
		t = 0
	}
	return fmt.Sprintf("%02d:%04.1f", int(t)/60, math.Mod(t, 60))
}

// ensureStudioAssetFile returns the HTML file the viewer should open for the
// project: an agent-authored page (EntryHTML) when present, otherwise the
// generated viewer template — regenerated whenever the active version or the
// generator changes, force-reloading the open WebView underneath.
func (a *AppUI) ensureStudioAssetFile(project *corestudio.StudioProject) string {
	if project == nil {
		return ""
	}
	activeVer := project.ActiveVersion()
	ver := 0
	var data corestudio.ArtifactData
	if activeVer != nil {
		data = activeVer.Data
		ver = activeVer.Version
	}

	// Pages authored by the agent are opened as-is (no generated template).
	if data.EntryHTML != "" {
		if _, err := os.Stat(data.EntryHTML); err == nil {
			return data.EntryHTML
		}
	}

	outDir := ""
	if a.Workspace != nil && a.Workspace.RootDir != "" {
		outDir = filepath.Join(a.Workspace.RootDir, ".forge", "studio")
	} else {
		home, _ := os.UserHomeDir()
		outDir = filepath.Join(home, ".forge-ade", "studio_temp")
	}
	_ = os.MkdirAll(outDir, 0755)

	var name, html string
	switch project.Type {
	case corestudio.ArtifactTypeSlides:
		name, html = "slides.html", corestudio.GenerateSlidesHTML(project.Name, data)
	case corestudio.ArtifactTypeMotion:
		name, html = "motion.html", corestudio.GenerateMotionHTML(project.Name, data)
	case corestudio.ArtifactTypeCodeJS:
		name, html = "scene3d.html", corestudio.Generate3DSceneHTML(project.Name, data.Code)
	default:
		return ""
	}
	p := filepath.Join(outDir, name)

	// The file embeds `forgeade-studio-asset-ver:N`; skip the rewrite while
	// it was generated from the active version by the current generator.
	if a.studioAssetVer[project.ID] == ver {
		return p
	}
	if prev, err := os.ReadFile(p); err == nil &&
		strings.Contains(string(prev), corestudio.HTMLVersionMarker) &&
		studioEmbeddedAssetVer(string(prev)) == ver {
		a.studioAssetVer[project.ID] = ver
		return p
	}

	_ = os.WriteFile(p, []byte(html+fmt.Sprintf("\n<!-- forgeade-studio-asset-ver:%d -->\n", ver)), 0644)
	a.studioAssetVer[project.ID] = ver
	// Content changed under an open WebView: force a reload next frame.
	if a.StudioWebViewURL == "file://"+p {
		a.closeStudioWebView()
	}
	return p
}

var studioAssetVerRe = regexp.MustCompile(`forgeade-studio-asset-ver:(\d+)`)

// studioEmbeddedAssetVer reads the version a studio asset file was generated
// from (-1 when the file predates version tracking).
func studioEmbeddedAssetVer(s string) int {
	m := studioAssetVerRe.FindStringSubmatch(s)
	if m == nil {
		return -1
	}
	n, err := strconv.Atoi(m[1])
	if err != nil {
		return -1
	}
	return n
}

// the page background used until the page paints (avoids a white flash).
func (a *AppUI) openStudioWebView(targetPath, bg string) {
	if targetPath == "" || a.Window == nil || !mygo.WebViewAvailable() {
		return
	}
	url := "file://" + targetPath
	if a.StudioWebView != nil && !a.StudioWebView.IsDestroyed() {
		if a.StudioWebViewURL == url && !a.studioWebviewReload {
			return
		}
		a.StudioWebView.Destroy()
		a.StudioWebView = nil
	}
	a.studioWebviewReload = false
	wv, err := a.Window.NewWebView(mygo.WebViewOptions{URL: url, BackgroundColor: bg})
	if err == nil {
		a.StudioWebView = wv
		a.StudioWebViewURL = url
		a.studioWebviewSynced = false
	}
}

// closeStudioWebView cleans up the dedicated studio webview.
func (a *AppUI) closeStudioWebView() {
	if a.StudioWebView != nil && !a.StudioWebView.IsDestroyed() {
		a.StudioWebView.Destroy()
	}
	a.StudioWebView = nil
	a.StudioWebViewURL = ""
	a.studioWebviewSynced = false
}

// studioWebViewRun evaluates js in the studio WebView, logging failures
// instead of dropping them on the floor.
func (a *AppUI) studioWebViewRun(js string) {
	wv := a.StudioWebView
	if wv == nil || wv.IsDestroyed() {
		return
	}
	if _, err := wv.Page().Eval(js); err != nil {
		log.Printf("[studio] webview eval failed: %v", err)
	}
}

// studioWebViewSyncJS returns the one-shot script that pushes the current
// native viewer state (active slide / playback state) into the page. It
// throws until the page's control script is live, which turns the eval into
// an error the sync loop can retry on.
func (a *AppUI) studioWebViewSyncJS(project *corestudio.StudioProject) string {
	if project == nil {
		return "'ok'"
	}
	// Agent-authored pages carry no od:* control script; just wait for load.
	if ver := project.ActiveVersion(); ver != nil && ver.Data.EntryHTML != "" {
		return "if (document.readyState !== 'complete') { throw new Error('page not ready'); } 'ok'"
	}
	switch project.Type {
	case corestudio.ArtifactTypeSlides:
		n := 0
		if ver := project.ActiveVersion(); ver != nil {
			n = len(ver.Data.Slides)
		}
		if n == 0 {
			n = len(corestudio.DemoSlides())
		}
		idx := a.StudioSelectedSlideIdx
		if idx < 0 || idx >= n {
			idx = 0
		}
		return fmt.Sprintf("if (typeof showSlide !== 'function') { throw new Error('slides not ready'); } showSlide(%d); 'ok'", idx)
	case corestudio.ArtifactTypeMotion:
		return fmt.Sprintf("if (!document.body) { throw new Error('motion not ready'); } document.body.classList.toggle('paused', %v); 'ok'", !a.StudioTimelinePlaying)
	default:
		return "if (document.readyState !== 'complete') { throw new Error('scene not ready'); } 'ok'"
	}
}

// studioSyncWebView pushes the current viewer state into the studio WebView
// asynchronously until the page confirms it is live (never blocking the 60fps
// UI render thread on synchronous EvalContext).
func (a *AppUI) studioSyncWebView(project *corestudio.StudioProject) {
	if a.studioWebviewSynced {
		return
	}
	wv := a.StudioWebView
	if wv == nil || wv.IsDestroyed() {
		return
	}
	if a.studioWebviewSyncing {
		return
	}
	a.studioWebviewSyncing = true
	js := a.studioWebViewSyncJS(project)
	a.goSafe("studio-sync-webview", func() {
		ctx, cancel := context.WithTimeout(a.lifecycleContext(), 120*time.Millisecond)
		defer cancel()
		_, err := wv.Page().EvalContext(ctx, js)
		a.runOnUI(func() {
			a.studioWebviewSyncing = false
			if err == nil {
				a.studioWebviewSynced = true
			}
		})
	})
}

// initStudioManager initializes the native studio manager.
func (a *AppUI) initStudioManager(workspaceDir string) {
	a.Studio = nativestudio.NewStudioManager(workspaceDir)
	a.StudioWorkspacePath = workspaceDir
	a.StudioViewMode = "canvas"
	a.StudioActiveTab = "assets"
	a.StudioLeftChatWidth = 420
	a.Studio.SetOnChanged(func() {
		if a.Window != nil {
			a.Window.Invalidate()
		}
	})
}

// studioExportActive exports the active project and hands off to Editor Mode (⌘⇧E).
func (a *AppUI) studioExportActive() {
	if a.Studio == nil {
		return
	}
	res, err := a.Studio.ExportActive()
	if err != nil {
		return
	}
	if res != nil && res.PrimaryFilePath != "" {
		a.setMode(ModeEditor)
		a.ShowLeftSidebar = true
		a.EditorActivity = ActivityExplorer
		relPath := res.PrimaryFilePath
		if a.Workspace != nil && a.Workspace.RootDir != "" {
			if r, err := filepath.Rel(a.Workspace.RootDir, res.PrimaryFilePath); err == nil {
				relPath = r
			}
		}
		_, _ = a.Editor.OpenFile(res.PrimaryFilePath, relPath)
	}
}

// studioTogglePinning toggles element selection mode (V shortcut).
func (a *AppUI) studioTogglePinning() {
	if a.Studio != nil {
		a.Studio.TogglePinning()
	}
}

// studioSelectPin selects an element pin.
func (a *AppUI) studioSelectPin(pinID string) {
	if a.Studio != nil {
		a.Studio.SelectPin(pinID)
		if pin := a.Studio.SelectedPin(); pin != nil {
			a.StudioPromptInput = fmt.Sprintf("Modify %s: ", pin.Selector)
		}
	}
}

// studio artifact file, with bounded mtime-cached read, Copy button, and Open in Editor.
func (a *AppUI) renderStudioCodeView(c *ui.Context, tc theme.ThemeColors, assetPath string) {
	const maxCodeBytes = 256 * 1024
	st := a.studioState()
	code := ""
	truncated := false
	hasErr := false
	if assetPath == "" {
		hasErr = true
		code = "No file selected"
	} else {
		fi, statErr := os.Stat(assetPath)
		if statErr != nil {
			hasErr = true
			code = fmt.Sprintf("Unable to read %s: %v", assetPath, statErr)
		} else if st != nil && st.codeCachePath == assetPath && st.codeCacheModTime.Equal(fi.ModTime()) && st.codeCacheSize == fi.Size() && st.codeCacheErr == "" {
			code = st.codeCacheText
			truncated = st.codeCacheTruncated
		} else {
			raw, readErr := os.ReadFile(assetPath)
			if readErr != nil {
				hasErr = true
				code = fmt.Sprintf("Unable to read %s: %v", assetPath, readErr)
				if st != nil {
					st.codeCachePath = assetPath
					st.codeCacheErr = code
				}
			} else {
				if len(raw) > maxCodeBytes {
					raw = raw[:maxCodeBytes]
					truncated = true
				}
				code = string(raw)
				if st != nil {
					st.codeCachePath = assetPath
					st.codeCacheModTime = fi.ModTime()
					st.codeCacheSize = fi.Size()
					st.codeCacheText = code
					st.codeCacheTruncated = truncated
					st.codeCacheErr = ""
				}
			}
		}
	}

	ui.Column(c.Key("studio-code-view")).Grow(1).FillHeight().MinWidth(0).Clip().Background(tc.Canvas).Children(func() {
		ui.Row(c).Height(34).Padding(0, 10).Gap(8).AlignItems(ui.Center).MinWidth(0).Clip().
			Background(tc.SurfaceRaised).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
			label := filepath.Base(assetPath)
			if assetPath == "" {
				label = "No file selected"
			}
			ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(tc.TextMuted).Grow(1).MinWidth(0).SingleLine().Tooltip(assetPath)
			if truncated {
				ui.Text(c, "256 KB max").FontSize(10).TextColor(tc.Warning).SingleLine().Shrink(0)
			}
			copyBtn := ui.Row(c.Key("studio-code-copy")).Height(24).Padding(0, 8).Gap(4).Radius(5).Shrink(0).
				Background(tc.ToolbarControl).BorderWidth(1).BorderColor(tc.ToolbarBorder).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			copyBtn.Children(func() {
				ui.Icon(c, icons.TablerCopy).Width(11).Height(11).TextColor(tc.IconMuted)
				ui.Text(c, "Copy").FontSize(11).FontWeight(500).TextColor(tc.Text).SingleLine()
			})
			if copyBtn.Hovered() {
				copyBtn.Background(tc.ToolbarControlHover)
			}
			if copyBtn.Clicked() && !hasErr {
				mygo.Clipboard.WriteText(code)
				a.queueToast(ui.Toast{Title: "Copied source to clipboard", Type: "success"})
			}
		})

		ui.Scroll(c.Key("studio-code-scroll")).Grow(1).FillWidth().MinWidth(0).Padding(12, 14).Children(func() {
			ui.Text(c, code).FontSize(11.5).Font(theme.FontMono).TextColor(tc.Text)
		})
	})
}
