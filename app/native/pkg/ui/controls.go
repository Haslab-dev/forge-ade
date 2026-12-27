package ui

import (
	"fmt"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// Shared controls replicating ForgeADE's Tailwind recipes at their exact
// metrics. All measurements are the px values of the original CSS
// (text-ui-xs 12, text-ui-sm 13, text-ui-base 14, h-7 28, h-7.5 30,
// size-7 28, rounded-md 6, rounded-lg 8, rounded-xl 12, rounded-2xl 16,
// --radius 10, --composer-radius 22).

// TablerIcon draws a Tabler SVG icon scaled to the target dimension.
func TablerIcon(c *ui.Context, svg *ui.SVG, size float32) {
	ui.Icon(c, svg).Width(size).Height(size)
}

// IconButton is WorkspaceHeader's size-7 rounded-md icon button: a 28×28
// hit area whose icon tints muted and brightens on hover, with an optional
// pressed/active look.
func IconButton(c *ui.Context, tc theme.ThemeColors, icon *ui.SVG, iconSize float32) ui.Element {
	row := ui.Row(c).Size(theme.HitTargetMin, theme.HitTargetMin).Radius(theme.RadiusButton).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	row.Children(func() {
		ui.Icon(c, icon).Width(iconSize).Height(iconSize)
	})
	if row.Hovered() {
		row.Background(tc.ToolbarControlHover)
	}
	return row
}

// ToggleIconButton is an IconButton with an active (toggled) state, styled
// as the original's pressed controls (bg-surface-hover text-foreground).
func ToggleIconButton(c *ui.Context, tc theme.ThemeColors, icon *ui.SVG, iconSize float32, active bool) ui.Element {
	row := ui.Row(c).Size(theme.HitTargetMin, theme.HitTargetMin).Radius(theme.RadiusButton).
		AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
	row.Children(func() {
		ic := ui.Icon(c, icon).Width(iconSize).Height(iconSize)
		if !active {
			ic.TextColor(tc.IconMuted)
		}
	})
	if active {
		row.Background(tc.ToolbarControlHover)
	} else if row.Hovered() {
		row.Background(tc.ToolbarControlHover)
	}
	return row
}

// SidebarActionButton is AgentSidebar's action row: h-7.5 (30px),
// rounded-[6px], px-2.5, text-ui-sm medium, hover bg-foreground/5, with an
// optional kbd hint at the trailing edge.
func SidebarActionButton(c *ui.Context, tc theme.ThemeColors, icon *ui.SVG, label, kbd string, active bool) ui.Element {
	row := ui.Row(c.Key("sb-btn-"+label)).Height(30).Radius(6).Padding(0, 10).Gap(10).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	row.Children(func() {
		ic := ui.Icon(c, icon).Width(15).Height(15)
		if active {
			ic.TextColor(tc.Text)
		} else {
			ic.TextColor(tc.IconMuted)
		}
		ui.Text(c, label).FontSize(13).FontWeight(500)
		ui.Box(c).Grow(1)
		if kbd != "" {
			ui.Text(c, kbd).FontSize(12).TextColor(tc.SecondaryLabel)
		}
	})
	if active {
		row.Background(tc.SidebarRowActive)
	} else if row.Hovered() {
		row.Background(tc.SidebarRowHover)
	}
	return row
}

// SidebarDangerActionButton renders a danger/delete action row with red accents.
func SidebarDangerActionButton(c *ui.Context, tc theme.ThemeColors, icon *ui.SVG, label string) ui.Element {
	row := ui.Row(c.Key("sb-danger-"+label)).Height(30).Radius(6).Padding(0, 10).Gap(10).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	labelColor := tc.Error
	row.Children(func() {
		ui.Icon(c, icon).Width(15).Height(15).TextColor(labelColor)
		ui.Text(c, label).FontSize(13).FontWeight(500).TextColor(labelColor)
	})
	if row.Hovered() {
		row.Background(tc.Error.Alpha(0.1))
	}
	return row
}

// SectionLabel renders the sidebar section headers: 11px semibold uppercase
// with wide tracking (text-[11px] font-semibold uppercase tracking-wider).
func SectionLabel(c *ui.Context, tc theme.ThemeColors, label string) {
	ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(tc.SidebarMutedForeground).LetterSpacing(0.5)
}

// StatusDot is the task-row status dot: a crisp 6px filled circle following
// semantic status tokens (waiting amber, working/running accent, done
// emerald, failed crimson, idle muted).
func StatusDot(c *ui.Context, tc theme.ThemeColors, status string) {
	color := tc.SidebarMutedForeground
	switch status {
	case "running", "working":
		color = tc.Accent
	case "completed", "done":
		color = tc.Success
	case "awaiting-approval", "waiting":
		color = tc.Warning
	case "error", "failed":
		color = tc.Error
	case "idle":
		color = tc.SidebarMutedForeground
	}
	ui.Box(c).Size(6, 6).Radius(3).Background(color)
}

// DiffStatText renders the "+N −N" mono diff summary of a task row or file
// row (text-[10px] font-mono with diff-addition/deletion colors).
func DiffStatText(c *ui.Context, tc theme.ThemeColors, additions, deletions int) {
	if additions == 0 && deletions == 0 {
		return
	}
	ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
		if additions > 0 {
			ui.Text(c, formatDiffCount("+", additions)).FontSize(10).TextColor(tc.DiffAdditionForeground)
		}
		if deletions > 0 {
			ui.Text(c, formatDiffCount("−", deletions)).FontSize(10).TextColor(tc.DiffDeletionForeground)
		}
	})
}

