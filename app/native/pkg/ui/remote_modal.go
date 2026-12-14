package ui

import (
	"bytes"
	"context"
	"fmt"
	"image"
	"image/color"
	"image/png"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/remote"
	qrcode "github.com/skip2/go-qrcode"
)

func (a *AppUI) isRemoteRunning() bool {
	return a.Engine != nil && a.Engine.Remote() != nil
}

func (a *AppUI) openRemoteModal() {
	a.ShowRemoteModal = true
	if a.RemotePairingRole == "" {
		a.RemotePairingRole = string(remote.RoleFullControl)
	}
	if a.Engine != nil {
		a.RemoteStatusCache = a.Engine.RemoteStatus()
	}
}

func (a *AppUI) setRemotePairingURL(url string) {
	a.RemotePairingURL = url
	if url == "" {
		a.RemotePairingQRURL = ""
		a.RemotePairingQRImg = nil
		return
	}
	if a.RemotePairingQRURL == url && a.RemotePairingQRImg != nil {
		return
	}
	img, err := buildQRImageSource(url, 220)
	if err != nil {
		a.RemoteError = fmt.Sprintf("QR generation failed: %v", err)
		return
	}
	a.RemotePairingQRURL = url
	a.RemotePairingQRImg = img
}

func buildQRImageSource(content string, targetSize int) (ui.ImageSource, error) {
	q, err := qrcode.New(content, qrcode.Medium)
	if err != nil {
		return nil, err
	}
	q.DisableBorder = false
	bitmap := q.Bitmap()
	if len(bitmap) == 0 {
		return nil, fmt.Errorf("empty QR bitmap")
	}

	modules := len(bitmap)
	scale := targetSize / modules
	if scale < 4 {
		scale = 4
	}
	pxSize := modules * scale

	img := image.NewRGBA(image.Rect(0, 0, pxSize, pxSize))
	white := color.RGBA{R: 255, G: 255, B: 255, A: 255}
	black := color.RGBA{R: 0, G: 0, B: 0, A: 255}

	for y := 0; y < modules; y++ {
		row := bitmap[y]
		for x := 0; x < len(row); x++ {
			c := white
			if row[x] {
				c = black
			}
			y0, x0 := y*scale, x*scale
			for dy := 0; dy < scale; dy++ {
				for dx := 0; dx < scale; dx++ {
					img.SetRGBA(x0+dx, y0+dy, c)
				}
			}
		}
	}

	var buf bytes.Buffer
	if err := png.Encode(&buf, img); err != nil {
		return nil, err
	}
	return ui.DecodeBitmap(buf.Bytes())
}

