package ui

import (
	"fmt"
	"path/filepath"
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/git"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
)

// renderGitPane renders the full Source Control pane with Changes, History, and Branches tabs.
func (a *AppUI) renderGitPane(c *ui.Context) {
	gm := a.Git
	if gm == nil {
		return
	}
	tc := a.ThemeMgr.Colors()

	if a.Workspace == nil || a.Workspace.RootDir == "" {
		ui.Column(c).Grow(1).Center().Gap(8).Children(func() {
			ui.Icon(c, icons.TablerFolder).Width(22).Height(22).TextColor(tc.IconMuted)
			ui.Text(c, "No folder opened").FontSize(12).TextColor(tc.TextMuted)
		})
		return
	}

	// Git operations run against the local working tree only, exactly as
	// forge-ade skips git for ssh:// workspaces.
	if strings.HasPrefix(a.Workspace.RootDir, "ssh://") {
		ui.Column(c).Grow(1).Center().Gap(8).Padding(20).Children(func() {
			ui.Icon(c, icons.TablerGitBranch).Width(32).Height(32).TextColor(tc.IconMuted)
			ui.Text(c, "Git is unavailable over SSH").FontSize(13).FontWeight(600).TextColor(tc.TextMuted)
			ui.Text(c, "Source control works on local workspaces only. Disconnect to use git.").FontSize(12).TextColor(tc.TextMuted).MaxWidth(240)
		})
		return
	}

	ui.Column(c).Fill().Children(func() {
		// Render from a point-in-time snapshot; Refresh/Fetch/Pull/Push run on
		// goroutines and publish under the manager's lock.
		snap := gm.Snapshot()

		// Header row with Branch pill + Remotes (Fetch, Pull, Push) + Refresh
		ui.Row(c).Height(40).Padding(0, 10).Gap(6).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
			ui.Text(c, "Source Control").FontSize(12).FontWeight(600)

			if snap.Branch != "" {
				branchPill := ui.Row(c).Height(24).Radius(4).Padding(0, 6).Gap(4).AlignItems(ui.Center).
					Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3)).Cursor(ui.CursorPointer)
				branchPill.Children(func() {
					ui.Icon(c, icons.TablerGitBranch).Width(11).Height(11).TextColor(tc.Accent)
					ui.Text(c, snap.Branch).FontSize(11).FontWeight(600).TextColor(tc.Accent)
				})
				if branchPill.Clicked() {
					a.ShowBranchModal = true
				}
			}

			ui.Box(c).Grow(1)

			// Remote op buttons: spinner while their goroutine is running.
			remoteBtn := func(label string, icon *ui.SVG, busy bool, run func() error, doneTitle, doneType string) {
				b := ui.Row(c).Height(24).Radius(4).Padding(0, 6).Gap(3).AlignItems(ui.Center).
					Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
				b.Children(func() {
					if busy {
						ui.Spinner(c).Size(10, 10).Label(label)
					} else {
						ui.Icon(c, icon).Width(10).Height(10).TextColor(tc.IconMuted)
					}
					ui.Text(c, label).FontSize(10).TextColor(tc.Text)
				})
				if b.Hovered() && !busy {
					b.Background(tc.Text.Alpha(0.06))
				}
				if b.Clicked() && !busy {
					go func() {
						err := run()
						if err != nil {
							a.queueToast(ui.Toast{Title: label + " Error", Description: err.Error(), Type: "error"})
						} else {
							a.queueToast(ui.Toast{Title: doneTitle, Type: doneType})
						}
					}()
				}
			}
			remoteBtn("Fetch", icons.TablerArrowDown, snap.IsFetching, func() error { return gm.Fetch() }, "Fetched Remotes", "info")
			remoteBtn("Pull", icons.TablerArrowDown, snap.IsPulling, func() error { return gm.Pull() }, "Pull Completed", "success")
			remoteBtn("Push", icons.TablerArrowUp, snap.IsPushing, func() error { return gm.Push() }, "Pushed to Remote", "success")

			// Refresh button
			refreshBtn := ui.Row(c).Size(24, 24).Radius(4).AlignItems(ui.Center).Justify(ui.Center).
				Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
			refreshBtn.Children(func() {
				ui.Icon(c, icons.TablerRefresh).Width(11).Height(11).TextColor(tc.IconMuted)
			})
			if refreshBtn.Hovered() {
				refreshBtn.Background(tc.Text.Alpha(0.06))
			}
			if refreshBtn.Clicked() {
				gm.RefreshAsync()
			}
		})

		// Subtabs: Changes, History, Branches
		ui.Row(c).Height(34).Padding(0, 8).Gap(4).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
			subtabs := []struct {
				Tab   int
				Label string
				Icon  *ui.SVG
			}{
				{git.GitTabChanges, fmt.Sprintf("Changes (%d)", len(snap.Conflicts)+len(snap.Staged)+len(snap.Unstaged)+len(snap.Untracked)), icons.TablerFileDiff},
				{git.GitTabHistory, "History", icons.TablerHistory},
				{git.GitTabBranches, "Branches", icons.TablerGitBranch},
			}
			for _, st := range subtabs {
				thisTab := st
				isSel := gm.ActiveTab == thisTab.Tab
				tabBtn := ui.Row(c.Key("subtab-"+thisTab.Label)).Height(24).Radius(4).Padding(0, 8).Gap(4).AlignItems(ui.Center)
				tabBtn.Children(func() {
					ui.Icon(c, thisTab.Icon).Width(11).Height(11).TextColor(tc.IconMuted)
					ui.Text(c, thisTab.Label).FontSize(11).FontWeight(500)
				})
				if isSel {
					tabBtn.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
				}
				if tabBtn.Clicked() {
					gm.ActiveTab = thisTab.Tab
				}
			}
		})

		switch gm.ActiveTab {
		case git.GitTabChanges:
			a.renderChangesPane(c)
		case git.GitTabHistory:
			ui.Column(c).Grow(1).FillHeight().Children(func() {
				// Commit List
				ui.Scroll(c).Height(minF(220, float32(len(snap.Commits))*38+10)).Children(func() {
					ui.Column(c).Padding(4, 6).Gap(2).Children(func() {
						for _, commit := range snap.Commits {
							cm := commit
							isSel := snap.SelectedCommitHash == cm.Hash
							row := ui.Column(c.Key("commit-"+cm.Hash)).Radius(6).Padding(6, 8).Gap(2)
							row.Children(func() {
								ui.Text(c, cm.Message).FontSize(11).FontWeight(600).SingleLine().TextColor(tc.Text)
								ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
									ui.Text(c, cm.AuthorName).FontSize(10).TextColor(tc.TextMuted)
									ui.Box(c).Grow(1)
									ui.Text(c, cm.ShortHash).FontSize(10).FontWeight(600).TextColor(tc.Accent)
								})
							})
							if isSel {
								row.Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3))
							} else if row.Hovered() {
								row.Background(tc.Text.Alpha(0.04))
							}
							if row.Clicked() {
								gm.SelectCommit(cm.Hash)
							}
						}
					})
				})

				// Commit Diff Viewer (when a commit is selected)
				if snap.SelectedCommitHash != "" {
					ui.Column(c).Grow(1).FillHeight().Children(func() {
						ui.Row(c).Height(28).Padding(0, 8).Gap(6).AlignItems(ui.Center).
							Background(tc.SurfaceRaised).BorderWidth(1, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
							ui.Icon(c, icons.TablerGitCommit).Width(11).Height(11).TextColor(tc.Accent)
							shortH := snap.SelectedCommitHash
							if len(shortH) > 8 {
								shortH = shortH[:8]
							}
							ui.Text(c, fmt.Sprintf("Commit Diff (%s)", shortH)).FontSize(11).FontWeight(600).TextColor(tc.Text)
						})

						if snap.LoadingCommitDiff {
							ui.Column(c).Grow(1).Center().Children(func() {
								ui.Text(c, "Loading commit diff...").FontSize(11).TextColor(tc.TextMuted)
							})
						} else if snap.SelectedCommitDiff != "" {
							if d := a.Editor.OpenPatchDiff("commit.diff", snap.SelectedCommitDiff, a.ThemeMgr); d != nil {
								renderDrawerDiff(c, d)
							}
						} else {
							ui.Column(c).Grow(1).Center().Children(func() {
								ui.Text(c, "No diff in this commit").FontSize(11).TextColor(tc.TextMuted)
							})
						}
					})
				}
			})
		case git.GitTabBranches:
			ui.Column(c).Grow(1).Children(func() {
				// Create branch, as forge-ade's BranchSelector does
				ui.Row(c).Padding(8, 10, 4, 10).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.TextInput(c, &gm.NewBranchName).Placeholder("New branch name…").Grow(1)
					createBtn := ui.Row(c).Height(26).Radius(6).Padding(0, 10).Gap(4).AlignItems(ui.Center).
						Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3))
					createBtn.Children(func() {
						ui.Icon(c, icons.TablerPlus).Width(11).Height(11).TextColor(tc.Accent)
						ui.Text(c, "Create").FontSize(10).FontWeight(600).TextColor(tc.Accent)
					})
					if createBtn.Clicked() && strings.TrimSpace(gm.NewBranchName) != "" {
						name := strings.TrimSpace(gm.NewBranchName)
						gm.NewBranchName = ""
						go func() {
							if err := gm.CreateBranch(name); err != nil {
								a.queueToast(ui.Toast{Title: "Branch Error", Description: err.Error(), Type: "error"})
							} else {
								a.queueToast(ui.Toast{Title: "Branch Created", Description: name, Type: "success"})
							}
						}()
					}
				})
				ui.Scroll(c).Grow(1).Padding(8).Children(func() {
					ui.Column(c).Gap(2).Children(func() {
						for _, b := range snap.Branches {
							branch := b
							isCurrent := branch == snap.Branch
							row := ui.Row(c.Key("branch-"+branch)).Height(30).Radius(6).Padding(0, 8).Gap(6).AlignItems(ui.Center)
							row.Children(func() {
								ui.Icon(c, icons.TablerGitBranch).Width(12).Height(12).TextColor(tc.IconMuted)
								ui.Text(c, branch).FontSize(11).FontWeight(500).Grow(1).SingleLine()
								if isCurrent {
									Badge(c, tc, "HEAD", tc.Accent)
								}
							})
							if isCurrent {
								row.Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.3))
							} else if row.Hovered() {
								row.Background(tc.Text.Alpha(0.04))
							}
							if row.Clicked() && !isCurrent {
								a.checkoutBranch(branch)
							}
						}
					})
				})
			})
		}
	})
}

