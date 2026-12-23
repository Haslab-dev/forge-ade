package studio

import (
	"os"
	"path/filepath"
	"strings"
)

// DetectHTMLArtifactKind applies lightweight content + filename heuristics
// to classify HTML files into Kind3D, KindSlides, KindMotion, or KindHTMLArt.
func DetectHTMLArtifactKind(filename string, content []byte) ArtifactKind {
	lowerName := strings.ToLower(filename)
	lower := strings.ToLower(string(content))

	// Check filename prefixes first for high confidence.
	if strings.HasPrefix(lowerName, "scene3d-") || strings.HasPrefix(lowerName, "3d-") {
		return Kind3D
	}
	if strings.HasPrefix(lowerName, "slides-") || strings.HasPrefix(lowerName, "deck-") {
		return KindSlides
	}
	if strings.HasPrefix(lowerName, "motion-") {
		return KindMotion
	}

	// Content heuristics matching CR-FORGE-STUDIO-2026-03 §2.3.
	if strings.Contains(lower, "three.js") || strings.Contains(lower, "three.") ||
		strings.Contains(lower, "babylon.") || strings.Contains(lower, "webglrenderer") {
		return Kind3D
	}
	if strings.Contains(lower, "reveal.js") || strings.Contains(lower, "data-slide") ||
		strings.Contains(lower, "showslide(") || strings.Contains(lower, "class=\"slide") {
		return KindSlides
	}
	if strings.Contains(lower, "requestanimationframe") &&
		(strings.Contains(lower, "gsap") || strings.Contains(lower, "timeline") || strings.Contains(lower, "keyframe")) {
		return KindMotion
	}
	return KindHTMLArt
}

// MigrateLegacyArtifacts performs a non-destructive copy-only migration from
// legacy ~/.forge-ade/artifacts/ into the Studio v2 bundle store.
// Source files are never deleted or modified.
func (s *StudioStore) MigrateLegacyArtifacts(legacyDir string) (int, error) {
	s.mu.Lock()
	defer s.mu.Unlock()
	count := s.migrateLegacyLocked(legacyDir)
	s.index.MigratedLegacyV1 = true
	_ = s.saveIndexLocked()
	return count, nil
}

func (s *StudioStore) migrateLegacyLocked(legacyDir string) int {
	if legacyDir == "" {
		return 0
	}
	if _, err := os.Stat(legacyDir); err != nil {
		return 0
	}

	existingSources := map[string]bool{}
	for _, e := range s.index.Artifacts {
		if m, err := s.getLocked(e.ID); err == nil && m.SourcePath != "" {
			existingSources[m.SourcePath] = true
		}
	}

	migrated := 0
	_ = filepath.WalkDir(legacyDir, func(path string, d os.DirEntry, err error) error {
		if err != nil || d.IsDir() {
			return nil
		}
		if existingSources[path] {
			return nil
		}
		ext := strings.ToLower(filepath.Ext(d.Name()))
		switch ext {
		case ".png":
			raw, err := os.ReadFile(path)
			if err != nil || len(raw) == 0 {
				return nil
			}
			title := strings.TrimSuffix(d.Name(), ext)
			tags := []string{"migrated", "paint"}
			if _, err := s.createLocked(title, KindPaint, "1:1", raw, raw, "Migrated from legacy artifacts", tags, path); err == nil {
				migrated++
			}
		case ".html", ".htm":
			raw, err := os.ReadFile(path)
			if err != nil || len(raw) == 0 {
				return nil
			}
			kind := DetectHTMLArtifactKind(d.Name(), raw)
			title := d.Name()
			tags := []string{"migrated", string(kind)}
			if _, err := s.createLocked(title, kind, "16:9", raw, nil, "Migrated from legacy artifacts", tags, path); err == nil {
				migrated++
			}
		}
		return nil
	})
	return migrated
}
