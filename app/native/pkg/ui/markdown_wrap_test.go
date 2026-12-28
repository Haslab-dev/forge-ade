package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
)

func TestAssistantMarkdownWrapsProseAndIsolatesTableScroll(t *testing.T) {
	dir := t.TempDir()
	eng := engine.NewEngine(dir)
	app := NewAppUI(eng, dir)
	defer app.Close()

	prose := "CONFLUENCE_USERNAME kosong sehingga hanya Jira yang terisi dan akibatnya tool Confluence kemungkinan gagal atau tidak ter-register saat spawn dilakukan."
	md := prose + "\n\n" +
		"| Server | Status | Keterangan | Path Konfigurasi | Catatan Tambahan |\n" +
		"| --- | --- | --- | --- | --- |\n" +
		"| atlassian | error | Bearer token plaintext | /Users/example/.config/mcp/atlassian.json | Sebaiknya chmod 600 dan pindah ke secret store |\n" +
		"| figmalink | ok | Ter-load dengan baik | /Users/example/.config/mcp/figmalink.json | Semua tool siap digunakan oleh agent |\n"

	const winW = 520
	tw := ui.NewTesterWith(func(c *ui.Context) {
		tc := app.ThemeMgr.Colors()
		app.setupMarkdownOptions(app.Agent, tc)
		ui.Column(c).FillWidth().Padding(16).Children(func() {
			app.renderBoundedMarkdown(c, tc, app.Agent, "wrap-test", 1, md, false)
		})
	}, winW, 600, ui.TesterOptions{Dark: true})
	tw.Frame()

	// Prose paragraph must wrap inside the container width (multi-line, no horizontal overflow).
	b, ok := tw.Find(prose)
	if !ok {
		t.Fatalf("expected prose text to render; texts=%v", tw.Texts())
	}
	if b.X < 0 || b.X+b.W > winW {
		t.Fatalf("prose overflows viewport: x=%.1f w=%.1f winW=%d", b.X, b.W, winW)
	}
	if b.H < 32 {
		t.Fatalf("expected prose to wrap onto multiple lines inside %dpx viewport, got height=%.1f (w=%.1f)", winW, b.H, b.W)
	}

	// Verify MarkdownTheme sets TableMaxColumn so wide cells wrap cleanly.
	mdTheme := app.ThemeMgr.MarkdownTheme()
	if mdTheme == nil || mdTheme.TableMaxColumn <= 0 || mdTheme.TableMaxColumn > 18 {
		t.Fatalf("expected MarkdownTheme.TableMaxColumn in (0, 18], got %+v", mdTheme)
	}
}