// renderDatabasePane renders SQLite / DuckDB inspector and query console.
// All manager state is read through one per-frame Snapshot: ScanDatabases,
// Inspect, SelectTable and ExecuteQuery run on goroutines and mutate the
// fields under the manager's lock (they can nil out Info / QueryResult
// between a direct check and its use, which crashes the frame).
func (a *AppUI) renderDatabasePane(c *ui.Context) {
	dm := a.Database
	if dm == nil {
		return
	}
	tc := a.ThemeMgr.Colors()
	snap := dm.Snapshot()

	ui.Column(c).Fill().Children(func() {
		ui.Row(c).Height(40).Gap(8).Padding(0, 12).AlignItems(ui.Center).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.TablerDatabase).Width(14).Height(14).TextColor(tc.Accent)
				ui.Text(c, "Database").FontSize(12.5).FontWeight(600).TextColor(tc.Text)
			})
			if snap.Info != nil {
				ui.Text(c, fmt.Sprintf("%s (%s)", snap.Info.FileName, snap.Info.Type)).FontSize(11).TextColor(tc.Accent).SingleLine()
			}
			ui.Box(c).Grow(1)
			rescanBtn := ui.Row(c.Key("db-rescan")).Height(24).Radius(6).Padding(0, 8).Gap(4).AlignItems(ui.Center).
				Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
			rescanBtn.Children(func() {
				ui.Icon(c, icons.TablerRefresh).Width(11).Height(11).TextColor(tc.IconMuted)
				ui.Text(c, "Rescan").FontSize(11).TextColor(tc.Text)
			})
			if rescanBtn.Hovered() {
				rescanBtn.Background(tc.SurfaceRaised)
			}
			if rescanBtn.Clicked() {
				go dm.ScanDatabases()
			}
		})

		if len(snap.Databases) == 0 {
			ui.Column(c).Grow(1).Center().Padding(20).Gap(8).Children(func() {
				ui.Icon(c, icons.TablerDatabase).Width(28).Height(28).TextColor(tc.IconMuted)
				ui.Text(c, "No SQLite / DuckDB databases detected").FontSize(13).FontWeight(600).TextColor(tc.Text)
				ui.Text(c, "Add a .sqlite, .sqlite3, .db, or .duckdb file to your workspace.").FontSize(11.5).TextColor(tc.TextMuted)
			})
			return
		}

		// Database file switcher strip when workspace contains database files.
		ui.Row(c).Height(32).Padding(0, 12).Gap(6).AlignItems(ui.Center).
			BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Background(tc.Surface).Children(func() {
			ui.Text(c, "DB:").FontSize(10).FontWeight(700).TextColor(tc.TextMuted)
			ui.ScrollHorizontal(c).Grow(1).Scrollbars(false).Children(func() {
				ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
					for _, dbPath := range snap.Databases {
						p := dbPath
						isSel := (p == snap.ActiveDBPath)
						pill := ui.Row(c.Key("db-switch-"+p)).Height(22).Radius(4).Padding(0, 8).AlignItems(ui.Center).Cursor(ui.CursorPointer)
						pill.Children(func() {
							txt := ui.Text(c, filepath.Base(p)).FontSize(11)
							if isSel {
								txt.FontWeight(600).TextColor(tc.AccentForeground)
							} else {
								txt.TextColor(tc.Text)
							}
						})
						if isSel {
							pill.Background(tc.Accent)
						} else if pill.Hovered() {
							pill.Background(tc.SurfaceRaised)
						}
						pill.Tooltip(p)
						if pill.Clicked() && !isSel {
							go dm.Inspect(p)
						}
					}
				})
			})
		})

		renderSQLConsole := func() {
			// The text input binds to a frame-local copy of the query; edits
			// sync back through SetSQLQuery (locked) so the ExecuteQuery
			// goroutine's locked read of dm.SQLQuery stays race-free.
			sqlQuery := snap.SQLQuery
			ui.Column(c).Grow(1).FillHeight().Children(func() {
				ui.Column(c).Padding(8, 12).Gap(6).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
					in := ui.TextInputBase(c, &sqlQuery).Placeholder("SELECT * FROM table LIMIT 25;").Grow(1)
					if in.Submitted() && !snap.IsExecuting {
						dm.SetSQLQuery(sqlQuery)
						go dm.ExecuteQuery()
					}

					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						runBtn := ui.Row(c.Key("db-exec")).Height(26).Radius(6).Padding(0, 10).Gap(5).AlignItems(ui.Center).
							Background(tc.Accent).Cursor(ui.CursorPointer)
						runBtn.Children(func() {
							ui.Icon(c, icons.TablerPlayerPlay).Width(11).Height(11).TextColor(tc.AccentForeground)
							ui.Text(c, "Execute").FontSize(11).FontWeight(600).TextColor(tc.AccentForeground)
						})
						if runBtn.Hovered() {
							runBtn.Background(tc.Accent.Alpha(0.85))
						}
						if runBtn.Clicked() {
							dm.SetSQLQuery(sqlQuery)
							go dm.ExecuteQuery()
						}
						ui.Box(c).Grow(1)
						if snap.StatusMsg != "" {
							ui.Text(c, snap.StatusMsg).FontSize(11).TextColor(tc.TextMuted)
						}
					})
				})

				if qr := snap.QueryResult; qr != nil && len(qr.Columns) > 0 {
					ui.ScrollBoth(c).Grow(1).Padding(6, 10).Children(func() {
						ui.Row(c).Padding(4, 6).Background(tc.Surface).Radius(4).Children(func() {
							for _, col := range qr.Columns {
								ui.Text(c, col).FontWeight(600).FontSize(11).TextColor(tc.Text).Width(100)
							}
						})

						for i, r := range qr.Rows {
							if r == nil {
								continue
							}
							ui.Row(c.Key(fmt.Sprintf("dbrow-%d", i))).Padding(3, 6).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
								for _, col := range qr.Columns {
									valStr := fmt.Sprintf("%v", r[col])
									if len(valStr) > 40 {
										valStr = valStr[:37] + "…"
									}
									ui.Text(c, valStr).FontSize(11).TextColor(tc.Text).Width(100)
								}
							})
						}
					})
				}
			})
			// Persist any in-frame edits back to the manager under lock.
			if sqlQuery != snap.SQLQuery {
				dm.SetSQLQuery(sqlQuery)
			}
		}

		if a.RightDrawerWidth < 460 {
			// Stacked: table pills at top + SQL console below
			if snap.Info != nil && len(snap.Info.Tables) > 0 {
				ui.Row(c).Height(32).Padding(0, 8).AlignItems(ui.Center).Gap(6).
					BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Background(tc.Surface).Children(func() {
					ui.Text(c, "TABLE:").FontSize(9).FontWeight(700).TextColor(tc.TextMuted)
					ui.ScrollHorizontal(c).Grow(1).Gap(3).AlignItems(ui.Center).Children(func() {
						for _, tb := range snap.Info.Tables {
							tName := tb.Name
							isSel := (tName == snap.ActiveTable)
							pill := ui.Row(c.Key("db-pill-"+tName)).Height(22).Radius(4).Padding(0, 6).Gap(4).AlignItems(ui.Center).Cursor(ui.CursorPointer)
							pill.Children(func() {
								txt := ui.Text(c, tName).FontSize(11)
								cnt := ui.Text(c, fmt.Sprintf("%d", tb.RowCount)).FontSize(9)
								if isSel {
									txt.FontWeight(600).TextColor(tc.AccentForeground)
									cnt.TextColor(tc.AccentForeground.Alpha(0.85))
								} else {
									txt.TextColor(tc.Text)
									cnt.TextColor(tc.TextMuted)
								}
							})
							if isSel {
								pill.Background(tc.Accent)
							} else if pill.Hovered() {
								pill.Background(tc.SurfaceRaised)
							}
							if pill.Clicked() {
								go dm.SelectTable(tName)
							}
						}
					})
				})
			}
			renderSQLConsole()
		} else {
			// Side by side with compact tables column (136px)
			ui.Row(c).Grow(1).AlignItems(ui.Stretch).Children(func() {
				ui.Column(c).Width(136).Background(tc.Surface).BorderWidth(0, 1, 0, 0).BorderColor(tc.Border).Children(func() {
					ui.Row(c).Padding(8, 10).Children(func() {
						ui.Text(c, "TABLES").FontSize(10).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted)
					})

					if snap.Info != nil {
						ui.Scroll(c).Grow(1).Padding(2, 6).Children(func() {
							for _, tb := range snap.Info.Tables {
								tName := tb.Name
								isSel := tName == snap.ActiveTable
								row := ui.Row(c.Key("db-table-"+tName)).Padding(4, 6).Radius(5).Gap(4).AlignItems(ui.Center).Cursor(ui.CursorPointer)
								row.Children(func() {
									icColor := tc.IconMuted
									if isSel {
										icColor = tc.AccentForeground
									}
									ui.Icon(c, icons.TablerTable).Width(12).Height(12).TextColor(icColor)
									txt := ui.Text(c, tName).FontSize(11).Grow(1).SingleLine()
									cnt := ui.Text(c, fmt.Sprintf("%d", tb.RowCount)).FontSize(10)
									if isSel {
										txt.FontWeight(600).TextColor(tc.AccentForeground)
										cnt.TextColor(tc.AccentForeground.Alpha(0.85))
									} else {
										txt.TextColor(tc.Text)
										cnt.TextColor(tc.TextMuted)
									}
								})
								if isSel {
									row.Background(tc.Accent)
								} else if row.Hovered() {
									row.Background(tc.SurfaceRaised)
								}
								if row.Clicked() {
									go dm.SelectTable(tName)
								}
							}
						})
					}
				})

				renderSQLConsole()
			})
		}
	})
}

