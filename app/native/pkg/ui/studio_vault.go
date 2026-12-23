package ui

import (
	"fmt"
	"path/filepath"
	"sort"
	"strings"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

// StudioVaultInspectorWidth is the CR-S09 right Artifact Details width (300px).
const StudioVaultInspectorWidth float32 = 300

// renderStudioVaultSurface renders CR-S09 Visual Artifact Vault:
// - Zero left sidebar (full gallery canvas)
// - 44px Filter Pill Strip (All | 3D / Three.js | Motion | Slides | HTML Art | Paint | ★ Starred)
// - Responsive Grid (3–4 cols) or List view
// - 300px Right Artifact Details & Visual Version History Timeline
// - 3 clean footer buttons (Open in Canvas/Paint, Export Bundle, Send to Agent)
func (a *AppUI) renderStudioVaultSurface(c *ui.Context, tc theme.ThemeColors) {
	st := a.studioV2()
	if st.Store == nil {
		return
	}
	allEntries := st.Store.List("", false, "")
	counts := map[corestudio.ArtifactKind]int{}
	starCount := 0
	for _, e := range allEntries {
		counts[e.Kind]++
		if e.Starred {
			starCount++
		}
	}

	filtered := st.Store.List(st.VaultFilterKind, st.VaultStarred, st.VaultQuery)
	switch st.VaultSort {
	case "name":
		sort.Slice(filtered, func(i, j int) bool {
			return strings.ToLower(filtered[i].Title) < strings.ToLower(filtered[j].Title)
		})
	case "size":
		sort.Slice(filtered, func(i, j int) bool {
			return filtered[i].SizeBytes > filtered[j].SizeBytes
		})
	}

	if st.VaultSelectedID == "" && len(filtered) > 0 {
		st.VaultSelectedID = filtered[0].ID
	}

	ui.Row(c.Key("studio-vault-root")).Grow(1).FillHeight().Background(tc.Canvas).Children(func() {
		// Left/Main Gallery Column (Zero AI chat sidebar!)
		ui.Column(c.Key("studio-vault-main")).Grow(1).FillHeight().MinWidth(0).Children(func() {
			// 44px Filter Pill Strip
			ui.Row(c.Key("studio-vault-filters")).Height(44).Padding(0, 16).Gap(6).AlignItems(ui.Center).
				Background(tc.PaneSubtle).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
				filterPill := func(key, label string, active bool, onClick func()) {
					p := ui.Row(c.Key("vault-flt-"+key)).Height(26).Padding(0, 10).Radius(999).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
					if active {
						p.Background(tc.RunningBg).BorderColor(tc.Running.Alpha(0.5))
					} else {
						p.Background(tc.Elevated).BorderColor(tc.BorderSubtle)
						if p.Hovered() {
							p.Background(tc.Hover)
						}
					}
					p.Children(func() {
						col := tc.TextMuted
						if active {
							col = tc.Running
						}
						ui.Text(c, label).FontSize(11).FontWeight(600).TextColor(col).SingleLine()
					})
					if p.Clicked() {
						onClick()
					}
				}

				filterPill("all", fmt.Sprintf("All (%d)", len(allEntries)), st.VaultFilterKind == "" && !st.VaultStarred, func() {
					st.VaultFilterKind = ""
					st.VaultStarred = false
				})
				filterPill("3d", fmt.Sprintf("3D / Three.js (%d)", counts[corestudio.Kind3D]), st.VaultFilterKind == corestudio.Kind3D && !st.VaultStarred, func() {
					st.VaultFilterKind = corestudio.Kind3D
					st.VaultStarred = false
				})
				filterPill("motion", fmt.Sprintf("Motion (%d)", counts[corestudio.KindMotion]), st.VaultFilterKind == corestudio.KindMotion && !st.VaultStarred, func() {
					st.VaultFilterKind = corestudio.KindMotion
					st.VaultStarred = false
				})
				filterPill("slides", fmt.Sprintf("Slides (%d)", counts[corestudio.KindSlides]), st.VaultFilterKind == corestudio.KindSlides && !st.VaultStarred, func() {
					st.VaultFilterKind = corestudio.KindSlides
					st.VaultStarred = false
				})
				filterPill("html", fmt.Sprintf("HTML Art (%d)", counts[corestudio.KindHTMLArt]), st.VaultFilterKind == corestudio.KindHTMLArt && !st.VaultStarred, func() {
					st.VaultFilterKind = corestudio.KindHTMLArt
					st.VaultStarred = false
				})
				filterPill("paint", fmt.Sprintf("Paint (%d)", counts[corestudio.KindPaint]), st.VaultFilterKind == corestudio.KindPaint && !st.VaultStarred, func() {
					st.VaultFilterKind = corestudio.KindPaint
					st.VaultStarred = false
				})
				filterPill("starred", fmt.Sprintf("★ Starred (%d)", starCount), st.VaultStarred, func() {
					st.VaultFilterKind = ""
					st.VaultStarred = true
				})
			})

			// Gallery Content (Grid or List)
			ui.Scroll(c.Key("studio-vault-scroll")).Grow(1).FillWidth().Padding(16).Children(func() {
				if len(filtered) == 0 {
					ui.Column(c).FillWidth().Padding(48).AlignItems(ui.Center).Gap(10).Children(func() {
						ui.Icon(c, icons.TablerLayoutGrid).Width(28).Height(28).TextColor(tc.TextMuted)
						ui.Text(c, "No matching artifacts").FontSize(14).FontWeight(600).TextColor(tc.Text)
						ui.Text(c, "Create a new artifact or adjust your search filter.").FontSize(11.5).TextColor(tc.TextMuted)
					})
					return
				}

				if st.VaultViewMode == "list" {
					ui.Column(c.Key("studio-vault-list")).FillWidth().Gap(6).Children(func() {
						for _, item := range filtered {
							e := item
							selected := e.ID == st.VaultSelectedID
							row := ui.Row(c.Key("vault-row-"+e.ID)).Height(52).Padding(0, 12).Gap(12).Radius(9).
								AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1.5).Background(tc.Elevated)
							if selected {
								row.BorderColor(tc.Running)
							} else {
								row.BorderColor(tc.Border)
								if row.Hovered() {
									row.Background(tc.Hover)
								}
							}
							row.Children(func() {
								ui.Box(c).Size(56, 32).Radius(5).Background(tc.StudioMat).Clip().Shrink(0).Children(func() {
									if src := st.loadThumb(e.CoverPath); src != nil {
										ui.Image(c, src).Fit(ui.Cover).Fill()
									}
								})
								ui.Column(c).Grow(1).MinWidth(0).Gap(2).Children(func() {
									ui.Text(c, e.Title).FontSize(12).FontWeight(600).TextColor(tc.Text).SingleLine()
									ui.Text(c, fmt.Sprintf("%s · v%d · %s", e.Kind.DisplayLabel(), e.ActiveVersion, formatStudioBytes(e.SizeBytes))).
										FontSize(10).TextColor(tc.TextMuted)
								})
								ui.Text(c, formatRelativeTimeShort(e.UpdatedAt)).FontSize(10.5).TextColor(tc.TextMuted)
							})
							if row.Clicked() {
								st.VaultSelectedID = e.ID
								st.VaultPreviewVer = e.ActiveVersion
							}
						}
					})
				} else {
					ui.Row(c.Key("studio-vault-grid")).Wrap().Gap(14).FillWidth().Children(func() {
						for _, item := range filtered {
							e := item
							selected := e.ID == st.VaultSelectedID
							card := ui.Column(c.Key("vault-card-" + e.ID)).Width(220).Radius(10).
								Background(tc.Elevated).Clip().Cursor(ui.CursorPointer).BorderWidth(1.5)
							if selected {
								card.BorderColor(tc.Running)
							} else {
								card.BorderColor(tc.Border)
								if card.Hovered() {
									card.BorderColor(tc.BorderStrong)
								}
							}
							card.Children(func() {
								// 16:9 Cover thumbnail
								ui.Box(c).FillWidth().Height(124).Background(tc.StudioMat).Clip().Children(func() {
									if src := st.loadThumb(e.CoverPath); src != nil {
										fit := ui.Cover
										if e.Kind == corestudio.KindPaint {
											fit = ui.Contain
										}
										ui.Image(c, src).Fit(fit).Fill()
									} else {
										a.queueHTMLThumbnailCapture(e, false)
										lbl := e.Kind.DisplayLabel()
										if st.isThumbPending(e.ID) {
											lbl = "Rendering…"
										}
										ui.Box(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
											ui.Text(c, lbl).FontSize(10.5).FontWeight(700).TextColor(tc.TextMuted)
										})
									}
									// Monochrome translucent type badge (top-right)
									ui.Row(c).Absolute().Top(8).Right(8).Height(18).Padding(0, 6).Radius(4).
										Background(ui.Hex("#080A0E").Alpha(0.72)).AlignItems(ui.Center).Children(func() {
										ui.Text(c, e.Kind.DisplayLabel()).FontSize(8.5).FontWeight(700).TextColor(ui.Hex("#F8FAFC"))
									})
									if e.Starred {
										ui.Row(c).Absolute().Top(8).Left(8).Children(func() {
											ui.Icon(c, icons.TablerStar).Width(13).Height(13).TextColor(tc.Warn)
										})
									}
								})

								ui.Column(c).Padding(10, 11).Gap(5).Children(func() {
									ui.Text(c, e.Title).FontSize(12).FontWeight(600).TextColor(tc.Text).SingleLine()
									ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
										ui.Row(c).Height(17).Padding(0, 5).Radius(4).Background(tc.PaneSubtle).
											BorderWidth(1).BorderColor(tc.BorderSubtle).AlignItems(ui.Center).Children(func() {
											ui.Text(c, fmt.Sprintf("v%d", e.ActiveVersion)).FontSize(9).FontWeight(600).TextColor(tc.TextMuted)
										})
										ui.Box(c).Grow(1)
										ui.Text(c, formatRelativeTimeShort(e.UpdatedAt)).FontSize(10).TextColor(tc.TextMuted)
									})
								})
							})
							if card.Clicked() {
								st.VaultSelectedID = e.ID
								st.VaultPreviewVer = e.ActiveVersion
							}
						}
					})
				}
			})
		})

		// Right 300px Artifact Details & Visual Version Timeline
		a.renderStudioVaultDetails(c, tc, st)
	})
}