// Chip renders the file/context pills: rounded-full px-2.5 py-1 text-ui-xs
// mono (composer file attachments, changed-files dock).
func Chip(c *ui.Context, tc theme.ThemeColors, label string) ui.Element {
	row := ui.Row(c).Radius(999).Padding(4, 10).AlignItems(ui.Center).
		Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border)
	row.Children(func() {
		ui.Text(c, label).FontSize(12)
	})
	return row
}

// ContrastCTA renders a monochrome primary action button:
// tc.Accent fill with tc.AccentForeground text (#ebebeb/#171717 dark,
// #111113/#ffffff light).
func ContrastCTA(c *ui.Context, tc theme.ThemeColors, label string) ui.Element {
	btn := ui.Row(c).Radius(7).Padding(5, 11).AlignItems(ui.Center).Justify(ui.Center).
		Background(tc.Accent).Cursor(ui.CursorPointer)
	btn.Children(func() {
		ui.Text(c, label).FontSize(12).FontWeight(500).TextColor(tc.AccentForeground)
	})
	if btn.Hovered() {
		btn.Opacity(0.9)
	}
	return btn
}

// formatDiffCount avoids a fmt import in hot paths: "+123".
func formatDiffCount(sign string, n int) string {
	if n == 0 {
		return ""
	}
	neg := ""
	if n < 0 {
		neg = "-"
		n = -n
	}
	digits := ""
	for n > 0 {
		digits = string(rune('0'+n%10)) + digits
		n /= 10
	}
	if digits == "" {
		digits = "0"
	}
	return sign + neg + digits
}

// KbdText renders the keyboard hint chips (⌘N style): text-ui-xs mono subtle.
func KbdText(c *ui.Context, tc theme.ThemeColors, keys string) {
	ui.Text(c, keys).FontSize(12).TextColor(tc.SecondaryLabel)
}

// Badge renders the tiny status chips (10px uppercase tinted), as the diff
// status badge of DiffViewer's header and staged/unstaged badges.
func Badge(c *ui.Context, tc theme.ThemeColors, label string, color ui.Color) ui.Element {
	row := ui.Row(c).Radius(4).Padding(1, 6).AlignItems(ui.Center).
		Background(color.Alpha(0.1)).BorderWidth(1).BorderColor(color.Alpha(0.25))
	row.Children(func() {
		ui.Text(c, label).FontSize(10).FontWeight(500).TextColor(color)
	})
	return row
}

