package ui

// inline_ai_bar.go ports the webview's InlineAiBar: ⌘I opens a floating
// bar over the editor with quick chips, a generating state, and the
// proposed-changes Accept/Reject/Retry resolution. Also hosts Format
// Document (core/editor tooling) and the image / markdown preview panes.

import (
	"context"
	"fmt"
	"go/format"
	"os"
	"strings"
	"time"

	"github.com/Haslab-dev/RakitKode/llm"
	"github.com/egoist/mygo/ui"
	mygoeditor "github.com/egoist/mygo/ui/editor"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/hasdev/forge-ade/app/native/pkg/editor"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	coreeditor "github.com/hasdev/forge-ade/core/editor"
	"github.com/hasdev/forge-ade/core/lsp"
)

// llmMessagesFrom builds the chat messages for the inline AI call.
func llmMessagesFrom(system, user string) []llm.LLMMessage {
	return []llm.LLMMessage{
		{Role: llm.RoleSystem, Content: system},
		{Role: llm.RoleUser, Content: user},
	}
}

// newEditorTooling builds the core editor tooling (syntax/format).
func newEditorTooling(root string) *coreeditor.Tooling {
	return coreeditor.NewTooling(root)
}

// openInlineAI arms the bar over the active document's selection.
func (a *AppUI) openInlineAI() {
	if a.Editor == nil || a.InlineAI == nil {
		return
	}
	doc := a.Editor.ActiveDoc()
	if doc == nil {
		return
	}
	sel := doc.Editor.Selection()
	start, end := sel.Anchor, sel.Head
	if start > end {
		start, end = end, start
	}
	a.InlineAI.OpenForSelection(
		doc.FullPath, doc.RelativePath,
		start, end,
		func() string { return doc.Editor.Buffer.String() },
		func(s, e int, text string) {
			buf := doc.Editor.Buffer
			if s > buf.Len() {
				s = buf.Len()
			}
			if e > buf.Len() {
				e = buf.Len()
			}
			buf.Edit(mygoeditor.Edit{Start: s, End: e, Text: text})
		},
	)
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

func (a *AppUI) cancelInlineAI() {
	if a.InlineAICancel != nil {
		close(a.InlineAICancel)
		a.InlineAICancel = nil
	}
}

// renderInlineAiBar draws the floating bar; call inside the editor pane
// container so it overlays the buffer.
func (a *AppUI) renderInlineAiBar(c *ui.Context, tc theme.ThemeColors) {
	ia := a.InlineAI
	if ia == nil || !ia.Open {
		return
	}
	if c.Shortcut(0, ui.KeyEscape) {
		a.cancelInlineAI()
		ia.Close()
		return
	}
	if ia.HasProposal && (c.Shortcut(ui.Cmd, ui.KeyEnter) || c.Shortcut(ui.Ctrl, ui.KeyEnter)) {
		ia.Accept()
		return
	}

	bar := ui.Column(c).Absolute().Top(38).Left(16).Right(16).MaxWidth(520).Radius(theme.RadiusPopover).
		Background(tc.Elevated).BorderWidth(1).BorderColor(tc.FocusInputRing).
		Shadow(0, 16, 40, -16, ui.RGBA(0, 0, 0, 0.5)).Padding(10).Gap(8).Clip()
	bar.Children(func() {
		// Header: icon + title + close
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Icon(c, icons.TablerSparkles).Width(14).Height(14).TextColor(tc.Accent)
			title := "Edit with AI"
			if ia.HasProposal {
				title = "Proposed changes"
			}
			ui.Text(c, title).FontSize(12).FontWeight(600).Grow(1)
			ui.Text(c, ia.RelPath).FontSize(10).TextColor(tc.TextMuted)
			if IconButton(c, tc, icons.TablerX, 12).Clicked() {
				a.cancelInlineAI()
				ia.Close()
			}
		})

		// Generating state: spinner + elapsed + stop.
		if ia.Generating {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Spinner(c).Size(13, 13).Label("Generating")
				ui.Text(c, fmt.Sprintf("%.0fs", time.Since(ia.StartedAt).Seconds())).FontSize(11).TextColor(tc.TextMuted)
				ui.Box(c).Grow(1)
				stop := composerControlChip(c, tc, icons.TablerSquare, "Stop", "", true)
				if stop.Clicked() {
					a.cancelInlineAI()
				}
			})
		}

		// Error line.
		if ia.Error != "" {
			ui.Text(c, ia.Error).FontSize(11).TextColor(tc.Error)
		}

		// Prompt input (hidden once a proposal shows).
		if !ia.HasProposal {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				in := ui.TextInput(c, &ia.Prompt).Placeholder("Describe the edit… (⏎ to generate, Esc to close)").AutoFocus().Grow(1)
				if in.Submitted() && !ia.Generating && strings.TrimSpace(ia.Prompt) != "" {
					a.startInlineAIGenerate()
				}
			})
			// Quick chips, InlineAiBar quick actions parity.
			ui.Row(c).Gap(4).Wrap().Children(func() {
				for _, chip := range []string{"Add error handling", "Add docstring", "Refactor for clarity", "Write tests"} {
					chip := chip
					b := ui.Row(c.Key("iaq-"+chip)).Height(22).Radius(999).Padding(0, 9).AlignItems(ui.Center).
						Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
					b.Children(func() {
						ui.Text(c, chip).FontSize(10).TextColor(tc.TextMuted)
					})
					if b.Clicked() {
						ia.Prompt = chip
						a.startInlineAIGenerate()
					}
				}
			})
		}

		// CR-10: Inline AI diff hunk preview with semantic DiffDelBg / DiffAddBg bands.
		if ia.HasProposal {
			box := ui.Scroll(c.Key("ia-prop-scroll")).MaxHeight(240).Radius(theme.RadiusCardV2).
				Background(tc.CodeBackground).BorderWidth(1).BorderColor(tc.BorderSubtle).Padding(6, 0)
			box.Children(func() {
				ui.Column(c).FillWidth().Gap(1).Children(func() {
					if strings.TrimSpace(ia.OrigText) != "" {
						for li, ln := range strings.Split(ia.OrigText, "\n") {
							if li >= 40 {
								break
							}
							ui.Row(c.Key(fmt.Sprintf("ia-del-%d", li))).FillWidth().Padding(1, 10).Gap(6).Background(tc.DiffDelBg).Children(func() {
								ui.Text(c, "-").FontSize(11).Font(theme.FontMono).TextColor(tc.Danger).Shrink(0)
								ui.Text(c, ln).FontSize(11).Font(theme.FontMono).TextColor(tc.TextMuted).Grow(1)
							})
						}
					}
					for li, ln := range strings.Split(ia.Proposed, "\n") {
						if li >= 80 {
							break
						}
						ui.Row(c.Key(fmt.Sprintf("ia-add-%d", li))).FillWidth().Padding(1, 10).Gap(6).Background(tc.DiffAddBg).Children(func() {
							ui.Text(c, "+").FontSize(11).Font(theme.FontMono).TextColor(tc.Ok).Shrink(0)
							ui.Text(c, ln).FontSize(11).Font(theme.FontMono).TextColor(tc.Text).Grow(1)
						})
					}
				})
			})
			ui.Row(c).Gap(6).Justify(ui.End).AlignItems(ui.Center).Children(func() {
				retry := composerControlChip(c, tc, icons.TablerRefresh, "Retry", "", false)
				if retry.Clicked() && !ia.Generating {
					a.startInlineAIGenerate()
				}
				reject := composerControlChip(c, tc, icons.TablerX, "Discard (Esc)", "", false)
				if reject.Clicked() {
					ia.Reject()
				}
				accept := ui.Row(c).Height(28).Radius(theme.RadiusPillV2).Padding(0, 12).Gap(5).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Ok)
				accept.Children(func() {
					ui.Icon(c, icons.TablerCheck).Width(13).Height(13).TextColor(tc.TextInverse)
					ui.Text(c, "Accept (⌘Enter)").FontSize(11.5).FontWeight(600).TextColor(tc.TextInverse)
				})
				if accept.Clicked() {
					ia.Accept()
				}
			})
		}
	})
}

