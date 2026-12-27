package studio

import (
	"bytes"
	"crypto/sha256"
	"encoding/hex"
	"encoding/json"
	"fmt"
	"image/png"
	"io"
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
	"sync"
	"time"

	"github.com/hasdev/forge-ade/core/fsutil"
)

const (
	studioIndexSchemaVersion = 2
	maxStudioVersionsKept    = 100
)

var slugSanitizeRe = regexp.MustCompile(`[^a-z0-9]+`)

// StudioStore manages Bundle-per-Artifact storage under ~/.forge-ade/studio/
// (or an explicit root directory such as <repo>/.forge/studio/).
type StudioStore struct {
	mu            sync.RWMutex
	root          string
	index         StudioIndex
	manifestCache map[string]*ArtifactManifest
	versionsCache map[string][]ArtifactVersion
}

// DefaultStudioStoreRoot returns ~/.forge-ade/studio.
func DefaultStudioStoreRoot() string {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		return filepath.Join(".", ".forge-ade", "studio")
	}
	return filepath.Join(home, ".forge-ade", "studio")
}

// NewStudioStore opens or initializes a StudioStore at root.
func NewStudioStore(root string) *StudioStore {
	if strings.TrimSpace(root) == "" {
		root = DefaultStudioStoreRoot()
	}
	return &StudioStore{
		root: root,
		index: StudioIndex{
			SchemaVersion: studioIndexSchemaVersion,
		},
		manifestCache: make(map[string]*ArtifactManifest, 32),
		versionsCache: make(map[string][]ArtifactVersion, 32),
	}
}

// Root returns the filesystem root of the Studio v2 store.
func (s *StudioStore) Root() string {
	return s.root
}

// Init ensures directories exist, loads index.json (rebuilding if missing),
// and runs non-destructive legacy migration once.
func (s *StudioStore) Init(legacyArtifactsDir string) error {
	s.mu.Lock()
	defer s.mu.Unlock()

	if err := os.MkdirAll(filepath.Join(s.root, "artifacts"), 0o755); err != nil {
		return err
	}
	if err := s.loadIndexLocked(); err != nil {
		_ = s.rebuildIndexLocked()
	}
	if !s.index.MigratedLegacyV1 && legacyArtifactsDir != "" {
		_ = s.migrateLegacyLocked(legacyArtifactsDir)
		s.index.MigratedLegacyV1 = true
		s.index.UpdatedAt = time.Now()
		_ = s.saveIndexLocked()
	}
	return nil
}

// Index returns a snapshot of the fast metadata index.
func (s *StudioStore) Index() StudioIndex {
	s.mu.RLock()
	defer s.mu.RUnlock()
	cp := s.index
	cp.Artifacts = make([]StudioIndexEntry, len(s.index.Artifacts))
	copy(cp.Artifacts, s.index.Artifacts)
	return cp
}

// List returns index entries filtered by kind (empty = all), starredOnly, and query,
// sorted by newest UpdatedAt first.
func (s *StudioStore) List(kind ArtifactKind, starredOnly bool, query string) []StudioIndexEntry {
	s.mu.RLock()
	defer s.mu.RUnlock()

	q := strings.ToLower(strings.TrimSpace(query))
	out := make([]StudioIndexEntry, 0, len(s.index.Artifacts))
	for _, e := range s.index.Artifacts {
		if kind != "" && e.Kind != kind {
			continue
		}
		if starredOnly && !e.Starred {
			continue
		}
		if q != "" && !indexEntryMatches(e, q) {
			continue
		}
		out = append(out, e)
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].UpdatedAt.After(out[j].UpdatedAt)
	})
	return out
}

func indexEntryMatches(e StudioIndexEntry, q string) bool {
	if strings.Contains(strings.ToLower(e.Title), q) ||
		strings.Contains(strings.ToLower(e.Slug), q) ||
		strings.Contains(strings.ToLower(string(e.Kind)), q) ||
		strings.Contains(strings.ToLower(e.PromptSummary), q) {
		return true
	}
	for _, tag := range e.Tags {
		if strings.Contains(strings.ToLower(tag), q) {
			return true
		}
	}
	return false
}