// taskRowData is one AgentSidebar task session row.
type taskRowData struct {
	Key         string
	Title       string
	Status      string
	Active      bool
	Pinned      bool
	Archived    bool
	Snoozed     bool
	IsCLI       bool
	ProjectName string
	AgentID     string
	AgentType   string // "acp" or "internal"
	Model       string // provider/model used, drives the brand icon lookup
	UpdatedTime time.Time
	DiffAdded   int // cumulative +n/−n badge, as forge-ade's diff-stats chip
	DiffRemoved int
	Progress    float32 // 0..1 task progress bar on running rows
	OnPin       func()
	OnArchive   func()
	OnFork      func() // fork the conversation, as forge-ade's GitFork action
	OnSnooze    func()
	OnStop      func() // terminal sessions: stop while running
	OnRestart   func() // terminal sessions: relaunch when stopped
	OnRename    func()
	OnDelete    func()
	OnOpen      func()
}

// relativeTime formats a timestamp the way forge-ade's task rows do:
// "now", "5m", "3h", "20h", "4d", then a date.
func relativeTime(t time.Time) string {
	if t.IsZero() {
		return ""
	}
	d := time.Since(t)
	switch {
	case d < 2*time.Minute:
		return "now"
	case d < time.Hour:
		return fmt.Sprintf("%dm", int(d.Minutes()))
	case d < 48*time.Hour:
		return fmt.Sprintf("%dh", int(d.Hours()))
	case d < 7*24*time.Hour:
		return fmt.Sprintf("%dd", int(d.Hours()/24))
	default:
		return t.Format("Jan 2")
	}
}

// shortSidebarModel compresses a model identifier into a compact Orca-style
// label for sidebar task rows (e.g., "claude-opus-4-6" -> "opus-4-6").
func shortSidebarModel(model string) string {
	m := strings.TrimSpace(model)
	if m == "" {
		return ""
	}
	if idx := strings.LastIndexByte(m, '/'); idx >= 0 && idx+1 < len(m) {
		m = m[idx+1:]
	}
	if idx := strings.Index(m, " ("); idx > 0 {
		m = m[:idx]
	}
	m = strings.TrimPrefix(m, "claude-")
	m = strings.TrimPrefix(m, "models-")
	if runes := []rune(m); len(runes) > 13 {
		return string(runes[:12]) + "…"
	}
	return m
}

