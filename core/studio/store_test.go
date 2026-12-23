package studio

import (
	"os"
	"path/filepath"
	"testing"
)

func TestStudioStoreCRUDAndVersioning(t *testing.T) {
	dir := t.TempDir()
	store := NewStudioStore(dir)
	if err := store.Init(""); err != nil {
		t.Fatalf("Init failed: %v", err)
	}

	m, err := store.Create(
		"Cliffside Villa",
		Kind3D,
		"16:9",
		[]byte("<html><head></head><body>v1</body></html>"),
		[]byte("png-v1"),
		"Initial wireframe cliffside",
		[]string{"#threejs", "architecture"},
	)
	if err != nil {
		t.Fatalf("Create failed: %v", err)
	}
	if m.ActiveVersion != 1 || m.Kind != Kind3D {
		t.Fatalf("unexpected manifest: %+v", m)
	}

	// Create v2 and v3
	params := []StudioParamDef{{Key: "sunElevation", Label: "Sun", Group: "Lighting", Type: "number", Value: 0.6, Min: 0, Max: 1, Step: 0.05}}
	v2, err := store.CreateVersion(m.ID, "Added Infinity Pool", "pool update", "gemini-helium", []byte("<html><body>v2</body></html>"), params, []byte("png-v2"), nil, nil)
	if err != nil || v2.Number != 2 {
		t.Fatalf("CreateVersion v2 failed: %v %+v", err, v2)
	}
	v3, err := store.CreateVersion(m.ID, "Golden Hour Cliffside", "sunset light", "gemini-helium", []byte("<html><body>v3</body></html>"), params, []byte("png-v3"), nil, nil)
	if err != nil || v3.Number != 3 {
		t.Fatalf("CreateVersion v3 failed: %v %+v", err, v3)
	}

	// RestoreVersion must NOT delete newer versions
	restored, err := store.RestoreVersion(m.ID, 1)
	if err != nil {
		t.Fatalf("RestoreVersion failed: %v", err)
	}
	if restored.ActiveVersion != 1 {
		t.Fatalf("expected active_version=1, got %d", restored.ActiveVersion)
	}
	vers, err := store.ListVersions(m.ID)
	if err != nil || len(vers) != 3 {
		t.Fatalf("expected all 3 versions preserved, got len=%d err=%v", len(vers), err)
	}
	body, _ := os.ReadFile(store.EntryHTMLPath(m.ID))
	if string(body) != "<html><head></head><body>v1</body></html>" {
		t.Fatalf("expected restored v1 HTML, got %q", string(body))
	}

	// BranchFromVersion creates an independent artifact
	branch, err := store.BranchFromVersion(m.ID, 2, "Villa Pool Branch")
	if err != nil {
		t.Fatalf("BranchFromVersion failed: %v", err)
	}
	if branch.ID == m.ID || branch.Title != "Villa Pool Branch" {
		t.Fatalf("unexpected branch manifest: %+v", branch)
	}

	// Semantic search across title, tags, and prompt summary
	if hits := store.List("", false, "villa"); len(hits) != 2 {
		t.Fatalf("expected 2 villa hits, got %d", len(hits))
	}
	if hits := store.List(Kind3D, false, "architecture"); len(hits) != 2 {
		t.Fatalf("expected 2 architecture hits, got %d", len(hits))
	}
	if hits := store.List("", false, "pool update"); len(hits) != 1 {
		t.Fatalf("expected 1 prompt summary hit, got %d", len(hits))
	}

	// Verify Paint SHA-256 content-addressed layer deduplication
	paintM, err := store.Create("Cel Portrait", KindPaint, "1:1", []byte("same-layer-bytes"), []byte("cover"), "study", []string{"anime"})
	if err != nil {
		t.Fatalf("Create paint failed: %v", err)
	}
	layers := []PaintLayerMeta{{ID: "lyr_1", Name: "Lineart", BlendMode: "normal", Opacity: 1, Visible: true, Locked: true}}
	pngMap := map[string][]byte{"lyr_1": []byte("same-layer-bytes")}
	if _, err := store.CreateVersion(paintM.ID, "V2", "dup", "", nil, nil, []byte("cover2"), layers, pngMap); err != nil {
		t.Fatalf("CreateVersion paint v2 failed: %v", err)
	}
	if _, err := store.CreateVersion(paintM.ID, "V3", "dup", "", nil, nil, []byte("cover3"), layers, pngMap); err != nil {
		t.Fatalf("CreateVersion paint v3 failed: %v", err)
	}
	layerFiles, _ := os.ReadDir(filepath.Join(store.ArtifactDir(paintM.ID), "layers"))
	shaCount := 0
	for _, f := range layerFiles {
		if len(f.Name()) > 4 && f.Name()[:4] == "sha_" {
			shaCount++
		}
	}
	if shaCount != 1 {
		t.Fatalf("expected 1 deduplicated sha_ layer file, got %d", shaCount)
	}

	// Delete artifact
	if err := store.Delete(branch.ID); err != nil {
		t.Fatalf("Delete failed: %v", err)
	}
	if hits := store.List("", false, "Pool Branch"); len(hits) != 0 {
		t.Fatalf("expected deleted branch gone, got %d", len(hits))
	}
}

func TestStudioShimInjection(t *testing.T) {
	html := []byte("<html><head><title>Demo</title></head><body><canvas></canvas></body></html>")
	out := InjectStudioShim(html, []StudioParamDef{{Key: "speed", Value: 1.5}})
	s := string(out)
	for _, want := range []string{"window.forgeStudio", "preserveDrawingBuffer: true", "window.__STUDIO_PARAMS__", `"speed":1.5`} {
		if !containsStr(s, want) {
			t.Fatalf("expected injected shim to contain %q", want)
		}
	}
	// Idempotent
	out2 := InjectStudioShim(out, nil)
	if string(out2) != s {
		t.Fatal("InjectStudioShim should be idempotent")
	}
}

func containsStr(s, sub string) bool {
	return len(sub) > 0 && len(s) >= len(sub) && indexOf(s, sub) >= 0
}

func indexOf(s, sub string) int {
	for i := 0; i+len(sub) <= len(s); i++ {
		if s[i:i+len(sub)] == sub {
			return i
		}
	}
	return -1
}
