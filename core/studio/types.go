package studio

import "time"

// ArtifactKind identifies the creative domain of a Studio v2 artifact bundle.
type ArtifactKind string

const (
	Kind3D      ArtifactKind = "3d"       // Three.js / WebGL / Babylon
	KindMotion  ArtifactKind = "motion"   // Timeline / GSAP / Canvas / CSS animation
	KindSlides  ArtifactKind = "slides"   // Interactive HTML slide deck
	KindHTMLArt ArtifactKind = "html_art" // Shaders, generative SVG/Canvas, UI prototype
	KindPaint   ArtifactKind = "paint"    // Layered raster studio document
)

// StudioSubMode identifies the active top-level surface inside Studio Mode.
type StudioSubMode string

const (
	SubModeCanvas StudioSubMode = "canvas"
	SubModePaint  StudioSubMode = "paint"
	SubModeVault  StudioSubMode = "vault"
)

// ArtifactManifest is the single source of truth stored at artifact.json
// inside each self-contained Studio artifact bundle directory.
type ArtifactManifest struct {
	ID            string           `json:"id"`
	Title         string           `json:"title"`
	Slug          string           `json:"slug"`
	Kind          ArtifactKind     `json:"kind"`
	Tags          []string         `json:"tags"`
	Starred       bool             `json:"starred"`
	WorkspaceID   string           `json:"workspace_id,omitempty"` // Optional when linked to a repo
	ActiveVersion int              `json:"active_version"`
	AspectRatio   string           `json:"aspect_ratio"`    // "16:9", "9:16", "1:1", "responsive"
	Width         int              `json:"width,omitempty"` // Paint / fixed canvas
	Height        int              `json:"height,omitempty"`
	FPS           int              `json:"fps,omitempty"`          // Motion / 3D (30/60)
	DurationSec   float64          `json:"duration_sec,omitempty"` // Motion
	SlideCount    int              `json:"slide_count,omitempty"`  // Slides
	Layers        []PaintLayerMeta `json:"layers,omitempty"`       // Paint
	Params        []StudioParamDef `json:"params,omitempty"`       // Live Parameters Inspector
	SizeBytes     int64            `json:"size_bytes"`
	SourcePath    string           `json:"source_path,omitempty"` // Optional legacy origin path
	CreatedAt     time.Time        `json:"created_at"`
	UpdatedAt     time.Time        `json:"updated_at"`
}

// ArtifactVersion describes an immutable version snapshot inside versions/vN/.
type ArtifactVersion struct {
	Number        int               `json:"number"`
	Label         string            `json:"label"`          // e.g., "Golden Hour Cliffside"
	PromptSummary string            `json:"prompt_summary"` // Prompt that produced this version
	ModelID       string            `json:"model_id,omitempty"`
	ParentVersion int               `json:"parent_version,omitempty"`
	ThumbPath     string            `json:"thumb_path"` // Relative path: versions/v3/thumb.png
	Layers        []PaintLayerMeta  `json:"layers,omitempty"`
	LayerHashes   map[string]string `json:"layer_hashes,omitempty"` // SHA-256 content-addressed layer refs
	CreatedAt     time.Time         `json:"created_at"`
}

// StudioParamDef defines a live-editable parameter registered by an HTML artifact
// via window.forgeStudio.registerParams(...).
type StudioParamDef struct {
	Key     string   `json:"key"`
	Label   string   `json:"label"`
	Group   string   `json:"group,omitempty"` // e.g., "Lighting", "Camera", "Material"
	Type    string   `json:"type"`            // "number" | "color" | "boolean" | "select"
	Value   any      `json:"value"`
	Min     float64  `json:"min,omitempty"`
	Max     float64  `json:"max,omitempty"`
	Step    float64  `json:"step,omitempty"`
	Options []string `json:"options,omitempty"`
}

// PaintLayerMeta holds metadata for a single raster layer inside a Paint bundle.
type PaintLayerMeta struct {
	ID        string  `json:"id"`
	Name      string  `json:"name"`
	BlendMode string  `json:"blend_mode"` // "normal" | "multiply" | "screen" | "overlay" | "add"
	Opacity   float64 `json:"opacity"`    // 0.0 - 1.0
	Visible   bool    `json:"visible"`
	Locked    bool    `json:"locked"`
	Clipped   bool    `json:"clipped"` // Clipping mask to layer below
	File      string  `json:"file"`    // Relative: layers/lyr_xxx.png
	SHA256    string  `json:"sha256,omitempty"`
}

// CanvasPinNote represents a spatial annotation pin placed on the Canvas viewport.
type CanvasPinNote struct {
	ID      int     `json:"id"`     // #1, #2, ...
	NormX   float64 `json:"norm_x"` // 0.0 - 1.0 relative to canvas viewport
	NormY   float64 `json:"norm_y"`
	Comment string  `json:"comment"`
	Target  string  `json:"target,omitempty"` // Layer ID or CSS/Three.js object hint
}

// StudioIndexEntry is a lightweight summary stored in index.json for fast Vault load (<5ms).
type StudioIndexEntry struct {
	ID            string       `json:"id"`
	Title         string       `json:"title"`
	Slug          string       `json:"slug"`
	Kind          ArtifactKind `json:"kind"`
	Tags          []string     `json:"tags"`
	Starred       bool         `json:"starred"`
	ActiveVersion int          `json:"active_version"`
	AspectRatio   string       `json:"aspect_ratio"`
	Width         int          `json:"width,omitempty"`
	Height        int          `json:"height,omitempty"`
	SizeBytes     int64        `json:"size_bytes"`
	PromptSummary string       `json:"prompt_summary,omitempty"`
	CoverPath     string       `json:"cover_path,omitempty"` // Absolute or relative to root
	UpdatedAt     time.Time    `json:"updated_at"`
	CreatedAt     time.Time    `json:"created_at"`
}

// StudioIndex is the fast metadata cache persisted at ~/.forge-ade/studio/index.json.
type StudioIndex struct {
	SchemaVersion    int                `json:"schema_version"`
	MigratedLegacyV1 bool               `json:"migrated_legacy_v1"`
	UpdatedAt        time.Time          `json:"updated_at"`
	Artifacts        []StudioIndexEntry `json:"artifacts"`
}

// DisplayLabel returns a short human-readable badge label for the artifact kind.
func (k ArtifactKind) DisplayLabel() string {
	switch k {
	case Kind3D:
		return "3D"
	case KindMotion:
		return "MOTION"
	case KindSlides:
		return "SLIDES"
	case KindHTMLArt:
		return "HTML ART"
	case KindPaint:
		return "PAINT"
	default:
		return "CANVAS"
	}
}

// IsPaint reports whether the artifact kind opens in the Paint surface.
func (k ArtifactKind) IsPaint() bool {
	return k == KindPaint
}

// DefaultSubMode returns the Studio sub-mode suited for editing this artifact.
func (k ArtifactKind) DefaultSubMode() StudioSubMode {
	if k == KindPaint {
		return SubModePaint
	}
	return SubModeCanvas
}
