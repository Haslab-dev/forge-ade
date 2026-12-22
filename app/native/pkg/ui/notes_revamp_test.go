package ui

import (
	"strings"
	"testing"
	"unicode/utf8"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
)

func TestNotesRevampInlinePaneSelectableAndGrouped(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	wsDir := t.TempDir()
	eng := engine.NewEngine(t.TempDir())
	app := NewAppUI(eng, wsDir)
	defer app.Close()

	app.Agent.AddSessionNoteWithOptions("Pinned Plan", "## Langkah 1\n- Cek `config.yaml`", "accent", true)
	app.Agent.AddSessionNoteWithOptions("Catatan Lain", "Body teks biasa untuk copy", "", false)

	tc := app.ThemeMgr.Colors()
	tw := ui.NewTesterWith(func(c *ui.Context) {
		app.renderInlineNotesPane(c, tc)
	}, 360, 720, ui.TesterOptions{Dark: true})

	// Redundant second "Notes" title row was removed (drawer tab pill already says "Notes").
	for _, want := range []string{"PINNED", "OTHERS", "Pinned Plan", "Catatan Lain"} {
		if _, ok := tw.Find(want); !ok {
			t.Fatalf("expected %q in revamped inline Notes pane", want)
		}
	}

	// Verify markdown preview renders selectable text without crashing.
	twMd := ui.NewTesterWith(func(c *ui.Context) {
		app.renderSelectableNotePreview(c, tc, "test-md", "# Judul\n\nParagraf **penting** dan `kode`")
	}, 360, 240, ui.TesterOptions{Dark: true})
	if _, ok := twMd.Find("Judul"); !ok {
		t.Fatal("expected Markdown heading 'Judul' to render in selectable preview")
	}
}

func TestNotesRevampUTF8SafePreviewTruncation(t *testing.T) {
	long := strings.Repeat("halo 🎉 ", 50)
	got := truncRunes(long, 220)
	if !utf8.ValidString(got) {
		t.Fatalf("truncRunes produced invalid UTF-8 string: %q", got)
	}
	if !strings.HasSuffix(got, "…") {
		t.Fatalf("expected ellipsis suffix on truncated preview, got %q", got)
	}
}

func TestNotesRevampExpandedNoteDetailModes(t *testing.T) {
	t.Setenv("HOME", t.TempDir())
	wsDir := t.TempDir()
	eng := engine.NewEngine(t.TempDir())
	app := NewAppUI(eng, wsDir)
	defer app.Close()

	note, ok := app.Agent.AddSessionNoteWithOptions("Architecture", "# Overview\n\nDetails here", "info", true)
	if !ok {
		t.Fatal("expected note creation to succeed")
	}
	app.openExpandedNote(note)
	if app.NoteDetailMode != "preview" {
		t.Fatalf("expected existing non-empty note to open in 'preview' mode, got %q", app.NoteDetailMode)
	}

	tc := app.ThemeMgr.Colors()
	for _, mode := range []string{"preview", "edit", "split"} {
		app.NoteDetailMode = mode
		tw := ui.NewTesterWith(func(c *ui.Context) {
			app.renderExpandedNoteView(c, tc, app.Agent, note)
		}, 680, 560, ui.TesterOptions{Dark: true})
		if _, ok := tw.Find("Preview"); !ok {
			t.Fatalf("mode %q: expected Preview toggle button", mode)
		}
		if _, ok := tw.Find("Edit"); !ok {
			t.Fatalf("mode %q: expected Edit toggle button", mode)
		}
		if _, ok := tw.Find("Split"); !ok {
			t.Fatalf("mode %q: expected Split toggle button", mode)
		}
	}
}
