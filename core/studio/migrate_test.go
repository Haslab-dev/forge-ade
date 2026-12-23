package studio

import (
	"os"
	"path/filepath"
	"testing"
)

func TestLegacyArtifactsNonDestructiveMigration(t *testing.T) {
	legacy := t.TempDir()
	storeRoot := t.TempDir()

	files := map[string]string{
		"images/paint-test.png":        "PNGDATA",
		"3d/scene3d-villa-tebing.html": "<html><script>new THREE.WebGLRenderer()</script></html>",
		"slides/deck-product.html":     `<html><div data-slide="1"></div></html>`,
		"motion/launch-anim.html":      `<html><script>requestAnimationFrame(()=>{}); gsap.to()</script></html>`,
		"misc/generative-shader.html":  `<html><canvas id="c"></canvas></html>`,
	}
	for rel, body := range files {
		p := filepath.Join(legacy, rel)
		if err := os.MkdirAll(filepath.Dir(p), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(p, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	store := NewStudioStore(storeRoot)
	if err := store.Init(legacy); err != nil {
		t.Fatalf("Init with migration failed: %v", err)
	}
	idx := store.Index()
	if !idx.MigratedLegacyV1 {
		t.Fatal("expected migrated_legacy_v1=true")
	}
	if len(idx.Artifacts) != 5 {
		t.Fatalf("expected 5 migrated artifacts, got %d", len(idx.Artifacts))
	}

	seenKinds := map[ArtifactKind]int{}
	for _, a := range idx.Artifacts {
		seenKinds[a.Kind]++
	}
	for _, k := range []ArtifactKind{KindPaint, Kind3D, KindSlides, KindMotion, KindHTMLArt} {
		if seenKinds[k] != 1 {
			t.Fatalf("expected 1 artifact of kind %s, got %d (all: %+v)", k, seenKinds[k], seenKinds)
		}
	}

	// Verify non-destructive: every original source file still exists intact.
	for rel, body := range files {
		raw, err := os.ReadFile(filepath.Join(legacy, rel))
		if err != nil {
			t.Fatalf("legacy file %s was removed or unreadable: %v", rel, err)
		}
		if string(raw) != body {
			t.Fatalf("legacy file %s was modified", rel)
		}
	}

	// Re-running Init must NOT duplicate migrated artifacts.
	store2 := NewStudioStore(storeRoot)
	if err := store2.Init(legacy); err != nil {
		t.Fatalf("second Init failed: %v", err)
	}
	if len(store2.Index().Artifacts) != 5 {
		t.Fatalf("expected 5 artifacts after idempotent re-init, got %d", len(store2.Index().Artifacts))
	}
}
