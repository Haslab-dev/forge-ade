package ui

import (
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	corestudio "github.com/hasdev/forge-ade/core/studio"
)

// studioRunDirector runs the director agent pipeline.
func (a *AppUI) studioRunDirector(prompt string) {
	if a.Studio != nil {
		_ = a.Studio.RunDirector(context.Background(), prompt)
	}
}

// studioPromptRequestsNewFile detects explicit user intent to create a separate
// new artifact file rather than modifying an existing one.
func studioPromptRequestsNewFile(prompt string) bool {
	p := strings.ToLower(prompt)
	for _, kw := range []string{
		"new file", "file baru", "buat baru", "bikin baru", "buatkan baru",
		"create a new", "create new", "create another", "make a new", "make new",
		"separate file", "terpisah", "project baru", "dari awal", "from scratch",
		"yang baru", "lagi yang lain", "versi baru",
	} {
		if strings.Contains(p, kw) {
			return true
		}
	}
	return false
}

// studioTargetDir resolves the domain-specific directory under ~/.forge-ade/artifacts
// where Studio artifacts are written.
func (a *AppUI) studioTargetDir(_ string, targetType corestudio.ArtifactType) string {
	sub := "slides"
	switch targetType {
	case corestudio.ArtifactTypeMotion:
		sub = "motion"
	case corestudio.ArtifactTypeCodeJS:
		sub = "3d"
	case corestudio.ArtifactTypeImage:
		sub = "images"
	case corestudio.ArtifactTypeVideo:
		sub = "videos"
	case corestudio.ArtifactTypeSlides:
		sub = "slides"
	}
	if root := studioForgeRoot(); root != "" {
		dir := filepath.Join(root, "artifacts", sub)
		_ = os.MkdirAll(dir, 0o755)
		return dir
	}
	return filepath.Join("artifacts", sub)
}

// studioSlugifyPrompt converts a user prompt into a concise lowercase kebab-case
// filename slug suitable for slides/motion/3D artifacts.
func studioSlugifyPrompt(prompt string) string {
	skip := map[string]bool{
		"buat": true, "buatkan": true, "bikin": true, "tolong": true, "yang": true,
		"untuk": true, "dengan": true, "tentang": true, "dari": true, "baru": true,
		"file": true, "create": true, "make": true, "generate": true, "build": true,
		"please": true, "with": true, "about": true, "from": true, "new": true,
		"the": true, "and": true, "for": true, "into": true, "another": true,
		"3d": true, "slide": true, "slides": true, "motion": true, "deck": true,
	}
	var cur strings.Builder
	var words []string
	flush := func() {
		if cur.Len() == 0 {
			return
		}
		w := cur.String()
		cur.Reset()
		if !skip[w] && len(w) > 1 {
			words = append(words, w)
		}
	}
	for _, r := range strings.ToLower(prompt) {
		if (r >= 'a' && r <= 'z') || (r >= '0' && r <= '9') {
			cur.WriteRune(r)
		} else {
			flush()
			if len(words) >= 4 {
				break
			}
		}
	}
	flush()
	if len(words) > 4 {
		words = words[:4]
	}
	if len(words) == 0 {
		return "custom"
	}
	slug := strings.Join(words, "-")
	if len(slug) > 42 {
		slug = strings.TrimRight(slug[:42], "-")
	}
	if slug == "" {
		return "custom"
	}
	return slug
}

// studioSuggestUniqueArtifactPath returns a non-colliding file path in dir for
// targetType using a domain prefix (slides-, motion-, scene3d-) + prompt slug.
func studioSuggestUniqueArtifactPath(dir string, targetType corestudio.ArtifactType, prompt string) string {
	prefix := "slides"
	switch targetType {
	case corestudio.ArtifactTypeMotion:
		prefix = "motion"
	case corestudio.ArtifactTypeCodeJS:
		prefix = "scene3d"
	}
	slug := studioSlugifyPrompt(prompt)
	if strings.HasPrefix(slug, prefix+"-") {
		slug = strings.TrimPrefix(slug, prefix+"-")
	}
	if slug == "" {
		slug = "custom"
	}
	stem := prefix + "-" + slug
	candidate := filepath.Join(dir, stem+".html")
	if _, err := os.Stat(candidate); os.IsNotExist(err) {
		return candidate
	}
	for i := 2; i <= 99; i++ {
		next := filepath.Join(dir, fmt.Sprintf("%s-%d.html", stem, i))
		if _, err := os.Stat(next); os.IsNotExist(err) {
			return next
		}
	}
	return filepath.Join(dir, fmt.Sprintf("%s-%d.html", stem, time.Now().Unix()))
}