// ArtifactDir returns the absolute bundle directory for id.
func (s *StudioStore) ArtifactDir(id string) string {
	return filepath.Join(s.root, "artifacts", id)
}

// EntryHTMLPath returns the current/index.html path for id.
func (s *StudioStore) EntryHTMLPath(id string) string {
	return filepath.Join(s.ArtifactDir(id), "current", "index.html")
}

// ParamsPath returns the current/params.json path for id.
func (s *StudioStore) ParamsPath(id string) string {
	return filepath.Join(s.ArtifactDir(id), "current", "params.json")
}

// CoverPath returns the cover.png path for id.
func (s *StudioStore) CoverPath(id string) string {
	return filepath.Join(s.ArtifactDir(id), "cover.png")
}

// Create creates a new artifact bundle with version v1 and returns its manifest.
func (s *StudioStore) Create(title string, kind ArtifactKind, aspectRatio string, htmlOrContent []byte, thumbPNG []byte, promptSummary string, tags []string) (*ArtifactManifest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.createLocked(title, kind, aspectRatio, htmlOrContent, thumbPNG, promptSummary, tags, "")
}

func (s *StudioStore) createLocked(title string, kind ArtifactKind, aspectRatio string, content []byte, thumbPNG []byte, promptSummary string, tags []string, sourcePath string) (*ArtifactManifest, error) {
	if strings.TrimSpace(title) == "" {
		title = "Untitled " + kind.DisplayLabel()
	}
	if kind == "" {
		kind = KindHTMLArt
	}
	if aspectRatio == "" {
		if kind == KindPaint {
			aspectRatio = "1:1"
		} else {
			aspectRatio = "16:9"
		}
	}
	slug := makeStudioSlug(title)
	id := "art_" + slug
	if _, err := os.Stat(s.ArtifactDir(id)); err == nil {
		id = fmt.Sprintf("art_%s_%d", slug, time.Now().UnixNano()%100000)
	}

	dir := s.ArtifactDir(id)
	curDir := filepath.Join(dir, "current")
	v1Dir := filepath.Join(dir, "versions", "v1")
	if err := os.MkdirAll(curDir, 0o755); err != nil {
		return nil, err
	}
	if err := os.MkdirAll(v1Dir, 0o755); err != nil {
		return nil, err
	}
	if kind == KindPaint {
		_ = os.MkdirAll(filepath.Join(dir, "layers"), 0o755)
	} else {
		_ = os.MkdirAll(filepath.Join(curDir, "assets"), 0o755)
	}

	now := time.Now()
	m := &ArtifactManifest{
		ID:            id,
		Title:         title,
		Slug:          slug,
		Kind:          kind,
		Tags:          normalizeTags(tags),
		ActiveVersion: 1,
		AspectRatio:   aspectRatio,
		SourcePath:    sourcePath,
		CreatedAt:     now,
		UpdatedAt:     now,
	}
	if kind == KindPaint {
		m.Width = 1024
		m.Height = 1024
		if len(content) > 0 {
			if cfg, err := png.DecodeConfig(bytes.NewReader(content)); err == nil && cfg.Width > 0 && cfg.Height > 0 {
				m.Width = cfg.Width
				m.Height = cfg.Height
			}
		}
	} else if kind == KindMotion {
		m.FPS = 60
		m.DurationSec = 10
	} else if kind == Kind3D {
		m.FPS = 60
	}

	if kind != KindPaint && len(content) > 0 {
		_ = os.WriteFile(filepath.Join(curDir, "index.html"), content, 0o644)
		_ = os.WriteFile(filepath.Join(v1Dir, "index.html"), content, 0o644)
	} else if kind == KindPaint && len(content) > 0 {
		hash := sha256Hex(content)
		rel := filepath.Join("layers", "lyr_"+hash[:12]+".png")
		_ = os.WriteFile(filepath.Join(dir, rel), content, 0o644)
		m.Layers = []PaintLayerMeta{{
			ID:        "layer-1",
			Name:      "Layer 1",
			BlendMode: "normal",
			Opacity:   1.0,
			Visible:   true,
			Locked:    false,
			File:      filepath.ToSlash(rel),
			SHA256:    hash,
		}}
	}

	if len(thumbPNG) > 0 {
		_ = os.WriteFile(filepath.Join(dir, "cover.png"), thumbPNG, 0o644)
		_ = os.WriteFile(filepath.Join(v1Dir, "thumb.png"), thumbPNG, 0o644)
	} else if kind == KindPaint && len(content) > 0 {
		_ = os.WriteFile(filepath.Join(dir, "cover.png"), content, 0o644)
		_ = os.WriteFile(filepath.Join(v1Dir, "thumb.png"), content, 0o644)
	}

	v1 := ArtifactVersion{
		Number:        1,
		Label:         "Initial Version",
		PromptSummary: promptSummary,
		ThumbPath:     "versions/v1/thumb.png",
		Layers:        m.Layers,
		CreatedAt:     now,
	}
	if len(m.Layers) > 0 {
		v1.LayerHashes = map[string]string{}
		for _, l := range m.Layers {
			if l.SHA256 != "" {
				v1.LayerHashes[l.ID] = l.SHA256
			}
		}
	}
	_ = writeJSONFile(filepath.Join(v1Dir, "meta.json"), v1)

	m.SizeBytes = computeDirSize(dir)
	if err := writeJSONFile(filepath.Join(dir, "artifact.json"), m); err != nil {
		return nil, err
	}
	s.cachePutManifestLocked(m)
	s.invalidateVersionsCacheLocked(m.ID)
	s.upsertIndexEntryLocked(m, promptSummary)
	_ = s.saveIndexLocked()
	return cloneManifest(m), nil
}

