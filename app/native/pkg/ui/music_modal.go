package ui

import (
	"fmt"
	"strings"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/core/music"
)

func (a *AppUI) pickMusicFilesAsync() {
	if a.Engine == nil || a.Engine.MusicMgr == nil {
		return
	}
	mgr := a.Engine.MusicMgr
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:    "Add Local Audio File(s)",
			Multiple: true,
			Filters: []mygo.FileFilter{
				{Name: "Audio Files", Extensions: []string{"mp3", "m4a", "wav", "flac", "aac", "ogg", "opus", "aiff"}},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		added := mgr.AddFiles(paths)
		a.runOnUI(func() {
			if added > 0 {
				a.queueToast(ui.Toast{Title: "Added to Playlist", Description: fmt.Sprintf("%d track(s) added", added), Type: "success"})
			}
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) pickMusicFolderAsync() {
	if a.Engine == nil || a.Engine.MusicMgr == nil {
		return
	}
	mgr := a.Engine.MusicMgr
	go func() {
		dirs, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Title:     "Add Music Folder",
			Directory: true,
		})
		if err != nil || len(dirs) == 0 {
			return
		}
		added := mgr.AddFolder(dirs[0])
		a.runOnUI(func() {
			if added > 0 {
				a.queueToast(ui.Toast{Title: "Folder Imported", Description: fmt.Sprintf("%d track(s) added", added), Type: "success"})
			} else {
				a.queueToast(ui.Toast{Title: "No Audio Found", Description: "No supported audio files in folder", Type: "info"})
			}
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) renderMusicModal(c *ui.Context) {
	if !a.ShowMusicModal || a.Engine == nil || a.Engine.MusicMgr == nil {
		return
	}
	tc := a.ThemeMgr.Colors()
	mgr := a.Engine.MusicMgr
	snap := mgr.Snapshot()

	if c.Shortcut(0, ui.KeyEscape) {
		a.ShowMusicModal = false
		return
	}

	a.modal(c, &a.ShowMusicModal, func() {
		panel := ui.Column(c.Key("music-modal")).Width(500).MaxHeight(540).Radius(14).
			Background(modalOpaqueSurface(tc)).BorderWidth(1).BorderColor(tc.Border).
			Shadow(0, 24, 72, -16, ui.RGBA(0, 0, 0, 0.55)).Clip()
		panel.Children(func() {
			// Header
			ui.Row(c).Padding(12, 14).Gap(8).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
				ui.Icon(c, icons.TablerMusic).Width(15).Height(15).TextColor(tc.Accent)
				ui.Text(c, "Local Music Playlist").FontSize(13.5).FontWeight(600).TextColor(tc.Text).Grow(1)
				ui.Text(c, fmt.Sprintf("%d tracks", len(snap.Tracks))).FontSize(11).TextColor(tc.TextMuted)

				addFilesBtn := ui.Row(c.Key("mus-add-files")).Height(26).Padding(0, 9).Radius(6).Gap(4).
					Background(tc.Accent.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.35)).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Select 1 or multiple audio files")
				addFilesBtn.Children(func() {
					ui.Icon(c, icons.TablerPlus).Width(11).Height(11).TextColor(tc.Accent)
					ui.Text(c, "Add Song(s)").FontSize(11).FontWeight(600).TextColor(tc.Accent)
				})
				if addFilesBtn.Clicked() {
					a.pickMusicFilesAsync()
				}

				addDirBtn := ui.Row(c.Key("mus-add-dir")).Height(26).Padding(0, 9).Radius(6).Gap(4).
					Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Import all audio files from a folder")
				addDirBtn.Children(func() {
					ui.Icon(c, icons.TablerFolderPlus).Width(11).Height(11).TextColor(tc.IconMuted)
					ui.Text(c, "Folder").FontSize(11).FontWeight(500).TextColor(tc.Text)
				})
				if addDirBtn.Clicked() {
					a.pickMusicFolderAsync()
				}
			})

			// Now Playing & Transport Controls
			ui.Column(c).Padding(12, 14).Gap(10).Background(tc.Surface.Alpha(0.55)).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.7)).Children(func() {
				curTitle := "No track selected"
				if snap.CurrentIdx >= 0 && snap.CurrentIdx < len(snap.Tracks) {
					curTitle = snap.Tracks[snap.CurrentIdx].Title
				}
				statusTxt := "Stopped"
				if snap.Playing && snap.Paused {
					statusTxt = "Paused"
				} else if snap.Playing {
					statusTxt = "Playing"
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
						ui.Text(c, curTitle).FontSize(12.5).FontWeight(600).TextColor(tc.Text).SingleLine()
						ui.Text(c, statusTxt).FontSize(10.5).TextColor(tc.TextMuted)
					})
					// Volume controls
					ui.Row(c).Gap(4).AlignItems(ui.Center).Children(func() {
						ui.Icon(c, icons.TablerVolume).Width(12).Height(12).TextColor(tc.TextMuted)
						volDown := ui.Row(c.Key("mus-vol-dn")).Size(20, 20).Radius(4).Background(tc.Canvas).
							BorderWidth(1).BorderColor(tc.Border.Alpha(0.7)).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
						volDown.Children(func() { ui.Text(c, "−").FontSize(11).TextColor(tc.Text) })
						if volDown.Clicked() {
							mgr.SetVolume(snap.Volume - 10)
						}
						ui.Text(c, fmt.Sprintf("%d%%", snap.Volume)).FontSize(10.5).Font("monospace").TextColor(tc.TextMuted)
						volUp := ui.Row(c.Key("mus-vol-up")).Size(20, 20).Radius(4).Background(tc.Canvas).
							BorderWidth(1).BorderColor(tc.Border.Alpha(0.7)).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
						volUp.Children(func() { ui.Text(c, "+").FontSize(11).TextColor(tc.Text) })
						if volUp.Clicked() {
							mgr.SetVolume(snap.Volume + 10)
						}
					})
				})

				// Transport row
				ui.Row(c).Gap(8).AlignItems(ui.Center).Justify(ui.SpaceBetween).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						shufBtn := ui.Row(c.Key("mus-shuffle")).Height(26).Padding(0, 8).Radius(6).Gap(4).
							AlignItems(ui.Center).Cursor(ui.CursorPointer)
						if snap.Shuffle {
							shufBtn.Background(tc.Accent.Alpha(0.16)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.4))
						} else {
							shufBtn.Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
						}
						shufBtn.Children(func() {
							col := tc.TextMuted
							if snap.Shuffle {
								col = tc.Accent
							}
							ui.Icon(c, icons.TablerArrowsShuffle).Width(12).Height(12).TextColor(col)
							ui.Text(c, "Shuffle").FontSize(10.5).TextColor(col)
						})
						if shufBtn.Clicked() {
							mgr.ToggleShuffle()
						}

						repBtn := ui.Row(c.Key("mus-repeat")).Height(26).Padding(0, 8).Radius(6).Gap(4).
							AlignItems(ui.Center).Cursor(ui.CursorPointer)
						repActive := snap.Repeat != music.RepeatOff
						if repActive {
							repBtn.Background(tc.Accent.Alpha(0.16)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.4))
						} else {
							repBtn.Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
						}
						repBtn.Children(func() {
							col := tc.TextMuted
							if repActive {
								col = tc.Accent
							}
							lbl := "Repeat: Off"
							if snap.Repeat == music.RepeatAll {
								lbl = "Repeat: All"
							} else if snap.Repeat == music.RepeatOne {
								lbl = "Repeat: 1"
							}
							ui.Icon(c, icons.TablerRepeat).Width(12).Height(12).TextColor(col)
							ui.Text(c, lbl).FontSize(10.5).TextColor(col)
						})
						if repBtn.Clicked() {
							mgr.CycleRepeat()
						}
					})

					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						prevBtn := ui.Row(c.Key("mus-prev")).Size(28, 28).Radius(6).Background(tc.Canvas).
							BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
						prevBtn.Children(func() {
							ui.Icon(c, icons.TablerPlayerTrackPrev).Width(13).Height(13).TextColor(tc.Text)
						})
						if prevBtn.Clicked() {
							_ = mgr.Prev()
						}

						playBtn := ui.Row(c.Key("mus-play")).Size(32, 32).Radius(8).Background(tc.Accent).
							AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
						playBtn.Children(func() {
							ic := icons.TablerPlayerPlay
							if snap.Playing && !snap.Paused {
								ic = icons.TablerPlayerPause
							}
							ui.Icon(c, ic).Width(14).Height(14).TextColor(tc.Canvas)
						})
						if playBtn.Clicked() {
							if err := mgr.TogglePlayPause(); err != nil && len(snap.Tracks) == 0 {
								a.pickMusicFilesAsync()
							}
						}

						nextBtn := ui.Row(c.Key("mus-next")).Size(28, 28).Radius(6).Background(tc.Canvas).
							BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
						nextBtn.Children(func() {
							ui.Icon(c, icons.TablerPlayerTrackNext).Width(13).Height(13).TextColor(tc.Text)
						})
						if nextBtn.Clicked() {
							_ = mgr.Next()
						}
					})
				})
			})

			// Tracklist
			ui.Scroll(c.Key("mus-list")).Grow(1).MaxHeight(300).Children(func() {
				ui.Column(c).Padding(6).Gap(2).Children(func() {
					if len(snap.Tracks) == 0 {
						ui.Column(c).Padding(28, 16).Center().Gap(6).Children(func() {
							ui.Icon(c, icons.TablerMusic).Width(24).Height(24).TextColor(tc.TextMuted.Alpha(0.5))
							ui.Text(c, "Playlist is empty").FontSize(12.5).FontWeight(600).TextColor(tc.Text)
							ui.Text(c, "Click Add Song(s) to pick one or many local audio files, or import a Folder.").
								FontSize(11).TextColor(tc.TextMuted)
						})
						return
					}
					for idx, tr := range snap.Tracks {
						i := idx
						t := tr
						isCur := i == snap.CurrentIdx
						row := ui.Row(c.Key("mus-trk-"+t.ID)).Height(32).Padding(0, 10).Radius(7).Gap(8).
							AlignItems(ui.Center).Cursor(ui.CursorPointer)
						if isCur {
							row.Background(tc.SidebarRowActive)
						} else if row.Hovered() {
							row.Background(tc.SidebarRowHover)
						}
						delClicked := false
						row.Children(func() {
							if isCur && snap.Playing && !snap.Paused {
								ui.Icon(c, icons.TablerPlayerPlay).Width(11).Height(11).TextColor(tc.Accent)
							} else {
								ui.Text(c, fmt.Sprintf("%d.", i+1)).FontSize(10.5).Font("monospace").TextColor(tc.TextMuted).Width(20)
							}
							titleCol := tc.Text
							if isCur {
								titleCol = tc.Accent
							}
							ui.Text(c, t.Title).FontSize(11.5).FontWeight(500).TextColor(titleCol).Grow(1).SingleLine()

							if row.Hovered() || isCur {
								delBtn := ui.Row(c.Key("mus-del-"+t.ID)).Size(20, 20).Radius(4).
									AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).Tooltip("Remove track")
								delBtn.Children(func() {
									ui.Icon(c, icons.TablerX).Width(11).Height(11).TextColor(tc.TextMuted)
								})
								if delBtn.Hovered() {
									delBtn.Background(tc.Error.Alpha(0.15))
								}
								if delBtn.Clicked() {
									delClicked = true
									mgr.RemoveTrack(t.ID)
								}
							}
						})
						if row.Clicked() && !delClicked {
							_ = mgr.PlayIndex(i)
						}
					}
				})
			})

			// Footer actions
			if len(snap.Tracks) > 0 {
				ui.Row(c).Padding(8, 14).AlignItems(ui.Center).Justify(ui.SpaceBetween).
					Background(tc.Surface.Alpha(0.4)).BorderWidth(1, 0, 0, 0).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
					ui.Text(c, strings.ToUpper(music.RepeatAll[:0])+"Local audio · zero-RAM native playback").FontSize(10).TextColor(tc.TextMuted)
					clrBtn := ui.Row(c.Key("mus-clear")).Height(22).Padding(0, 8).Radius(5).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					clrBtn.Children(func() {
						ui.Text(c, "Clear Playlist").FontSize(10.5).TextColor(tc.Error)
					})
					if clrBtn.Hovered() {
						clrBtn.Background(tc.Error.Alpha(0.12))
					}
					if clrBtn.Clicked() {
						mgr.Clear()
					}
				})
			}
		})
	})
}