// studioExistingArtifactNames lists existing artifact filenames in dir so the
// prompt can warn the agent never to overwrite them.
func studioExistingArtifactNames(dir string, limit int) []string {
	entries, err := os.ReadDir(dir)
	if err != nil {
		return nil
	}
	var names []string
	for _, e := range entries {
		if e.IsDir() {
			continue
		}
		ext := strings.ToLower(filepath.Ext(e.Name()))
		switch ext {
		case ".html", ".htm", ".md", ".js", ".jsx", ".tsx":
			names = append(names, e.Name())
		}
		if limit > 0 && len(names) >= limit {
			break
		}
	}
	return names
}

// studioSessionActiveArtifact returns the most recent artifact file written by
// sessionID that belongs to targetType, or "" if the session has not authored
// an artifact for that domain yet.
func (a *AppUI) studioSessionActiveArtifact(sessionID string, targetType corestudio.ArtifactType) string {
	if a.Agent == nil || sessionID == "" {
		return ""
	}
	for _, raw := range a.Agent.SessionWrittenFiles(sessionID) {
		for _, full := range a.studioResolveImportPath(sessionID, raw) {
			if _, err := os.Stat(full); err != nil {
				continue
			}
			ext := strings.ToLower(filepath.Ext(full))
			switch ext {
			case ".html", ".htm", ".md", ".js":
			default:
				continue
			}
			_, typ := detectPathFlavor(full)
			if typ == targetType {
				return full
			}
		}
	}
	return ""
}