func cloneManifest(m *ArtifactManifest) *ArtifactManifest {
	if m == nil {
		return nil
	}
	cp := *m
	if len(m.Tags) > 0 {
		cp.Tags = append([]string(nil), m.Tags...)
	}
	if len(m.Layers) > 0 {
		cp.Layers = append([]PaintLayerMeta(nil), m.Layers...)
	}
	if len(m.Params) > 0 {
		cp.Params = append([]StudioParamDef(nil), m.Params...)
	}
	return &cp
}

func (s *StudioStore) cachePutManifestLocked(m *ArtifactManifest) {
	if m == nil {
		return
	}
	if s.manifestCache == nil {
		s.manifestCache = make(map[string]*ArtifactManifest, 32)
	}
	s.manifestCache[m.ID] = cloneManifest(m)
}

func (s *StudioStore) invalidateVersionsCacheLocked(id string) {
	if s.versionsCache != nil {
		delete(s.versionsCache, id)
	}
}

// Get returns the manifest for id, serving from the in-memory cache when warm
// so 60fps UI frames avoid disk I/O and JSON unmarshaling.
func (s *StudioStore) Get(id string) (*ArtifactManifest, error) {
	s.mu.RLock()
	if s.manifestCache != nil {
		if m, ok := s.manifestCache[id]; ok {
			cp := cloneManifest(m)
			s.mu.RUnlock()
			return cp, nil
		}
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.manifestCache != nil {
		if m, ok := s.manifestCache[id]; ok {
			return cloneManifest(m), nil
		}
	}
	m, err := s.getLocked(id)
	if err != nil {
		return nil, err
	}
	s.cachePutManifestLocked(m)
	return cloneManifest(m), nil
}

func (s *StudioStore) getLocked(id string) (*ArtifactManifest, error) {
	if s.manifestCache != nil {
		if m, ok := s.manifestCache[id]; ok {
			return cloneManifest(m), nil
		}
	}
	var m ArtifactManifest
	if err := readJSONFile(filepath.Join(s.ArtifactDir(id), "artifact.json"), &m); err != nil {
		return nil, err
	}
	return &m, nil
}

// UpdateManifest updates metadata fields (title, tags, starred, aspect ratio, params) on disk.
func (s *StudioStore) UpdateManifest(m *ArtifactManifest) error {
	if m == nil {
		return fmt.Errorf("manifest is nil")
	}
	s.mu.Lock()
	defer s.mu.Unlock()
	m.Tags = normalizeTags(m.Tags)
	m.UpdatedAt = time.Now()
	m.SizeBytes = computeDirSize(s.ArtifactDir(m.ID))
	if err := writeJSONFile(filepath.Join(s.ArtifactDir(m.ID), "artifact.json"), m); err != nil {
		return err
	}
	s.cachePutManifestLocked(m)
	s.upsertIndexEntryLocked(m, s.latestPromptSummaryLocked(m.ID, m.ActiveVersion))
	return s.saveIndexLocked()
}

// Delete removes an artifact bundle from disk and index.json.
func (s *StudioStore) Delete(id string) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	if err := os.RemoveAll(s.ArtifactDir(id)); err != nil {
		return err
	}
	if s.manifestCache != nil {
		delete(s.manifestCache, id)
	}
	s.invalidateVersionsCacheLocked(id)
	filtered := make([]StudioIndexEntry, 0, len(s.index.Artifacts))
	for _, e := range s.index.Artifacts {
		if e.ID != id {
			filtered = append(filtered, e)
		}
	}
	s.index.Artifacts = filtered
	s.index.UpdatedAt = time.Now()
	return s.saveIndexLocked()
}