func (a *AppUI) startRemoteAsync() {
	if a.RemoteLoading || a.Engine == nil {
		return
	}
	a.RemoteLoading = true
	a.RemoteError = ""
	role := remote.Role(a.RemotePairingRole)
	if !role.IsValid() {
		role = remote.RoleFullControl
	}
	eng := a.Engine
	a.installRemoteSessionHooks()

	go func() {
		st, err := eng.StartRemoteAuto(context.Background())
		var pairingURL string
		var pairingErr error
		if err == nil {
			var res remote.PairingResult
			res, pairingErr = eng.CreateRemotePairing(role, "Mobile PWA")
			if pairingErr == nil {
				pairingURL = res.URL
				st = eng.RemoteStatus()
			}
		}

		a.runOnUI(func() {
			a.RemoteLoading = false
			if err != nil {
				a.RemoteError = err.Error()
			} else {
				a.RemoteStatusCache = st
				if pairingErr != nil {
					a.RemoteError = pairingErr.Error()
				} else if pairingURL != "" {
					a.setRemotePairingURL(pairingURL)
				}
			}
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) stopRemoteAsync() {
	if a.RemoteLoading || a.Engine == nil {
		return
	}
	a.RemoteLoading = true
	a.RemoteError = ""
	eng := a.Engine

	go func() {
		err := eng.StopRemote()
		st := eng.RemoteStatus()
		a.runOnUI(func() {
			a.RemoteLoading = false
			if err != nil {
				a.RemoteError = err.Error()
			}
			a.RemoteStatusCache = st
			a.setRemotePairingURL("")
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) generateRemotePairing() {
	if a.Engine == nil {
		return
	}
	role := remote.Role(a.RemotePairingRole)
	if !role.IsValid() {
		role = remote.RoleFullControl
	}
	res, err := a.Engine.CreateRemotePairing(role, "Mobile PWA")
	if err != nil {
		a.RemoteError = err.Error()
		return
	}
	a.RemoteError = ""
	a.setRemotePairingURL(res.URL)
	a.RemoteStatusCache = a.Engine.RemoteStatus()
}

func (a *AppUI) revokeRemoteDevice(id string) {
	if a.Engine == nil {
		return
	}
	if err := a.Engine.RevokeRemoteDevice(id); err != nil {
		a.RemoteError = err.Error()
		return
	}
	a.RemoteError = ""
	a.RemoteStatusCache = a.Engine.RemoteStatus()
}

func (a *AppUI) deleteRemoteDevice(id string) {
	if a.Engine == nil {
		return
	}
	if err := a.Engine.DeleteRemoteDevice(id); err != nil {
		a.RemoteError = err.Error()
		return
	}
	a.RemoteError = ""
	a.RemoteStatusCache = a.Engine.RemoteStatus()
}

func (a *AppUI) clearRevokedRemoteDevices() {
	if a.Engine == nil {
		return
	}
	if _, err := a.Engine.ClearRevokedRemoteDevices(); err != nil {
		a.RemoteError = err.Error()
		return
	}
	a.RemoteError = ""
	a.RemoteStatusCache = a.Engine.RemoteStatus()
}

// renderRemoteHeaderPill renders the live Remote Access pill in the top header.
func (a *AppUI) renderRemoteHeaderPill(c *ui.Context, tc theme.ThemeColors) {
	live := a.isRemoteRunning()
	splitCompact := a.Mode == ModeAgent && a.AgentSplitSessionID != "" && !a.IsGitClientOpen && a.AgentViewMode == AgentViewChat
	dotColor := tc.TextMuted
	label := "Remote: Off"
	if splitCompact {
		label = "Remote"
	}
	if a.RemoteLoading {
		dotColor = tc.Warning
		label = "Remote: ..."
	} else if live {
		dotColor = tc.Success
		label = "Remote: Live"
		if splitCompact {
			label = "Live"
		}
	}

	pill := ui.Row(c.Key("hdr-remote-pill")).Height(24).Radius(6).Padding(0, 8).Gap(5).Shrink(0).
		AlignItems(ui.Center).Cursor(ui.CursorPointer)
	if live {
		pill.Background(tc.Success.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Success.Alpha(0.3))
	} else {
		pill.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6))
	}
	if pill.Hovered() {
		pill.Background(tc.ToolbarControlHover)
	}
	pill.Tooltip("Mobile Companion (PWA) & Tailscale Pairing")
	pill.Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(dotColor)
		txt := ui.Text(c, label).FontSize(11).FontWeight(500).SingleLine()
		if live {
			txt.TextColor(tc.Success)
		} else {
			txt.TextColor(tc.ToolbarControlForeground)
		}
	})
	if pill.Clicked() {
		a.openRemoteModal()
	}
}

// renderRemoteModal renders the Remote Access control, pairing QR, and paired devices modal.
func (a *AppUI) renderRemoteModal(c *ui.Context) {
	if !a.ShowRemoteModal {
		return
	}

	tc := a.ThemeMgr.Colors()
	if a.Engine != nil && !a.RemoteLoading {
		a.RemoteStatusCache = a.Engine.RemoteStatus()
	}
	st := a.RemoteStatusCache

	a.modal(c, &a.ShowRemoteModal, func() {
		modal := ui.Column(c).Width(560).Radius(18).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).
			Shadow(0, 24, 72, -20, ui.RGBA(0, 0, 0, 0.55)).Clip()

		modal.Children(func() {
			// Header
			ui.Row(c).Padding(16, 20).Gap(12).AlignItems(ui.Center).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
				ui.Box(c).Size(36, 36).Radius(10).AlignItems(ui.Center).Justify(ui.Center).
					Background(tc.Accent.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.25)).Children(func() {
					ui.Icon(c, icons.TablerGlobe).Width(18).Height(18).TextColor(tc.Accent)
				})

				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "Remote Access").FontSize(14).FontWeight(600).TextColor(tc.Text)
						badgeLabel := "OFF"
						badgeColor := tc.TextMuted
						if a.RemoteLoading {
							badgeLabel = "CONNECTING"
							badgeColor = tc.Warning
						} else if st.Running {
							badgeLabel = "LIVE"
							badgeColor = tc.Success
						}
						ui.Row(c).Radius(4).Padding(1, 6).Background(badgeColor.Alpha(0.15)).
							BorderWidth(1).BorderColor(badgeColor.Alpha(0.3)).Children(func() {
							ui.Text(c, badgeLabel).FontSize(9).FontWeight(700).TextColor(badgeColor)
						})
					})
					ui.Text(c, "Start remote server, auto-configure Tailscale, and scan pairing QR").FontSize(11).TextColor(tc.TextMuted)
				})

				closeBtn := ui.Row(c.Key("remote-close")).Size(28, 28).Radius(6).AlignItems(ui.Center).Justify(ui.Center).
					Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Cursor(ui.CursorPointer)
				closeBtn.Children(func() {
					ui.Icon(c, icons.TablerX).Width(14).Height(14).TextColor(tc.IconMuted)
				})
				if closeBtn.Hovered() {
					closeBtn.Background(tc.Text.Alpha(0.06))
				}
				if closeBtn.Clicked() {
					a.ShowRemoteModal = false
				}
			})

			// Body
			ui.Scroll(c.Key("remote-modal-scroll")).MaxHeight(580).Children(func() {
				ui.Column(c).Padding(16, 20).Gap(14).Children(func() {
					// Server Start / Stop Card
					ui.Row(c).Padding(12, 14).Radius(12).Gap(12).AlignItems(ui.Center).
						Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
						ui.Column(c).Grow(1).Gap(2).Children(func() {
							if st.Running {
								ui.Text(c, "Remote Server Active").FontSize(13).FontWeight(600).TextColor(tc.Text)
								ui.Text(c, "Listening on "+st.ListenAddr).FontSize(11).TextColor(tc.TextMuted)
							} else {
								ui.Text(c, "Remote Server Stopped").FontSize(13).FontWeight(600).TextColor(tc.Text)
								ui.Text(c, "Starts local server and configures Tailscale Serve").FontSize(11).TextColor(tc.TextMuted)
							}
						})

						if a.RemoteLoading {
							ui.Row(c).Height(32).Padding(0, 14).Radius(8).AlignItems(ui.Center).Justify(ui.Center).
								Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border).Children(func() {
								ui.Text(c, "Working...").FontSize(12).FontWeight(600).TextColor(tc.TextMuted)
							})
						} else if st.Running {
							stopBtn := ui.Row(c.Key("remote-stop-btn")).Height(32).Padding(0, 14).Radius(8).
								AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
								Background(tc.Error.Alpha(0.14)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.35))
							if stopBtn.Hovered() {
								stopBtn.Background(tc.Error.Alpha(0.22))
							}
							stopBtn.Children(func() {
								ui.Text(c, "Stop Remote").FontSize(12).FontWeight(600).TextColor(tc.Error)
							})
							if stopBtn.Clicked() {
								a.stopRemoteAsync()
							}
						} else {
							startBtn := ui.Row(c.Key("remote-start-btn")).Height(32).Padding(0, 14).Radius(8).
								AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
								Background(tc.Accent)
							if startBtn.Hovered() {
								startBtn.Background(tc.Accent.Alpha(0.88))
							}
							startBtn.Children(func() {
								ui.Text(c, "Start Remote").FontSize(12).FontWeight(600).TextColor(tc.Surface)
							})
							if startBtn.Clicked() {
								a.startRemoteAsync()
							}
						}
					})

					// Error Banner
					if a.RemoteError != "" {
						ui.Row(c).Padding(10, 12).Radius(10).Gap(8).AlignItems(ui.Center).
							Background(tc.Error.Alpha(0.1)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.3)).Children(func() {
							ui.Icon(c, icons.TablerShieldAlert).Width(15).Height(15).TextColor(tc.Error).Shrink(0)
							ui.Text(c, a.RemoteError).FontSize(11).TextColor(tc.Error).Grow(1)
						})
					}

					// Tailscale Warning Banner
					if st.Warning != "" {
						ui.Row(c).Padding(10, 12).Radius(10).Gap(8).AlignItems(ui.Center).
							Background(tc.Warning.Alpha(0.1)).BorderWidth(1).BorderColor(tc.Warning.Alpha(0.3)).Children(func() {
							ui.Icon(c, icons.TablerShieldAlert).Width(15).Height(15).TextColor(tc.Warning).Shrink(0)
							ui.Text(c, st.Warning).FontSize(11).TextColor(tc.Warning).Grow(1)
						})
					}

					// Connection Info + Pairing QR (only when running)
					if st.Running {
						// Host URL row
						ui.Column(c).Padding(12, 14).Radius(12).Gap(8).
							Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
							ui.Text(c, "CONNECTION URL").FontSize(10).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted)
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, st.HostURL).FontSize(12).FontWeight(500).TextColor(tc.Text).SingleLine().Grow(1)
								copyHostBtn := ui.Row(c.Key("remote-copy-host")).Height(26).Padding(0, 10).Radius(6).Gap(5).
									AlignItems(ui.Center).Cursor(ui.CursorPointer).
									Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border)
								if copyHostBtn.Hovered() {
									copyHostBtn.Background(tc.Text.Alpha(0.06))
								}
								copyHostBtn.Children(func() {
									ui.Icon(c, icons.TablerCopy).Width(12).Height(12).TextColor(tc.IconMuted)
									ui.Text(c, "Copy").FontSize(11).FontWeight(500).TextColor(tc.Text)
								})
								if copyHostBtn.Clicked() {
									mygo.Clipboard.WriteText(st.HostURL)
									c.AddToast(ui.Toast{Title: "Copied Host URL", Description: st.HostURL, Type: "success"})
								}
							})
						})

						// Pairing QR Section
						ui.Column(c).Padding(12, 14).Radius(12).Gap(10).
							Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
							ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
								ui.Text(c, "PAIRING QR CODE").FontSize(10).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted).Grow(1)

								// Role selector pills
								renderRolePill := func(label string, role remote.Role) {
									active := a.RemotePairingRole == string(role)
									p := ui.Row(c.Key("remote-role-"+string(role))).Height(24).Padding(0, 8).Radius(6).
										AlignItems(ui.Center).Cursor(ui.CursorPointer)
									if active {
										p.Background(tc.Accent.Alpha(0.16)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.4))
									} else {
										p.Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border)
									}
									p.Children(func() {
										t := ui.Text(c, label).FontSize(10).FontWeight(600)
										if active {
											t.TextColor(tc.Accent)
										} else {
											t.TextColor(tc.TextMuted)
										}
									})
									if p.Clicked() {
										a.RemotePairingRole = string(role)
									}
								}
								renderRolePill("Full Control", remote.RoleFullControl)
								renderRolePill("View Only", remote.RoleViewOnly)

								genBtn := ui.Row(c.Key("remote-gen-qr")).Height(24).Padding(0, 10).Radius(6).Gap(4).
									AlignItems(ui.Center).Cursor(ui.CursorPointer).
									Background(tc.Accent)
								if genBtn.Hovered() {
									genBtn.Background(tc.Accent.Alpha(0.88))
								}
								genBtn.Children(func() {
									ui.Icon(c, icons.TablerRefresh).Width(11).Height(11).TextColor(tc.Surface)
									ui.Text(c, "New QR").FontSize(10).FontWeight(600).TextColor(tc.Surface)
								})
								if genBtn.Clicked() {
									a.generateRemotePairing()
								}
							})

							if a.RemotePairingQRImg != nil && a.RemotePairingURL != "" {
								ui.Row(c).Gap(14).AlignItems(ui.Center).Children(func() {
									ui.Box(c).Padding(6).Radius(10).Background(tc.SurfaceOverlay).
										BorderWidth(1).BorderColor(tc.Border).Shrink(0).Children(func() {
										ui.Image(c, a.RemotePairingQRImg).Size(176, 176)
									})

									ui.Column(c).Grow(1).Gap(8).Children(func() {
										ui.Text(c, "Scan with your phone camera to open the ForgeADE Remote PWA and pair this device.").
											FontSize(11).TextColor(tc.TextMuted)
										ui.Text(c, a.RemotePairingURL).FontSize(10).TextColor(tc.TextMuted).SingleLine()
										copyPairBtn := ui.Row(c.Key("remote-copy-pair")).Height(28).Padding(0, 12).Radius(7).Gap(6).
											AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
											Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border)
										if copyPairBtn.Hovered() {
											copyPairBtn.Background(tc.Text.Alpha(0.06))
										}
										copyPairBtn.Children(func() {
											ui.Icon(c, icons.TablerCopy).Width(12).Height(12).TextColor(tc.IconMuted)
											ui.Text(c, "Copy Pairing URL").FontSize(11).FontWeight(600).TextColor(tc.Text)
										})
										if copyPairBtn.Clicked() {
											mygo.Clipboard.WriteText(a.RemotePairingURL)
											c.AddToast(ui.Toast{Title: "Copied Pairing URL", Description: "Pairing link copied to clipboard", Type: "success"})
										}
									})
								})
							} else {
								ui.Text(c, "Click \"New QR\" to generate a one-time pairing token and QR code.").
									FontSize(11).TextColor(tc.TextMuted)
							}
						})
					}

					// Paired Devices Section
					revokedCount := 0
					for _, dev := range st.Devices {
						if dev.Revoked {
							revokedCount++
						}
					}
					ui.Column(c).Padding(12, 14).Radius(12).Gap(8).
						Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
						ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
							ui.Text(c, "PAIRED DEVICES").FontSize(10).FontWeight(700).LetterSpacing(0.5).TextColor(tc.TextMuted)
							ui.Row(c).Radius(4).Padding(1, 6).Background(tc.Accent.Alpha(0.12)).Children(func() {
								ui.Text(c, fmt.Sprintf("%d", len(st.Devices))).FontSize(9).FontWeight(700).TextColor(tc.Accent)
							})
							ui.Box(c).Grow(1)
							if revokedCount > 0 {
								clearBtn := ui.Row(c.Key("remote-clear-revoked")).Height(22).Padding(0, 8).Radius(6).Gap(4).
									AlignItems(ui.Center).Cursor(ui.CursorPointer).
									Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border)
								if clearBtn.Hovered() {
									clearBtn.Background(tc.Error.Alpha(0.12)).BorderColor(tc.Error.Alpha(0.3))
								}
								clearBtn.Children(func() {
									ui.Icon(c, icons.TablerTrash).Width(11).Height(11).TextColor(tc.TextMuted)
									ui.Text(c, fmt.Sprintf("Clear Revoked (%d)", revokedCount)).FontSize(10).FontWeight(600).TextColor(tc.TextMuted)
								})
								if clearBtn.Clicked() {
									a.clearRevokedRemoteDevices()
								}
							}
						})

						if len(st.Devices) == 0 {
							ui.Text(c, "No paired devices yet.").FontSize(11).TextColor(tc.TextMuted)
						} else {
							for _, dev := range st.Devices {
								d := dev
								ui.Row(c.Key("remote-dev-"+d.ID)).Padding(8, 10).Radius(8).Gap(8).AlignItems(ui.Center).
									Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border.Alpha(0.6)).Children(func() {
									ui.Column(c).Grow(1).Gap(2).Children(func() {
										ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
											ui.Text(c, d.Name).FontSize(12).FontWeight(600).TextColor(tc.Text)
											roleColor := tc.Accent
											if d.Role == remote.RoleViewOnly {
												roleColor = tc.TextMuted
											}
											ui.Row(c).Radius(4).Padding(1, 5).Background(roleColor.Alpha(0.14)).Children(func() {
												ui.Text(c, string(d.Role)).FontSize(9).FontWeight(600).TextColor(roleColor)
											})
											if d.Revoked {
												ui.Row(c).Radius(4).Padding(1, 5).Background(tc.Error.Alpha(0.14)).Children(func() {
													ui.Text(c, "revoked").FontSize(9).FontWeight(600).TextColor(tc.Error)
												})
											}
										})
										ui.Text(c, formatRemoteDeviceLastUsed(d.LastUsedAt)).FontSize(10).TextColor(tc.TextMuted)
									})

									if !d.Revoked {
										revBtn := ui.Row(c.Key("remote-rev-"+d.ID)).Height(24).Padding(0, 8).Radius(6).Gap(4).
											AlignItems(ui.Center).Cursor(ui.CursorPointer).
											Background(tc.Error.Alpha(0.1)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.3))
										if revBtn.Hovered() {
											revBtn.Background(tc.Error.Alpha(0.2))
										}
										revBtn.Children(func() {
											ui.Icon(c, icons.TablerTrash).Width(11).Height(11).TextColor(tc.Error)
											ui.Text(c, "Revoke").FontSize(10).FontWeight(600).TextColor(tc.Error)
										})
										if revBtn.Clicked() {
											a.revokeRemoteDevice(d.ID)
										}
									} else {
										delBtn := ui.Row(c.Key("remote-del-" + d.ID)).Width(24).Height(24).Radius(6).
											AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
											Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
										if delBtn.Hovered() {
											delBtn.Background(tc.Error.Alpha(0.14)).BorderColor(tc.Error.Alpha(0.3))
										}
										delBtn.Children(func() {
											ui.Icon(c, icons.TablerTrash).Width(12).Height(12).TextColor(tc.TextMuted)
										})
										if delBtn.Clicked() {
											a.deleteRemoteDevice(d.ID)
										}
									}
								})
							}
						}
					})
				})
			})
		})
	})
}

func formatRemoteDeviceLastUsed(t *time.Time) string {
	if t == nil || t.IsZero() {
		return "Never used"
	}
	diff := time.Since(*t)
	switch {
	case diff < time.Minute:
		return "Last used just now"
	case diff < time.Hour:
		return fmt.Sprintf("Last used %dm ago", int(diff.Minutes()))
	case diff < 24*time.Hour:
		return fmt.Sprintf("Last used %dh ago", int(diff.Hours()))
	default:
		return "Last used " + t.Local().Format("Jan 2, 15:04")
	}
}