// decorateStudioPrompt injects Open Design system guidelines and studio capabilities
// into the agent turn prompt when executing in Studio Mode.
func (a *AppUI) decorateStudioPrompt(sessionID, prompt string) string {
	if strings.Contains(prompt, "[FORGE STUDIO ENVIRONMENT]") {
		return prompt
	}

	var targetType corestudio.ArtifactType
	intent := detectStudioIntent(prompt)
	switch intent {
	case IntentMotion:
		targetType = corestudio.ArtifactTypeMotion
	case Intent3D:
		targetType = corestudio.ArtifactTypeCodeJS
	case IntentSlides:
		targetType = corestudio.ArtifactTypeSlides
	case IntentImage:
		targetType = corestudio.ArtifactTypeImage
	case IntentVideo:
		targetType = corestudio.ArtifactTypeVideo
	}
	if targetType == "" && a.Studio != nil {
		if p := a.Studio.ActiveProject(); p != nil {
			targetType = p.Type
		}
	}
	if targetType == "" {
		targetType = corestudio.ArtifactTypeSlides
	}

	isCanvasDomain := targetType == corestudio.ArtifactTypeSlides ||
		targetType == corestudio.ArtifactTypeMotion ||
		targetType == corestudio.ArtifactTypeCodeJS

	targetDir := a.studioTargetDir(sessionID, targetType)
	existing := studioExistingArtifactNames(targetDir, 12)
	sessionFile := a.studioSessionActiveArtifact(sessionID, targetType)
	createNew := isCanvasDomain && (sessionFile == "" || studioPromptRequestsNewFile(prompt))
	suggestedPath := ""
	if createNew {
		suggestedPath = studioSuggestUniqueArtifactPath(targetDir, targetType, prompt)
	}

	var b strings.Builder
	b.WriteString("[FORGE STUDIO ENVIRONMENT — DESIGN SKILLS ACTIVATED]\n")
	if intent != IntentGeneral {
		b.WriteString(fmt.Sprintf("[STUDIO INTENT ROUTER: DETECTED TARGET = %s]\n", strings.ToUpper(string(intent))))
	}
	b.WriteString("You are executing in Forge ADE Studio Mode — an autonomous design and creative engineering environment.\n")
	skillsRoot := ""
	if a.Engine != nil && a.Engine.DataDir != "" {
		skillsRoot = filepath.Join(a.Engine.DataDir, "skills")
	}
	if skillsRoot == "" {
		skillsRoot = corestudio.LocalDesignSkillsDir()
	}
	designSkillPath := filepath.Join(skillsRoot, "design")
	iddsSkillPath := filepath.Join(skillsRoot, "idds")
	b.WriteString(fmt.Sprintf("Active Design Skill: %s (Anti-Slop Design Studio, with %s override for Indonesian gov/enterprise UI).\n\n", designSkillPath, iddsSkillPath))
	b.WriteString("STUDIO CORE CAPABILITIES & ENGINE STACKS (BUNDLE-PER-ARTIFACT UNDER ~/.forge-ade/studio/):\n")
	b.WriteString("1. Make Slides (PPT): HTML/CSS + PptxGenJS or Slidev | Formats: .pptx, PDF, Web\n")
	b.WriteString("2. Make Motion Video + TTS: Deterministic HTML5/GSAP + window.ForgeMotion primitives + ElevenLabs | Skills: motion-engine, motion-brief, motion-media | Formats: HTML5, MP4, GIF\n")
	b.WriteString("3. 2D & 3D in JS: Three.js / R3F, PixiJS, P5.js | Skill: motion-3d | Formats: Interactive Web, .glb\n")
	b.WriteString("4. Paint Studio: Layered raster canvas using forge_paint_* tools (respect locked layers; NEVER reset canvas destructively)\n")
	b.WriteString("5. LIVE PARAMETERS & DETERMINISTIC MOTION: Register 4–8 creative controls via window.forgeStudio.registerParams([...]). For Motion, use paused GSAP timelines bound to window.forgeStudio.onSeek(t => tl.seek(t)), window.ForgeMotion.{rise,fade,pop,blurIn,clipReveal,perWordRise,countUp,highlightSweep,underlineDraw,kenBurns,confettiBurst,prng,rp,idNumber}, zero repeat:-1, zero Math.random(), and zero Date.now().\n\n")

	if isCanvasDomain {
		if createNew {
			b.WriteString("FILE CREATION RULE (CRITICAL — DO NOT OVERWRITE EXISTING FILES):\n")
			b.WriteString("- You MUST create a BRAND NEW file for this request. NEVER overwrite or rewrite existing files.\n")
			b.WriteString(fmt.Sprintf("- Recommended new file path: %s\n", suggestedPath))
			b.WriteString(fmt.Sprintf("- If you pick a different descriptive filename in %s, ensure it does NOT already exist and keeps the domain prefix (slides- / motion- / scene3d-).\n", targetDir))
			if len(existing) > 0 {
				b.WriteString(fmt.Sprintf("- Existing files to preserve untouched: %s\n", strings.Join(existing, ", ")))
			}
			b.WriteString("\n")
		} else {
			b.WriteString("FILE TARGET FOR THIS SESSION FOLLOW-UP:\n")
			b.WriteString(fmt.Sprintf("- Update this session's active artifact file: %s\n", sessionFile))
			b.WriteString("- Do NOT overwrite other unrelated files in the directory. If the prompt asks for a brand-new separate creation, write to a new uniquely named file instead.\n\n")
		}
	}

	if a.Studio != nil {
		if p := a.Studio.ActiveProject(); p != nil {
			b.WriteString(fmt.Sprintf("ACTIVE STUDIO TARGET: %s (Type: %s)\n", p.Name, targetType))
			b.WriteString("SINGLE-SOURCE STORAGE RULE: Save every new artifact ONLY under ~/.forge-ade/studio/artifacts/art_<slug>/ (with artifact.json, current/index.html, cover.png, versions/v1/) so Vault & Canvas open it automatically.\n")
			switch p.Type {
			case corestudio.ArtifactTypeSlides:
				if suggestedPath != "" {
					b.WriteString(fmt.Sprintf("PRIMARY DIRECTIVE: Create a NEW slide deck at %s (16:9 responsive presentation stage, showSlide() pagination, keyboard nav).\n", suggestedPath))
				} else {
					b.WriteString("PRIMARY DIRECTIVE: Update the current slide deck (16:9 responsive presentation stage, showSlide() pagination, keyboard nav).\n")
				}
			case corestudio.ArtifactTypeMotion:
				if suggestedPath != "" {
					b.WriteString(fmt.Sprintf("PRIMARY DIRECTIVE: Create a NEW motion composition at %s (1920x1080 canvas/HTML5 stage, seekable per-frame timeline, TTS audio timestamp sync).\n", suggestedPath))
				} else {
					b.WriteString("PRIMARY DIRECTIVE: Update the current motion composition (1920x1080 canvas/HTML5 stage, seekable per-frame timeline, TTS audio timestamp sync).\n")
				}
			case corestudio.ArtifactTypeCodeJS:
				if suggestedPath != "" {
					b.WriteString(fmt.Sprintf("PRIMARY DIRECTIVE: Create a NEW interactive 3D/2D scene at %s using Three.js with OrbitControls, responsive viewport resize, and clean lighting.\n", suggestedPath))
				} else {
					b.WriteString("PRIMARY DIRECTIVE: Update the current interactive 3D/2D scene using Three.js with OrbitControls, responsive viewport resize, and clean lighting.\n")
				}
			case corestudio.ArtifactTypeImage:
				b.WriteString("PRIMARY DIRECTIVE: Configure image generation prompt, seed, sampler, and visual node workflow graph.\n")
			case corestudio.ArtifactTypeVideo:
				b.WriteString("PRIMARY DIRECTIVE: Generate video storyboard, motion keyframe schedule, and clip timing.\n")
			case corestudio.ArtifactTypePaint:
				b.WriteString("PRIMARY DIRECTIVE: You are a senior anime/digital illustrator painting directly on the Studio Paint layered canvas using forge_paint_* tools.\n\n")
				b.WriteString("TOOLKIT GUIDE:\n")
				b.WriteString("- forge_paint_draw_batch: Execute multiple strokes, fill_bezier, or ellipse ops in ONE call (use this for hair strands, eyelashes, and multi-part eye assemblies to stay fast).\n")
				b.WriteString("- forge_paint_draw_stroke: Brushes -> 'ink' (crisp tapered lineart), 'flat' (directional painterly bristle strokes for hair/shading), 'airbrush' (soft blush/glow), 'smudge' (blend/soften edges), 'pencil' (sketching), 'eraser'.\n")
				b.WriteString("- forge_paint_fill_bezier: Closed Catmull-Rom shapes (6+ points) for clean hair silhouettes, skin, and clothing.\n")
				b.WriteString("- forge_paint_draw_ellipse: Crisp irises, pupils, eye catchlights, and soft ovals.\n")
				b.WriteString("- forge_paint_blur_layer: Apply Gaussian blur (radius 6-14) on clipped soft_shadow/blush layers for silky skin & hair volume.\n")
				b.WriteString("- forge_paint_gradient: Smooth linear/radial gradients (#RRGGBBAA) on clipped layers.\n")
				b.WriteString("- forge_paint_snapshot: Inspect canvas with 128px coordinate grid (grid: true). Always inspect full canvas AND zoomed face crop.\n\n")
				b.WriteString("PROFESSIONAL ILLUSTRATION WORKFLOW:\n")
				b.WriteString("1. Layer Stack (bottom->top): 'sketch' -> 'base_color' -> 'soft_shadow' (multiply, clip_to_below: true) -> 'cel_shadow' (multiply, clip_to_below: true) -> 'highlight' (screen, clip_to_below: true) -> 'lineart' (normal, on top).\n")
				b.WriteString("2. Proportions & Symmetry: Use symmetry_x: true for jawline, eyes, eyebrows, neck, and collar. Eyes sit at ~50% head height, spaced ~1 eye-width apart. Keep neck slender and collar clean.\n")
				b.WriteString("3. Anime Eye Recipe: (a) Soft upper-lid sclera shadow, (b) vertical-oval iris (forge_paint_draw_ellipse), (c) darker upper iris half + dark pupil, (d) crisp white catchlight + small secondary sparkle, (e) thick curved upper eyelash arch (ink, thicker at outer corner) and subtle/broken lower lash.\n")
				b.WriteString("4. Painterly Volume & Hair: Block main hair silhouette first, paint directional 'flat' brush strokes for hair flow and value variation, soften 'soft_shadow' with forge_paint_blur_layer(8-12), add crisp curved 'cel_shadow' under bangs & chin, and curved 'highlight' ribbons.\n")
				b.WriteString("5. Mandatory QA: Call forge_paint_snapshot after 'sketch', after 'base_color' (with zoomed face crop), and after 'lineart'. Hide 'sketch' (visible: false) before final snapshot and export.\n")
			}
		}
		skillMode := "ui"
		if p := a.Studio.ActiveProject(); p != nil {
			switch p.Type {
			case corestudio.ArtifactTypeSlides:
				skillMode = "slides"
			case corestudio.ArtifactTypeMotion:
				skillMode = "motion"
			case corestudio.ArtifactTypeCodeJS:
				skillMode = "3d"
			}
		}
		if localSkill := corestudio.LoadLocalDesignSkill(skillsRoot, skillMode); localSkill != "" {
			b.WriteString("\n[LOCAL DESIGN SKILL SPECIFICATION]\n")
			b.WriteString(localSkill)
			b.WriteString("\n")
		}
		if a.Studio.Skills() != nil {
			active := a.Studio.Skills().ActiveSkills()
			if len(active) > 0 {
				b.WriteString("\nACTIVE DESIGN GUIDELINES:\n")
				for _, s := range active {
					b.WriteString(fmt.Sprintf("• %s (%s): %s\n", s.Name, s.Category, strings.Join(s.Rules, "; ")))
				}
			}
		}
	}
	b.WriteString(fmt.Sprintf("\nCRITICAL DIRECTIVE: Follow the %s skill instructions and mode reference above directly. Do NOT fall back to generic AI-slop templates or report missing skills.\n\n", designSkillPath))
	b.WriteString("USER PROMPT:\n")
	b.WriteString(prompt)
	return b.String()
}

// renderStudioCodeView renders the Gemini Canvas-style Code view for the active