// ListVersions returns all immutable version snapshots for id, newest first.
// Cached in memory per artifact ID and invalidated on version mutations.
func (s *StudioStore) ListVersions(id string) ([]ArtifactVersion, error) {
	s.mu.RLock()
	if s.versionsCache != nil {
		if cached, ok := s.versionsCache[id]; ok {
			cp := make([]ArtifactVersion, len(cached))
			copy(cp, cached)
			s.mu.RUnlock()
			return cp, nil
		}
	}
	s.mu.RUnlock()

	s.mu.Lock()
	defer s.mu.Unlock()
	if s.versionsCache != nil {
		if cached, ok := s.versionsCache[id]; ok {
			cp := make([]ArtifactVersion, len(cached))
			copy(cp, cached)
			return cp, nil
		}
	}
	out, err := s.listVersionsLocked(id)
	if err != nil {
		return nil, err
	}
	if s.versionsCache == nil {
		s.versionsCache = make(map[string][]ArtifactVersion, 32)
	}
	cp := make([]ArtifactVersion, len(out))
	copy(cp, out)
	s.versionsCache[id] = cp
	return out, nil
}

func (s *StudioStore) listVersionsLocked(id string) ([]ArtifactVersion, error) {
	versDir := filepath.Join(s.ArtifactDir(id), "versions")
	entries, err := os.ReadDir(versDir)
	if err != nil {
		if os.IsNotExist(err) {
			return nil, nil
		}
		return nil, err
	}
	out := make([]ArtifactVersion, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() || !strings.HasPrefix(e.Name(), "v") {
			continue
		}
		var v ArtifactVersion
		if err := readJSONFile(filepath.Join(versDir, e.Name(), "meta.json"), &v); err == nil {
			out = append(out, v)
		}
	}
	sort.Slice(out, func(i, j int) bool {
		return out[i].Number > out[j].Number
	})
	return out, nil
}

