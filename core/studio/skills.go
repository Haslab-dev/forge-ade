package studio

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
)

// DesignSkill encapsulates rules for typography, color, spacing, and motion.
type DesignSkill struct {
	ID           string            `json:"id"`
	Name         string            `json:"name"`
	Category     string            `json:"category"` // "typography", "color", "layout", "motion", "deck"
	Description  string            `json:"description"`
	Enabled      bool              `json:"enabled"`
	Rules        []string          `json:"rules"`
	Typography   map[string]string `json:"typography,omitempty"`
	ColorPalette map[string]string `json:"colorPalette,omitempty"`
	Grid         string            `json:"grid,omitempty"`
	MotionRhythm string            `json:"motionRhythm,omitempty"`
	SourceFile   string            `json:"sourceFile,omitempty"`
}

// BuiltinSkills provides foundational Design Studio skill sets.
func BuiltinSkills() []DesignSkill {
	return []DesignSkill{
		{
			ID:          "design-studio-anti-slop",
			Name:        "Design Studio (Anti-Slop)",
			Category:    "typography",
			Description: "Modern, futuristic, minimalist Swiss structural discipline with zero AI slop.",
			Enabled:     true,
			Rules: []string{
				"Monochrome + 1 surgical accent (Carbon Dark #0A0B0D / Surface #121418 / Hairline #232730, or Technical Light #F4F4F0).",
				"Display & UI Sans: Space Grotesk or Plus Jakarta Sans; Technical Monospace: JetBrains Mono / IBM Plex Mono; max 3 font weights.",
				"Crisp 0px or 2px-4px micro-radius, 1px solid hairlines, generous negative space.",
				"Zero AI slop: no purple-blue radial blobs, no gratuitous blurs/glows, no fake vanity KPI cards, no bullet walls.",
			},
			Typography: map[string]string{
				"fontFamily": "Space Grotesk, Plus Jakarta Sans, Inter, sans-serif",
				"monoFamily": "JetBrains Mono, IBM Plex Mono, monospace",
				"h1":         "tracking-[-0.03em] leading-[0.95-1.08]",
			},
			ColorPalette: map[string]string{
				"bg":      "#0A0B0D",
				"surface": "#121418",
				"border":  "#232730",
				"text":    "#ECEEF2",
				"muted":   "#7C8494",
				"accent":  "#FF4D00",
			},
			Grid:         "16-column Swiss grid (slides) / 8pt grid (UI)",
			MotionRhythm: "deterministic GSAP timeline (60fps)",
		},
		{
			ID:          "editorial-dark",
			Name:        "Editorial Dark Luxury",
			Category:    "deck",
			Description: "Deep obsidian surfaces, refined serif accents, muted gold highlights, cinematic presentation.",
			Enabled:     false,
			Rules: []string{
				"Combine elegant display serif headers with clean neo-grotesque body copy.",
				"Subtle card surfaces elevated with 1px border glows.",
				"Dark mode native with luminous accent cues.",
			},
			Typography: map[string]string{
				"fontFamily": "Playfair Display, serif",
				"bodyFont":   "Inter, sans-serif",
				"h1":         "3.6rem font-serif tracking-normal",
				"body":       "1.05rem leading-loose",
			},
			ColorPalette: map[string]string{
				"bg":      "#090a0f",
				"surface": "#12141c",
				"text":    "#e5e7eb",
				"accent":  "#d4af37",
				"border":  "#1f2433",
			},
			Grid:         "8-column asymmetric 32px padding",
			MotionRhythm: "ease-out 450ms",
		},
		{
			ID:          "kinetic-motion",
			Name:        "Kinetic Rhythm & Spring Dynamics",
			Category:    "motion",
			Description: "Snappy spring physics, word-synced stagger animations, continuous focal flow.",
			Enabled:     false,
			Rules: []string{
				"Every scene entry uses staggered children reveals with 60ms offset.",
				"Match typography reveals exactly to TTS word audio timestamps.",
				"Avoid linear transitions; use overshoot damping for mechanical punch.",
			},
			MotionRhythm: "spring(mass: 1, stiffness: 180, damping: 14)",
		},
		{
			ID:          "deterministic-motion-engine",
			Name:        "Motion Engine (Deterministic)",
			Category:    "motion",
			Description: "Deterministic frame-clock motion authoring: seekable primitives, role-based eases, hold formulas, and seeded PRNG.",
			Enabled:     true,
			Rules: []string{
				"Every visible value is a function of timeline position: build GSAP paused and bind window.forgeStudio.onSeek(t => tl.seek(t)).",
				"Zero repeat: -1, zero Math.random() (use ForgeMotion.prng(seed)), zero Date.now()/performance.now().",
				"Role-based eases: land power3.out, launch power2.in, move power2.inOut, accent back.out(1.5), drift sine.inOut. Never scale from 0 (use 0.85).",
				"Hold formula: max(1.2, 0.4 + 0.32 * words) seconds after text lands; last line holds >= 2s.",
			},
			MotionRhythm: "deterministic frame-clock (30/60fps), exit = 0.6 * entrance",
		},
		{
			ID:          "video-brief-storyboard",
			Name:        "Video Brief & Storyboard",
			Category:    "deck",
			Description: "Plan brief, hook, copy, facts, narration, and 3-6 beats before writing scenes.",
			Enabled:     false,
			Rules: []string{
				"One video, one core message (at most 7 words).",
				"First 3 seconds must show subject/ground at frame 0, readable by 0.1s, first motion by 0.3s.",
				"Hard cut by default; vary soft transitions (never one transition type on every seam).",
			},
		},
		{
			ID:          "cyber-monochrome",
			Name:        "Cyber Monochrome 3D",
			Category:    "3d",
			Description: "Wireframe geometries, high-contrast monochrome lighting, glowing vertex shaders.",
			Enabled:     false,
			Rules: []string{
				"Monochrome geometry with single neon focal accent.",
				"Clean Three.js ambient occlusion and bloom post-processing.",
				"Interactive orbit camera with smooth lerp damping.",
			},
			ColorPalette: map[string]string{
				"bg":     "#050505",
				"mesh":   "#ffffff",
				"accent": "#00ffcc",
			},
		},
	}
}