// renderTaskRow draws AgentSidebar's TaskRow: rounded-[6px] py-1 pl-2
// pr-2 gap-2, active bg-foreground/10, real provider brand SVG icon with status dot
// pinned to its corner (running/awaiting only — idle rows show no dot),
// CLI sessions display agent brand icon + terminal icon group,
// single-line title with inline pin, compact model + relative time, hover-only actions.
func renderTaskRow(c *ui.Context, tc theme.ThemeColors, d taskRowData) {
	row := ui.Row(c.Key(d.Key)).Height(30).Radius(6).Padding(0, 7, 0, 6).Gap(7).AlignItems(ui.Center).Cursor(ui.CursorPointer)
	isRunning := d.Status == "running" || d.Status == "working"
	isAwaiting := d.Status == "awaiting-approval" || d.Status == "waiting"
	actionClicked := false

	if d.Active {
		ApplyKeycapSurface(row, tc)
	} else if row.Hovered() {
		row.Background(tc.SidebarRowHover)
	}

	if d.Archived && !d.Active {
		row.Opacity(0.65)
	} else if d.Snoozed && !d.Active {
		row.Opacity(0.5)
	}

	row.Children(func() {
		// Subtle neutral spacer/indicator on active keycap row (blue reserved for live work).
		if d.Active {
			ui.Box(c).Size(3, 14).Radius(2).Background(tc.Text.Alpha(0.28)).Shrink(0)
		} else {
			ui.Box(c).Size(3, 14).Shrink(0)
		}
		// Dynamic agent brand icon group:
		// ACP: agent brand icon + status dot overlay
		// Internal (ForgeADE): official ForgeADE brand icon + status dot overlay
		// CLI: agent brand icon + terminal icon group (+ status dot)
		iconGroup := ui.Row(c).Gap(3).AlignItems(ui.Center)
		iconGroup.Children(func() {
			agBox := ui.Box(c).Size(16, 16).AlignItems(ui.Center).Justify(ui.Center)
			agBox.Children(func() {
				if d.AgentType == "internal" || strings.Contains(strings.ToLower(d.AgentID), "internal") {
					ui.Icon(c, icons.ProviderForgeADE).Width(13).Height(13)
				} else {
					lookup := d.AgentID
					if d.Model != "" {
						lookup = d.AgentID + " " + d.Model
					}
					if lookup == "" {
						ui.Icon(c, icons.ProviderAntigravity).Width(13).Height(13).TextColor(tc.Accent)
					} else {
						icons.RenderProviderIcon(c, lookup, 13)
					}
				}
				if !d.IsCLI {
					if isAwaiting {
						ui.Box(c).Absolute().Top(-3).Right(-3).Size(8, 8).Radius(4).Background(tc.Warning)
					} else if isRunning {
						ui.Box(c).Absolute().Top(-2).Right(-2).Size(6, 6).Radius(3).Background(tc.Accent)
					}
				}
			})
			if d.AgentType == "internal" || strings.Contains(strings.ToLower(d.AgentID), "internal") {
				agBox.Tooltip("ForgeADE Internal Agent")
			} else if d.AgentType == "acp" || d.AgentID == "agent-agy" || strings.Contains(strings.ToLower(d.AgentID), "acp") {
				agBox.Tooltip("ACP Agent (" + d.Model + ")")
			}
			if d.IsCLI {
				termBox := ui.Box(c).Size(14, 14).AlignItems(ui.Center).Justify(ui.Center)
				termBox.Children(func() {
					termIcon := ui.Icon(c, icons.TablerTerminal).Width(11).Height(11)
					if d.Active {
						termIcon.TextColor(tc.Text)
					} else {
						termIcon.TextColor(tc.SidebarMutedForeground)
					}
					if isRunning {
						ui.Box(c).Absolute().Top(-2).Right(-2).Size(5, 5).Radius(2.5).Background(tc.Accent)
					}
				})
			}
		})
		// Title with the inline filled pin, as the original's title span.
		titleRow := ui.Row(c).Grow(1).MinWidth(0).Gap(5).AlignItems(ui.Center).Clip()
		titleRow.Children(func() {
			if d.ProjectName != "" {
				ui.Row(c).Height(14).Radius(3).Padding(0, 4).Background(tc.Border).AlignItems(ui.Center).Children(func() {
					ui.Text(c, d.ProjectName).FontSize(8).FontWeight(600).TextColor(tc.TextMuted)
				})
			}
			title := ui.Text(c, d.Title).FontSize(13).SingleLine()
			if d.Active {
				title.FontWeight(500).TextColor(tc.Text)
			}
			if d.Pinned {
				ui.Icon(c, icons.TablerPinFilled).Width(10).Height(10).TextColor(tc.Accent)
			}
			if isRunning && d.Progress > 0 {
				ui.Text(c, fmt.Sprintf("%.0f%%", d.Progress*100)).FontSize(9).TextColor(tc.TextMuted)
			}
		})
		// Thin task progress bar on running rows, as the webview's TaskRow.
		if isRunning && d.Progress > 0 {
			track := ui.Row(c).Height(2).Radius(1).Background(tc.BorderSubtle).Grow(1).Clip()
			track.Children(func() {
				ui.Box(c).Width(180 * d.Progress).Height(2).Background(tc.Accent)
			})
		}

		// "Approval" chip while a tool permission is pending, as forge-ade's
		// amber badge on awaiting rows.
		if isAwaiting {
			approvalChip := ui.Row(c).Height(16).Radius(5).Padding(0, 5).AlignItems(ui.Center).Background(tc.Warning.Alpha(0.18))
			approvalChip.Children(func() {
				ui.Text(c, "Approval").FontSize(9).FontWeight(600).TextColor(tc.Warning)
			})
		}

		// Diff-stats badge (+n −n) when the session has recorded turn changes.
		if d.DiffAdded > 0 || d.DiffRemoved > 0 {
			DiffStatText(c, tc, d.DiffAdded, d.DiffRemoved)
		}

		// Model tag + relative time (with running spinner loader), hidden while hover actions show.
		if !row.Hovered() {
			timeRow := ui.Row(c).Gap(5).AlignItems(ui.Center).Shrink(0)
			timeRow.Children(func() {
				if mLabel := shortSidebarModel(d.Model); mLabel != "" && !d.IsCLI && d.DiffAdded == 0 && d.DiffRemoved == 0 && !isAwaiting && !isRunning {
					ui.Text(c, mLabel).FontSize(10).TextColor(tc.SidebarMutedForeground.Alpha(0.75)).SingleLine()
				}
				if ts := relativeTime(d.UpdatedTime); ts != "" && !isRunning {
					ui.Text(c, ts).FontSize(10.5).TextColor(tc.SidebarMutedForeground)
				}
				if isRunning {
					ui.Spinner(c).Size(12, 12).Label("")
				}
			})
		}

		// Hover actions: stop (running) / restart (stopped) for terminal
		// sessions, pin (always when pinned), snooze, delete — compact 18x18 hit
		// areas so rows maintain an exact 28px height on hover.
		showActions := row.Hovered() || d.Pinned || d.Snoozed
		if showActions {
			ui.Row(c).Gap(2).Shrink(0).AlignItems(ui.Center).Children(func() {
				renderActionBtn := func(key string, icon *ui.SVG, danger bool, accent bool, onClick func()) {
					btn := ui.Row(c.Key(key)).Size(18, 18).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
					btn.Children(func() {
						ic := ui.Icon(c, icon).Width(12).Height(12)
						if accent {
							ic.TextColor(tc.Accent)
						} else if danger {
							ic.TextColor(tc.SidebarMutedForeground)
						} else {
							ic.TextColor(tc.SidebarMutedForeground)
						}
					})
					if danger && btn.Hovered() {
						btn.Background(tc.Error.Alpha(0.12))
					} else if btn.Hovered() {
						btn.Background(tc.Text.Alpha(0.06))
					}
					if btn.Clicked() {
						actionClicked = true
						onClick()
					}
				}

				if isRunning && d.OnStop != nil {
					renderActionBtn("ract-stop-"+d.Key, icons.TablerSquare, false, false, d.OnStop)
				}
				if !isRunning && d.OnRestart != nil {
					renderActionBtn("ract-restart-"+d.Key, icons.TablerRotate, false, false, d.OnRestart)
				}
				if d.OnPin != nil {
					pinIcon := icons.TablerPin
					if d.Pinned {
						pinIcon = icons.TablerPinFilled
					}
					renderActionBtn("ract-pin-"+d.Key, pinIcon, false, d.Pinned, d.OnPin)
				}
				if d.OnFork != nil && row.Hovered() {
					renderActionBtn("ract-fork-"+d.Key, icons.TablerGitFork, false, false, d.OnFork)
				}
				if d.OnSnooze != nil {
					btn := ui.Row(c.Key("ract-sn-"+d.Key)).Size(18, 18).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
					btn.Children(func() {
						bell := ui.Icon(c, icons.TablerBellOff).Width(12).Height(12)
						if d.Snoozed {
							bell.TextColor(tc.Warning)
						} else {
							bell.TextColor(tc.SidebarMutedForeground)
						}
					})
					if btn.Hovered() {
						btn.Background(tc.Text.Alpha(0.06))
					}
					if btn.Clicked() {
						actionClicked = true
						d.OnSnooze()
					}
				}
				if d.OnArchive != nil && row.Hovered() {
					renderActionBtn("ract-arch-"+d.Key, icons.TablerArchive, false, false, d.OnArchive)
				}
				if d.OnDelete != nil && row.Hovered() {
					btn := ui.Row(c.Key("ract-del-"+d.Key)).Size(18, 18).Radius(4).AlignItems(ui.Center).Justify(ui.Center)
					btn.Children(func() {
						ui.Icon(c, icons.TablerTrash).Width(12).Height(12).TextColor(tc.SidebarMutedForeground)
					})
					if btn.Hovered() {
						btn.Background(tc.Error.Alpha(0.12))
					}
					if btn.Clicked() {
						actionClicked = true
						d.OnDelete()
					}
				}
			})
		}
	})
	if row.Clicked() && !actionClicked && d.OnOpen != nil {
		d.OnOpen()
	}
	if d.Archived {
		row.Opacity(0.65)
	}
	if d.Snoozed {
		row.Opacity(0.5)
	}

	// Right-click actions, as forge-ade's row hover menu.
	row.ContextMenu(func(m *ui.Menu) {
		if m.Item("Open").Chosen() && d.OnOpen != nil {
			d.OnOpen()
		}
		if d.OnRename != nil {
			if m.Item("Rename").Chosen() {
				d.OnRename()
			}
		}
		if d.OnFork != nil {
			if m.Item("Fork Session").Chosen() {
				d.OnFork()
			}
		}
		if m.Item("Copy Session ID").Chosen() {
			rawID := strings.TrimPrefix(strings.TrimPrefix(d.Key, "cli-sess-"), "sess-")
			mygo.Clipboard.WriteText(rawID)
			c.AddToast(ui.Toast{Title: "Session ID Copied", Description: rawID, Type: "info"})
		}
		if m.Item("Copy Title").Chosen() {
			mygo.Clipboard.WriteText(d.Title)
			c.AddToast(ui.Toast{Title: "Title Copied", Description: d.Title, Type: "info"})
		}
		m.Separator()
		if d.OnStop != nil && isRunning {
			if m.Item("Stop Session").Chosen() {
				d.OnStop()
			}
		}
		if d.OnRestart != nil && !isRunning {
			if m.Item("Restart Session").Chosen() {
				d.OnRestart()
			}
		}
		if d.OnPin != nil {
			pinLabel := "Pin"
			if d.Pinned {
				pinLabel = "Unpin"
			}
			if m.Item(pinLabel).Chosen() {
				d.OnPin()
			}
		}
		if d.OnSnooze != nil {
			snoozeLabel := "Snooze"
			if d.Snoozed {
				snoozeLabel = "Unsnooze"
			}
			if m.Item(snoozeLabel).Chosen() {
				d.OnSnooze()
			}
		}
		if d.OnArchive != nil {
			archLabel := "Archive"
			if d.Archived {
				archLabel = "Unarchive"
			}
			if m.Item(archLabel).Chosen() {
				d.OnArchive()
			}
		}
		m.Separator()
		if d.OnDelete != nil {
			if m.Item("Delete").Danger().Chosen() {
				d.OnDelete()
			}
		}
	})
}

// ApplyKeycapSurface styles an active sidebar/rail row or tile as a quiet
// tactile keycap (muted raised fill + subtle 1px edge) instead of an accent block.
func ApplyKeycapSurface(el ui.Element, tc theme.ThemeColors) {
	el.Background(tc.SidebarRowActive).BorderWidth(1).BorderColor(tc.Text.Alpha(0.12))
}

// FormatRailCount caps status rail counts at "99+".
func FormatRailCount(n int) string {
	if n > 99 {
		return "99+"
	}
	return fmt.Sprintf("%d", n)
}