// CreateVersion freezes the current state into a new immutable version v(N+1).
// For HTML artifacts, htmlContent (if non-empty) replaces current/index.html.
// For Paint artifacts, layerPNGs uses SHA-256 content-addressed deduplication
// so unchanged layers occupy zero extra disk space.
func (s *StudioStore) CreateVersion(id, label, promptSummary, modelID string, htmlContent []byte, params []StudioParamDef, thumbPNG []byte, paintLayers []PaintLayerMeta, layerPNGs map[string][]byte) (*ArtifactVersion, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	m, err := s.getLocked(id)
	if err != nil {
		return nil, err
	}
	vers, _ := s.listVersionsLocked(id)
	nextNum := m.ActiveVersion + 1
	for _, v := range vers {
		if v.Number >= nextNum {
			nextNum = v.Number + 1
		}
	}

	dir := s.ArtifactDir(id)
	curDir := filepath.Join(dir, "current")
	vDir := filepath.Join(dir, "versions", fmt.Sprintf("v%d", nextNum))
	if err := os.MkdirAll(vDir, 0o755); err != nil {
		return nil, err
	}

	if m.Kind != KindPaint {
		if len(htmlContent) > 0 {
			_ = os.MkdirAll(curDir, 0o755)
			_ = os.WriteFile(filepath.Join(curDir, "index.html"), htmlContent, 0o644)
			_ = os.WriteFile(filepath.Join(vDir, "index.html"), htmlContent, 0o644)
		} else if existing, err := os.ReadFile(filepath.Join(curDir, "index.html")); err == nil {
			_ = os.WriteFile(filepath.Join(vDir, "index.html"), existing, 0o644)
		}
		if params != nil {
			m.Params = params
			_ = writeJSONFile(filepath.Join(curDir, "params.json"), params)
			_ = writeJSONFile(filepath.Join(vDir, "params.json"), params)
		} else if existingParams, err := os.ReadFile(filepath.Join(curDir, "params.json")); err == nil {
			_ = os.WriteFile(filepath.Join(vDir, "params.json"), existingParams, 0o644)
		}
	} else {
		layersDir := filepath.Join(dir, "layers")
		_ = os.MkdirAll(layersDir, 0o755)
		hashes := map[string]string{}
		for i := range paintLayers {
			raw := layerPNGs[paintLayers[i].ID]
			if len(raw) > 0 {
				h := sha256Hex(raw)
				rel := filepath.Join("layers", "sha_"+h[:16]+".png")
				abs := filepath.Join(dir, rel)
				if _, err := os.Stat(abs); os.IsNotExist(err) {
					_ = os.WriteFile(abs, raw, 0o644)
				}
				paintLayers[i].File = filepath.ToSlash(rel)
				paintLayers[i].SHA256 = h
				hashes[paintLayers[i].ID] = h
			} else if paintLayers[i].SHA256 != "" {
				hashes[paintLayers[i].ID] = paintLayers[i].SHA256
			}
		}
		if len(paintLayers) > 0 {
			m.Layers = paintLayers
		}
	}

	if len(thumbPNG) > 0 {
		_ = os.WriteFile(filepath.Join(dir, "cover.png"), thumbPNG, 0o644)
		_ = os.WriteFile(filepath.Join(vDir, "thumb.png"), thumbPNG, 0o644)
	}

	if strings.TrimSpace(label) == "" {
		label = fmt.Sprintf("Revision v%d", nextNum)
	}
	v := ArtifactVersion{
		Number:        nextNum,
		Label:         label,
		PromptSummary: promptSummary,
		ModelID:       modelID,
		ParentVersion: m.ActiveVersion,
		ThumbPath:     fmt.Sprintf("versions/v%d/thumb.png", nextNum),
		Layers:        m.Layers,
		CreatedAt:     time.Now(),
	}
	if len(m.Layers) > 0 {
		v.LayerHashes = map[string]string{}
		for _, l := range m.Layers {
			if l.SHA256 != "" {
				v.LayerHashes[l.ID] = l.SHA256
			}
		}
	}
	if err := writeJSONFile(filepath.Join(vDir, "meta.json"), v); err != nil {
		return nil, err
	}

	m.ActiveVersion = nextNum
	m.UpdatedAt = time.Now()
	m.SizeBytes = computeDirSize(dir)
	if err := writeJSONFile(filepath.Join(dir, "artifact.json"), m); err != nil {
		return nil, err
	}
	s.cachePutManifestLocked(m)
	s.invalidateVersionsCacheLocked(id)
	s.upsertIndexEntryLocked(m, promptSummary)
	_ = s.saveIndexLocked()
	return &v, nil
}