// SkillsEngine manages loading, toggling, and prompt synthesis for design skills.
type SkillsEngine struct {
	mu     sync.RWMutex
	skills map[string]DesignSkill
}

// NewSkillsEngine creates an initialized skills engine with default skills.
func NewSkillsEngine() *SkillsEngine {
	e := &SkillsEngine{
		skills: make(map[string]DesignSkill),
	}
	for _, s := range BuiltinSkills() {
		e.skills[s.ID] = s
	}
	return e
}

// LoadWorkspaceSkills loads custom skill rules from .forge/skills/*.json
func (e *SkillsEngine) LoadWorkspaceSkills(workspaceDir string) error {
	e.mu.Lock()
	defer e.mu.Unlock()

	skillsDir := filepath.Join(workspaceDir, ".forge", "skills")
	entries, err := os.ReadDir(skillsDir)
	if err != nil {
		return nil // directory may not exist yet
	}

	for _, entry := range entries {
		if entry.IsDir() || !strings.HasSuffix(entry.Name(), ".json") {
			continue
		}
		data, err := os.ReadFile(filepath.Join(skillsDir, entry.Name()))
		if err != nil {
			continue
		}
		var skill DesignSkill
		if err := json.Unmarshal(data, &skill); err == nil && skill.ID != "" {
			skill.SourceFile = filepath.Join(skillsDir, entry.Name())
			e.skills[skill.ID] = skill
		}
	}
	return nil
}

// List returns all registered design skills.
func (e *SkillsEngine) List() []DesignSkill {
	e.mu.RLock()
	defer e.mu.RUnlock()

	res := make([]DesignSkill, 0, len(e.skills))
	for _, s := range e.skills {
		res = append(res, s)
	}
	return res
}

// SetEnabled toggles an individual skill on or off.
func (e *SkillsEngine) SetEnabled(skillID string, enabled bool) {
	e.mu.Lock()
	defer e.mu.Unlock()

	if s, exists := e.skills[skillID]; exists {
		s.Enabled = enabled
		e.skills[skillID] = s
	}
}