func (a *AppUI) renderStudioVaultDetails(c *ui.Context, tc theme.ThemeColors, st *StudioV2State) {
	ui.Column(c.Key("studio-vault-details")).Width(StudioVaultInspectorWidth).FillHeight().Shrink(0).
		Background(tc.Pane).BorderWidth(0, 0, 0, 1).BorderColor(tc.BorderSubtle).Children(func() {

		if st.VaultSelectedID == "" || st.Store == nil {
			ui.Column(c).Grow(1).AlignItems(ui.Center).Justify(ui.Center).Padding(24).Children(func() {
				ui.Text(c, "Select an artifact to inspect details & version history.").
					FontSize(11.5).TextColor(tc.TextMuted)
			})
			return
		}
		m, err := st.Store.Get(st.VaultSelectedID)
		if err != nil {
			return
		}
		if st.VaultEditingID != m.ID {
			st.VaultEditingID = m.ID
			st.VaultTitleDraft = m.Title
			st.VaultPreviewVer = m.ActiveVersion
		}
		vers, _ := st.Store.ListVersions(m.ID)

		ui.Scroll(c.Key("vault-details-scroll")).Grow(1).FillWidth().Padding(14).Children(func() {
			ui.Column(c).Gap(12).FillWidth().Children(func() {
				// Large Preview
				ui.Box(c).FillWidth().Height(152).Radius(9).Background(tc.StudioMat).
					BorderWidth(1).BorderColor(tc.Border).Clip().Children(func() {
					coverPath := st.Store.CoverPath(m.ID)
					if st.VaultPreviewVer > 0 && st.VaultPreviewVer != m.ActiveVersion {
						alt := filepath.Join(st.Store.ArtifactDir(m.ID), "versions", fmt.Sprintf("v%d", st.VaultPreviewVer), "thumb.png")
						if fileExists(alt) {
							coverPath = alt
						}
					}
					if src := st.loadThumb(coverPath); src != nil {
						fit := ui.Cover
						if m.Kind == corestudio.KindPaint {
							fit = ui.Contain
						}
						ui.Image(c, src).Fit(fit).Fill()
					} else {
						ui.Box(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
							ui.Text(c, m.Kind.DisplayLabel()).FontSize(12).FontWeight(700).TextColor(tc.TextMuted)
						})
					}
				})

				// Editable Title + Star Toggle
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					titleIn := ui.TextInput(c.Key("vault-title-edit"), &st.VaultTitleDraft).Grow(1).FontSize(12.5)
					if titleIn.Submitted() && strings.TrimSpace(st.VaultTitleDraft) != "" {
						m.Title = strings.TrimSpace(st.VaultTitleDraft)
						_ = st.Store.UpdateManifest(m)
					}
					starBtn := IconButton(c, tc, icons.TablerStar, 15)
					starBtn.Tooltip("Toggle Star")
					if m.Starred {
						starBtn.Background(tc.WarnBg)
					}
					if starBtn.Clicked() {
						m.Starred = !m.Starred
						_ = st.Store.UpdateManifest(m)
					}
				})

				// Metadata Row
				ui.Text(c, fmt.Sprintf("%s · %s · %s · Modified %s",
					formatStudioBytes(m.SizeBytes), m.AspectRatio, m.Kind.DisplayLabel(), formatRelativeTimeShort(m.UpdatedAt))).
					FontSize(10.5).TextColor(tc.TextMuted)

				// Editable Tags
				ui.Column(c).Gap(6).Children(func() {
					ui.Row(c).Wrap().Gap(5).Children(func() {
						for _, tag := range m.Tags {
							tVal := tag
							pill := ui.Row(c.Key("vtag-"+tVal)).Height(20).Padding(0, 7).Gap(4).Radius(999).
								Background(tc.PaneSubtle).BorderWidth(1).BorderColor(tc.BorderSubtle).AlignItems(ui.Center)
							pill.Children(func() {
								ui.Text(c, "#"+tVal).FontSize(9.5).FontWeight(500).TextColor(tc.TextMuted)
								rm := ui.Box(c.Key("vtag-rm-" + tVal)).Cursor(ui.CursorPointer)
								rm.Children(func() {
									ui.Icon(c, icons.TablerX).Width(9).Height(9).TextColor(tc.IconMuted)
								})
								if rm.Clicked() {
									next := make([]string, 0, len(m.Tags))
									for _, existing := range m.Tags {
										if existing != tVal {
											next = append(next, existing)
										}
									}
									m.Tags = next
									_ = st.Store.UpdateManifest(m)
								}
							})
						}
					})
					tagIn := ui.TextInput(c.Key("vault-tag-add"), &st.VaultTagInput).Placeholder("Add tag + Enter").FontSize(10.5).FillWidth()
					if tagIn.Submitted() && strings.TrimSpace(st.VaultTagInput) != "" {
						m.Tags = append(m.Tags, strings.TrimSpace(st.VaultTagInput))
						st.VaultTagInput = ""
						_ = st.Store.UpdateManifest(m)
					}
				})

				ui.Box(c).Height(1).FillWidth().Background(tc.BorderSubtle)

				// Visual Version History Timeline
				ui.Text(c, "VERSION HISTORY").FontSize(10).FontWeight(700).LetterSpacing(0.6).TextColor(tc.TextMuted)
				ui.Column(c.Key("vault-version-timeline")).Gap(8).FillWidth().Children(func() {
					for _, ver := range vers {
						v := ver
						isCur := v.Number == m.ActiveVersion
						isPrev := v.Number == st.VaultPreviewVer
						row := ui.Row(c.Key(fmt.Sprintf("vver-%d", v.Number))).Padding(6, 8).Gap(8).Radius(8).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).BorderWidth(1)
						if isPrev {
							row.Background(tc.RunningBg).BorderColor(tc.Running.Alpha(0.45))
						} else {
							row.Background(tc.PaneSubtle).BorderColor(tc.BorderSubtle)
						}
						row.Children(func() {
							vThumb := filepath.Join(st.Store.ArtifactDir(m.ID), v.ThumbPath)
							ui.Box(c).Size(38, 24).Radius(4).Background(tc.StudioMat).Clip().Shrink(0).Children(func() {
								if src := st.loadThumb(vThumb); src != nil {
									ui.Image(c, src).Fit(ui.Cover).Fill()
								}
							})
							ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
								lbl := fmt.Sprintf("v%d · %s", v.Number, v.Label)
								if isCur {
									lbl += " · Current"
								}
								ui.Text(c, lbl).FontSize(10.5).FontWeight(600).TextColor(tc.Text).SingleLine()
								ui.Text(c, formatRelativeTimeShort(v.CreatedAt)).FontSize(9.5).TextColor(tc.TextMuted)
							})
						})
						if row.Clicked() {
							st.VaultPreviewVer = v.Number
						}
						row.ContextMenu(func(menu *ui.Menu) {
							if !isCur && menu.Item(fmt.Sprintf("Restore v%d", v.Number)).Chosen() {
								if _, err := st.Store.RestoreVersion(m.ID, v.Number); err == nil {
									st.VaultPreviewVer = v.Number
									st.LoadedPaintArtifactID = ""
									st.LoadedPaintVersion = 0
									a.queueToast(ui.Toast{Title: fmt.Sprintf("Restored v%d", v.Number), Type: "success"})
								}
							}
							if menu.Item(fmt.Sprintf("Branch v%d as New Artifact", v.Number)).Chosen() {
								if br, err := st.Store.BranchFromVersion(m.ID, v.Number, ""); err == nil {
									st.VaultSelectedID = br.ID
									a.queueToast(ui.Toast{Title: "Branched Artifact", Description: br.Title, Type: "success"})
								}
							}
						})
					}
				})
			})
		})

		// Primary Action Footer (3 Clean Buttons)
		ui.Column(c.Key("vault-details-footer")).Padding(12, 14).Gap(6).
			Background(tc.PaneSubtle).BorderWidth(1, 0, 0, 0).BorderColor(tc.BorderSubtle).Children(func() {
			openLbl := "Open in Canvas"
			if m.Kind == corestudio.KindPaint {
				openLbl = "Open in Paint"
			}
			openBtn := ui.Row(c.Key("vault-act-open")).Height(32).FillWidth().Radius(7).
				Background(tc.Running).AlignItems(ui.Center).Justify(ui.Center).Gap(6).Cursor(ui.CursorPointer)
			openBtn.Children(func() {
				ui.Text(c, openLbl).FontSize(12).FontWeight(600).TextColor(tc.TextInverse)
			})
			if openBtn.Clicked() {
				st.openArtifact(m.ID)
			}

			ui.Row(c).Gap(6).FillWidth().Children(func() {
				expBtn := ui.Row(c.Key("vault-act-export")).Height(28).Grow(1).Radius(7).
					Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				expBtn.Children(func() {
					ui.Text(c, "Export Bundle").FontSize(11).FontWeight(600).TextColor(tc.Text)
				})
				if expBtn.Clicked() {
					st.ActiveArtifactID = m.ID
					st.ShowExportModal = true
				}

				sendBtn := ui.Row(c.Key("vault-act-send-agent")).Height(28).Grow(1).Radius(7).
					Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).
					AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
				sendBtn.Children(func() {
					ui.Text(c, "Send to Agent").FontSize(11).FontWeight(600).TextColor(tc.Text)
				})
				if sendBtn.Clicked() {
					a.studioSendArtifactToAgent(m)
				}
			})

			// Secondary utility link row
			ui.Row(c).Gap(12).Justify(ui.Center).Children(func() {
				openCode := ui.Box(c.Key("vault-act-editor")).Cursor(ui.CursorPointer)
				openCode.Children(func() {
					ui.Text(c, "Open Source in Editor").FontSize(10).TextColor(tc.TextMuted)
				})
				if openCode.Clicked() {
					a.studioOpenArtifactInCodeEditor(m)
				}
				if m.Kind != corestudio.KindPaint {
					refreshPrev := ui.Box(c.Key("vault-act-refresh-prev")).Cursor(ui.CursorPointer)
					refreshPrev.Children(func() {
						lbl := "Refresh Preview"
						if st.isThumbPending(m.ID) {
							lbl = "Rendering…"
						}
						ui.Text(c, lbl).FontSize(10).TextColor(tc.Running)
					})
					if refreshPrev.Clicked() {
						a.queueHTMLThumbnailCapture(corestudio.StudioIndexEntry{
							ID:            m.ID,
							Kind:          m.Kind,
							ActiveVersion: m.ActiveVersion,
							CoverPath:     st.Store.CoverPath(m.ID),
						}, true)
					}
				}
			})
		})
	})
}

func formatStudioBytes(n int64) string {
	switch {
	case n >= 1024*1024:
		return fmt.Sprintf("%.1f MB", float64(n)/(1024*1024))
	case n >= 1024:
		return fmt.Sprintf("%.0f KB", float64(n)/1024)
	default:
		return fmt.Sprintf("%d B", n)
	}
}

func formatRelativeTimeShort(t time.Time) string {
	if t.IsZero() {
		return "just now"
	}
	d := time.Since(t)
	switch {
	case d < time.Minute:
		return "just now"
	case d < time.Hour:
		return fmt.Sprintf("%dm ago", int(d.Minutes()))
	case d < 24*time.Hour:
		return fmt.Sprintf("%dh ago", int(d.Hours()))
	default:
		return fmt.Sprintf("%dd ago", int(d.Hours()/24))
	}
}