// RestoreVersion sets active_version to versionNum and restores current/ files
// without deleting newer versions from versions/.
func (s *StudioStore) RestoreVersion(id string, versionNum int) (*ArtifactManifest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	m, err := s.getLocked(id)
	if err != nil {
		return nil, err
	}
	dir := s.ArtifactDir(id)
	vDir := filepath.Join(dir, "versions", fmt.Sprintf("v%d", versionNum))
	var v ArtifactVersion
	if err := readJSONFile(filepath.Join(vDir, "meta.json"), &v); err != nil {
		return nil, fmt.Errorf("version v%d not found: %w", versionNum, err)
	}

	if m.Kind != KindPaint {
		curDir := filepath.Join(dir, "current")
		_ = os.MkdirAll(curDir, 0o755)
		if err := copyFileIfExists(filepath.Join(vDir, "index.html"), filepath.Join(curDir, "index.html")); err != nil {
			return nil, err
		}
		_ = copyFileIfExists(filepath.Join(vDir, "params.json"), filepath.Join(curDir, "params.json"))
		var params []StudioParamDef
		if err := readJSONFile(filepath.Join(vDir, "params.json"), &params); err == nil {
			m.Params = params
		}
	} else if len(v.Layers) > 0 {
		m.Layers = v.Layers
	}

	_ = copyFileIfExists(filepath.Join(vDir, "thumb.png"), filepath.Join(dir, "cover.png"))

	m.ActiveVersion = versionNum
	m.UpdatedAt = time.Now()
	if err := writeJSONFile(filepath.Join(dir, "artifact.json"), m); err != nil {
		return nil, err
	}
	s.cachePutManifestLocked(m)
	s.upsertIndexEntryLocked(m, v.PromptSummary)
	_ = s.saveIndexLocked()
	return cloneManifest(m), nil
}

// BranchFromVersion creates a brand-new artifact bundle seeded from versionNum of id.
func (s *StudioStore) BranchFromVersion(id string, versionNum int, newTitle string) (*ArtifactManifest, error) {
	s.mu.Lock()
	defer s.mu.Unlock()

	src, err := s.getLocked(id)
	if err != nil {
		return nil, err
	}
	srcDir := s.ArtifactDir(id)
	vDir := filepath.Join(srcDir, "versions", fmt.Sprintf("v%d", versionNum))
	var v ArtifactVersion
	if err := readJSONFile(filepath.Join(vDir, "meta.json"), &v); err != nil {
		return nil, fmt.Errorf("version v%d not found: %w", versionNum, err)
	}

	if strings.TrimSpace(newTitle) == "" {
		newTitle = fmt.Sprintf("%s (Branch v%d)", src.Title, versionNum)
	}
	var content []byte
	if src.Kind != KindPaint {
		content, _ = os.ReadFile(filepath.Join(vDir, "index.html"))
	} else if len(v.Layers) > 0 {
		content, _ = os.ReadFile(filepath.Join(srcDir, v.Layers[0].File))
	}
	thumb, _ := os.ReadFile(filepath.Join(vDir, "thumb.png"))
	return s.createLocked(newTitle, src.Kind, src.AspectRatio, content, thumb, v.PromptSummary, src.Tags, "")
}