// ActiveSkills returns currently enabled design skills.
func (e *SkillsEngine) ActiveSkills() []DesignSkill {
	e.mu.RLock()
	defer e.mu.RUnlock()

	var active []DesignSkill
	for _, s := range e.skills {
		if s.Enabled {
			active = append(active, s)
		}
	}
	return active
}

// InjectPrompt combines the user prompt with active design guidelines and pinned element scoping.
func (e *SkillsEngine) InjectPrompt(rawPrompt string, pinnedPin *ElementPin) string {
	active := e.ActiveSkills()
	var sb strings.Builder

	// 1. Direct manipulation scope if an element is pinned
	if pinnedPin != nil && pinnedPin.Selector != "" {
		sb.WriteString(fmt.Sprintf("[DIRECT-MANIPULATION TARGET: %s (Category: %s, Current Bounds: [%.0f, %.0f, %.0f, %.0f])]\n",
			pinnedPin.Selector, pinnedPin.Category, pinnedPin.X, pinnedPin.Y, pinnedPin.Width, pinnedPin.Height))
		sb.WriteString("CRITICAL: Only modify the targeted element specified above. Retain all other existing layout, components, and structure completely intact.\n\n")
	}

	// 2. Active Design Skills injection
	if len(active) > 0 {
		sb.WriteString("[DESIGN SYSTEM CONSTRAINTS ACTIVATED]\n")
		for _, s := range active {
			sb.WriteString(fmt.Sprintf("• %s (%s):\n", s.Name, s.Category))
			for _, r := range s.Rules {
				sb.WriteString(fmt.Sprintf("   - %s\n", r))
			}
			if s.Grid != "" {
				sb.WriteString(fmt.Sprintf("   - Grid: %s\n", s.Grid))
			}
			if s.MotionRhythm != "" {
				sb.WriteString(fmt.Sprintf("   - Motion Rhythm: %s\n", s.MotionRhythm))
			}
		}
		sb.WriteString("\n")
	}

	// 3. User prompt
	sb.WriteString("[USER DIRECTIVE]\n")
	sb.WriteString(strings.TrimSpace(rawPrompt))

	return sb.String()
}

// LocalDesignSkillsDir returns the installed Forge ADE skills directory
// (FORGE_DESIGN_SKILLS_DIR env override, or ~/.forge-ade/skills).
func LocalDesignSkillsDir() string {
	if env := strings.TrimSpace(os.Getenv("FORGE_DESIGN_SKILLS_DIR")); env != "" {
		return env
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		return filepath.Join(home, ".forge-ade", "skills")
	}
	return ""
}

// stripYAMLFrontmatter removes leading --- ... --- frontmatter from a SKILL.md.
func stripYAMLFrontmatter(raw string) string {
	trimmed := strings.TrimSpace(raw)
	if !strings.HasPrefix(trimmed, "---") {
		return trimmed
	}
	rest := trimmed[3:]
	if idx := strings.Index(rest, "\n---"); idx >= 0 {
		return strings.TrimSpace(rest[idx+4:])
	}
	return trimmed
}

// LoadLocalDesignSkill reads design/SKILL.md and the mode-specific reference
// ("ui", "slides", "motion", "3d") from skillsRoot if present.
func LoadLocalDesignSkill(skillsRoot, mode string) string {
	if skillsRoot == "" {
		skillsRoot = LocalDesignSkillsDir()
	}
	if skillsRoot == "" {
		return ""
	}
	designDir := filepath.Join(skillsRoot, "design")
	skillRaw, err := os.ReadFile(filepath.Join(designDir, "SKILL.md"))
	if err != nil {
		return ""
	}
	var sb strings.Builder
	sb.WriteString(stripYAMLFrontmatter(string(skillRaw)))

	var refFile string
	switch mode {
	case "slides":
		refFile = "mode-slides.md"
	case "motion":
		refFile = "mode-motion.md"
	case "3d":
		refFile = "mode-3d.md"
	case "ui":
		refFile = "mode-ui.md"
	}
	if refFile != "" {
		if refRaw, rErr := os.ReadFile(filepath.Join(designDir, "references", refFile)); rErr == nil {
			sb.WriteString("\n\n[MODE REFERENCE: ")
			sb.WriteString(refFile)
			sb.WriteString("]\n")
			sb.WriteString(strings.TrimSpace(string(refRaw)))
		}
	}
	return sb.String()
}