// startInlineAIGenerate launches the model call for the current prompt.
func (a *AppUI) startInlineAIGenerate() {
	if a.Engine == nil || a.Engine.LLMClient == nil || a.InlineAI == nil {
		return
	}
	// Close any previous cancel channel and open a fresh one.
	a.cancelInlineAI()
	cancelCh := make(chan struct{})
	a.InlineAICancel = cancelCh

	llmClient := a.Engine.LLMClient
	go func() {
		a.InlineAI.Generate(func(ctx context.Context, system, user string, onDelta func(string)) error {
			_, err := llmClient.ChatWithStream(ctx, llmMessagesFrom(system, user), nil, func(deltaContent, deltaReasoning string) {
				if deltaContent != "" {
					onDelta(deltaContent)
				}
			})
			return err
		}, cancelCh)
		if a.Window != nil {
			a.Window.Invalidate()
		}
	}()
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// formatDocument formats the given file via Go's go/format (for .go), LSPFormat,
// or core editor tooling asynchronously without blocking the UI thread.
func (a *AppUI) formatDocument(c *ui.Context, doc *editor.OpenDocument) {
	if doc == nil || doc.Editor == nil || doc.Editor.Buffer == nil {
		return
	}
	text := doc.Editor.Buffer.String()
	startVer := doc.Editor.Buffer.Version()
	fullPath := doc.FullPath
	relPath := doc.RelativePath

	if strings.HasSuffix(fullPath, ".go") {
		formattedBytes, err := format.Source([]byte(text))
		if err != nil {
			a.queueToast(ui.Toast{Title: "Format failed", Description: err.Error(), Type: "error"})
			return
		}
		formatted := string(formattedBytes)
		if formatted != "" && formatted != text {
			buf := doc.Editor.Buffer
			buf.Edit(mygoeditor.Edit{Start: 0, End: buf.Len(), Text: formatted})
			a.queueToast(ui.Toast{Title: "Formatted", Description: relPath, Type: "success"})
		}
		return
	}

	rootDir := ""
	if a.Workspace != nil {
		rootDir = a.Workspace.RootDir
	}
	go func() {
		var formatted string
		var lspEdits []lsp.TextEdit
		var err error
		if a.Editor != nil {
			if edits, ok := a.Editor.LSPFormat(fullPath, 4, true); ok && len(edits) > 0 {
				lspEdits = edits
			}
		}
		if len(lspEdits) == 0 && rootDir != "" {
			tooling := newEditorTooling(rootDir)
			ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
			formatted, err = tooling.FormatCode(ctx, fullPath, text)
			cancel()
		}
		a.runOnUI(func() {
			if err != nil {
				a.queueToast(ui.Toast{Title: "Format failed", Description: err.Error(), Type: "error"})
				a.invalidateUI()
				return
			}
			if doc.Editor == nil || doc.Editor.Buffer == nil {
				return
			}
			if doc.Editor.Buffer.Version() != startVer {
				a.queueToast(ui.Toast{Title: "Format skipped", Description: "File was edited while formatting", Type: "info"})
				return
			}
			if len(lspEdits) > 0 && a.Editor != nil {
				a.Editor.ApplyTextEditsToDoc(doc, lspEdits)
				a.queueToast(ui.Toast{Title: "Formatted", Description: relPath, Type: "success"})
				a.invalidateUI()
				return
			}
			if formatted == "" || formatted == text {
				return
			}
			buf := doc.Editor.Buffer
			buf.Edit(mygoeditor.Edit{Start: 0, End: buf.Len(), Text: formatted})
			a.queueToast(ui.Toast{Title: "Formatted", Description: relPath, Type: "success"})
			a.invalidateUI()
		})
	}()
	_ = c
}

// formatActiveDocument formats the currently active document.
func (a *AppUI) formatActiveDocument(c *ui.Context) {
	a.formatDocument(c, a.Editor.ActiveDoc())
}

// formatDocumentSelection formats the currently selected range in the document.
func (a *AppUI) formatDocumentSelection(c *ui.Context, doc *editor.OpenDocument) {
	if doc == nil || doc.Editor == nil || doc.Editor.Buffer == nil {
		return
	}
	sel := doc.Editor.Selection()
	start, end := sel.Anchor, sel.Head
	if start > end {
		start, end = end, start
	}
	if start == end {
		a.formatDocument(c, doc)
		return
	}
	buf := doc.Editor.Buffer
	selectedText := buf.Slice(start, end)
	if strings.HasSuffix(doc.FullPath, ".go") {
		formattedBytes, err := format.Source([]byte(selectedText))
		if err == nil && len(formattedBytes) > 0 {
			buf.Edit(mygoeditor.Edit{Start: start, End: end, Text: string(formattedBytes)})
			if c != nil {
				c.AddToast(ui.Toast{Title: "Selection Formatted", Description: doc.RelativePath, Type: "success"})
			}
			return
		}
	}
	a.formatDocument(c, doc)
}

// openSidePreviewFile renders image/markdown previews in the drawer Files
// pane (DeckMotionViewer auto-detect sends decks to the browser tab).
func (a *AppUI) openSidePreviewFile(c *ui.Context, relPath string) {
	lower := strings.ToLower(relPath)
	switch {
	case isImageOrSVG(lower):
		a.SideFilePreviewImage = relPath
		a.SideFilePreviewMd = ""
		a.openSideFile(relPath)
	case strings.HasSuffix(lower, ".md"), strings.HasSuffix(lower, ".mdx"):
		a.SideFilePreviewImage = ""
		a.SideFilePreviewMd = relPath
		a.openSideFile(relPath)
	case isDeckOrMotionFile(lower):
		// Deck/motion HTML files open in the browser viewer tab.
		full := relPath
		if a.Workspace != nil {
			full = a.Workspace.ResolveFullPath(relPath)
		}
		a.openBrowserTab("file://" + full)
	default:
		a.SideFilePreviewImage = ""
		a.SideFilePreviewMd = ""
		a.openSideFile(relPath)
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// renderSideFilePreviewBody renders the special preview modes of the side
// file pane: images via renderImageViewer and markdown via the themed renderer.
func (a *AppUI) renderSideFilePreviewBody(c *ui.Context, tc theme.ThemeColors, fallback func()) {
	if a.SideFilePreviewImage != "" {
		full := a.Workspace.ResolveFullPath(a.SideFilePreviewImage)
		doc := a.Editor.GetDoc(full)
		a.renderImageViewer(c, tc, full, a.SideFilePreviewImage, doc, true)
		return
	}
	if a.SideFilePreviewMd != "" {
		full := a.Workspace.ResolveFullPath(a.SideFilePreviewMd)
		if info, err := os.Stat(full); err == nil {
			mod := info.ModTime().UnixNano()
			if a.sidePreviewMdPath != full || a.sidePreviewMdMod != mod {
				if data, rerr := os.ReadFile(full); rerr == nil {
					a.sidePreviewMdPath = full
					a.sidePreviewMdMod = mod
					a.sidePreviewMdText = string(data)
				}
			}
			if a.sidePreviewMdPath == full {
				scroll := ui.Scroll(c)
				scroll.Children(func() {
					ui.Column(c).Padding(14).Children(func() {
						a.Agent.MdOpts.Theme = a.ThemeMgr.MarkdownTheme()
						markdown.View(c, a.sidePreviewMdText, &a.Agent.MdOpts)
					})
				}).Grow(1)
				return
			}
		}
		fallback()
		return
	}
	fallback()
}