// SaveParams writes current/params.json and updates manifest.Params.
func (s *StudioStore) SaveParams(id string, params []StudioParamDef) error {
	s.mu.Lock()
	defer s.mu.Unlock()
	m, err := s.getLocked(id)
	if err != nil {
		return err
	}
	curDir := filepath.Join(s.ArtifactDir(id), "current")
	_ = os.MkdirAll(curDir, 0o755)
	if err := writeJSONFile(filepath.Join(curDir, "params.json"), params); err != nil {
		return err
	}
	m.Params = params
	m.UpdatedAt = time.Now()
	if err := writeJSONFile(filepath.Join(s.ArtifactDir(id), "artifact.json"), m); err != nil {
		return err
	}
	s.cachePutManifestLocked(m)
	s.upsertIndexEntryLocked(m, s.latestPromptSummaryLocked(id, m.ActiveVersion))
	return s.saveIndexLocked()
}

// ReadParams loads current/params.json for id.
func (s *StudioStore) ReadParams(id string) ([]StudioParamDef, error) {
	s.mu.RLock()
	defer s.mu.RUnlock()
	var params []StudioParamDef
	if err := readJSONFile(filepath.Join(s.ArtifactDir(id), "current", "params.json"), &params); err != nil {
		return nil, err
	}
	return params, nil
}

// UpdateCoverPNG writes cover.png and versions/v<verNum>/thumb.png and updates index.json.
func (s *StudioStore) UpdateCoverPNG(id string, verNum int, pngBytes []byte) error {
	if len(pngBytes) == 0 {
		return fmt.Errorf("pngBytes is empty")
	}
	s.mu.Lock()
	defer s.mu.Unlock()

	m, err := s.getLocked(id)
	if err != nil {
		return err
	}
	dir := s.ArtifactDir(id)
	if err := fsutil.WriteFileAtomic(filepath.Join(dir, "cover.png"), pngBytes, 0o644); err != nil {
		return err
	}
	if verNum <= 0 {
		verNum = m.ActiveVersion
	}
	vDir := filepath.Join(dir, "versions", fmt.Sprintf("v%d", verNum))
	if err := os.MkdirAll(vDir, 0o755); err == nil {
		_ = fsutil.WriteFileAtomic(filepath.Join(vDir, "thumb.png"), pngBytes, 0o644)
	}
	m.SizeBytes = computeDirSize(dir)
	m.UpdatedAt = time.Now()
	_ = writeJSONFile(filepath.Join(dir, "artifact.json"), m)
	s.cachePutManifestLocked(m)
	s.upsertIndexEntryLocked(m, s.latestPromptSummaryLocked(id, m.ActiveVersion))
	return s.saveIndexLocked()
}

// RebuildIndex rescans artifacts/*/artifact.json and writes a fresh index.json.
func (s *StudioStore) RebuildIndex() error {
	s.mu.Lock()
	defer s.mu.Unlock()
	return s.rebuildIndexLocked()
}

func (s *StudioStore) rebuildIndexLocked() error {
	if s.manifestCache != nil {
		clear(s.manifestCache)
	}
	if s.versionsCache != nil {
		clear(s.versionsCache)
	}
	artsDir := filepath.Join(s.root, "artifacts")
	entries, err := os.ReadDir(artsDir)
	if err != nil {
		if os.IsNotExist(err) {
			s.index.Artifacts = nil
			return s.saveIndexLocked()
		}
		return err
	}
	list := make([]StudioIndexEntry, 0, len(entries))
	for _, e := range entries {
		if !e.IsDir() {
			continue
		}
		var m ArtifactManifest
		if err := readJSONFile(filepath.Join(artsDir, e.Name(), "artifact.json"), &m); err != nil {
			continue
		}
		list = append(list, s.manifestToIndexEntry(&m, s.latestPromptSummaryLocked(m.ID, m.ActiveVersion)))
	}
	s.index.SchemaVersion = studioIndexSchemaVersion
	s.index.Artifacts = list
	s.index.UpdatedAt = time.Now()
	return s.saveIndexLocked()
}

func (s *StudioStore) loadIndexLocked() error {
	return readJSONFile(filepath.Join(s.root, "index.json"), &s.index)
}