func (a *AppUI) checkoutBranch(branch string) {
	gm := a.Git
	if gm == nil {
		return
	}
	go func() {
		if err := gm.SwitchBranch(branch); err != nil {
			a.queueToast(ui.Toast{Title: "Checkout Failed", Description: err.Error(), Type: "error"})
			if a.Window != nil {
				a.Window.Invalidate()
			}
			return
		}
		// Publish state mutations on the UI thread; the workspace rescan
		// (potentially slow over remote file systems) stays off-thread.
		a.runOnUI(func() {
			if a.Workspace != nil {
				a.Workspace.GitBranch = branch
			}
			a.ShowBranchModal = false
		})
		if a.Workspace != nil {
			a.Workspace.Refresh()
		}
		if a.Window != nil {
			a.Window.Invalidate()
		}
	}()
}

func (a *AppUI) createBranch(branch string) {
	gm := a.Git
	name := strings.TrimSpace(branch)
	if gm == nil || name == "" {
		return
	}
	go func() {
		if err := gm.CreateBranch(name); err != nil {
			a.queueToast(ui.Toast{Title: "Create Branch Failed", Description: err.Error(), Type: "error"})
			if a.Window != nil {
				a.Window.Invalidate()
			}
			return
		}
		a.runOnUI(func() {
			if a.Workspace != nil {
				a.Workspace.GitBranch = name
			}
			a.ShowBranchModal = false
		})
		if a.Workspace != nil {
			a.Workspace.Refresh()
		}
		if a.Window != nil {
			a.Window.Invalidate()
		}
	}()
}
