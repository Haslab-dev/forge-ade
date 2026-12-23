package studio

import (
	"strings"
	"testing"
)

func TestLintMotionHTML(t *testing.T) {
	bad := `<html><body><script>
const tl = gsap.timeline({ repeat: -1 });
const x = Math.random() * 100;
const now = Date.now();
tl.from('.card', { scale: 0, ease: "linear", duration: 0.5 });
</script></body></html>`

	issues := LintMotionHTML(bad)
	errs, warns := CountMotionIssues(issues)
	if errs != 3 {
		t.Fatalf("expected 3 errors (repeat:-1, Math.random, Date.now), got %d (%+v)", errs, issues)
	}
	if warns != 3 {
		t.Fatalf("expected 3 warnings (scale:0, linear ease, no seek hook), got %d (%+v)", warns, issues)
	}

	good := `<html><body><script>
const tl = gsap.timeline({ paused: true });
const rng = window.ForgeMotion.prng(42);
window.ForgeMotion.rise(tl, '.title', { at: 0.3, duration: 2.0, exit: true });
window.forgeStudio.onSeek((t) => tl.seek(t));
</script></body></html>`
	goodIssues := LintMotionHTML(good)
	if len(goodIssues) != 0 {
		t.Fatalf("expected 0 issues for clean deterministic motion HTML, got %+v", goodIssues)
	}
}

func TestInjectMotionRuntime(t *testing.T) {
	raw := []byte("<html><head><title>Motion</title></head><body><h1>Hi</h1></body></html>")
	out := InjectMotionRuntime(raw, []StudioParamDef{{Key: "tempo", Value: 1.0}})
	s := string(out)
	for _, want := range []string{"window.forgeStudio", "g.ForgeMotion = FM", "preserveDrawingBuffer: true", "forge-motion-css"} {
		if !strings.Contains(s, want) {
			t.Fatalf("expected %q inside injected motion runtime", want)
		}
	}
	// Idempotent
	if string(InjectMotionRuntime(out, nil)) != s {
		t.Fatal("InjectMotionRuntime must be idempotent")
	}
}