func (s *StudioStore) saveIndexLocked() error {
	if err := os.MkdirAll(s.root, 0o755); err != nil {
		return err
	}
	s.index.SchemaVersion = studioIndexSchemaVersion
	return writeJSONFile(filepath.Join(s.root, "index.json"), &s.index)
}

func (s *StudioStore) latestPromptSummaryLocked(id string, ver int) string {
	var v ArtifactVersion
	if err := readJSONFile(filepath.Join(s.ArtifactDir(id), "versions", fmt.Sprintf("v%d", ver), "meta.json"), &v); err == nil {
		return v.PromptSummary
	}
	return ""
}

func (s *StudioStore) manifestToIndexEntry(m *ArtifactManifest, promptSummary string) StudioIndexEntry {
	cover := ""
	cp := filepath.Join(s.ArtifactDir(m.ID), "cover.png")
	if _, err := os.Stat(cp); err == nil {
		cover = cp
	}
	return StudioIndexEntry{
		ID:            m.ID,
		Title:         m.Title,
		Slug:          m.Slug,
		Kind:          m.Kind,
		Tags:          m.Tags,
		Starred:       m.Starred,
		ActiveVersion: m.ActiveVersion,
		AspectRatio:   m.AspectRatio,
		Width:         m.Width,
		Height:        m.Height,
		SizeBytes:     m.SizeBytes,
		PromptSummary: promptSummary,
		CoverPath:     cover,
		CreatedAt:     m.CreatedAt,
		UpdatedAt:     m.UpdatedAt,
	}
}

func (s *StudioStore) upsertIndexEntryLocked(m *ArtifactManifest, promptSummary string) {
	entry := s.manifestToIndexEntry(m, promptSummary)
	for i := range s.index.Artifacts {
		if s.index.Artifacts[i].ID == m.ID {
			s.index.Artifacts[i] = entry
			s.index.UpdatedAt = time.Now()
			return
		}
	}
	s.index.Artifacts = append(s.index.Artifacts, entry)
	s.index.UpdatedAt = time.Now()
}

func makeStudioSlug(title string) string {
	s := strings.ToLower(strings.TrimSpace(title))
	s = strings.TrimSuffix(s, filepath.Ext(s))
	s = slugSanitizeRe.ReplaceAllString(s, "-")
	s = strings.Trim(s, "-")
	if s == "" {
		return "artifact"
	}
	if len(s) > 40 {
		s = strings.Trim(s[:40], "-")
	}
	return s
}

func normalizeTags(tags []string) []string {
	if len(tags) == 0 {
		return nil
	}
	seen := map[string]bool{}
	out := make([]string, 0, len(tags))
	for _, t := range tags {
		c := strings.TrimPrefix(strings.ToLower(strings.TrimSpace(t)), "#")
		if c == "" || seen[c] {
			continue
		}
		seen[c] = true
		out = append(out, c)
	}
	return out
}

func sha256Hex(data []byte) string {
	sum := sha256.Sum256(data)
	return hex.EncodeToString(sum[:])
}

func computeDirSize(dir string) int64 {
	var total int64
	_ = filepath.WalkDir(dir, func(_ string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if fi, err := d.Info(); err == nil {
			total += fi.Size()
		}
		return nil
	})
	return total
}

func readJSONFile(path string, dst any) error {
	b, err := os.ReadFile(path)
	if err != nil {
		return err
	}
	return json.Unmarshal(b, dst)
}

func writeJSONFile(path string, val any) error {
	b, err := json.MarshalIndent(val, "", "  ")
	if err != nil {
		return err
	}
	return fsutil.WriteFileAtomic(path, b, 0o644)
}

func copyFileIfExists(src, dst string) error {
	in, err := os.Open(src)
	if err != nil {
		return err
	}
	defer in.Close()
	if err := os.MkdirAll(filepath.Dir(dst), 0o755); err != nil {
		return err
	}
	out, err := os.Create(dst)
	if err != nil {
		return err
	}
	defer out.Close()
	_, err = io.Copy(out, in)
	return err
}
