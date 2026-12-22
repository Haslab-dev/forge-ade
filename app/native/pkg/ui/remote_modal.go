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
	splitCompact := a.isAnyAgentSplitOpen()
	dotColor := tc.TextMuted
	label := "Remote: Off"
	if splitCompact {
		label = "Remote"
	}
	activeEnvName := ""
	if a.Engine != nil {
		if activeID := a.Engine.ActiveRemoteEnvID(); activeID != "" {
			for _, env := range a.Engine.RemoteEnvironments() {
				if env.ID == activeID {
					activeEnvName = env.Name
					break
				}
			}
		}
	}
	if activeEnvName != "" {
		dotColor = tc.Success
		label = "VPS: " + activeEnvName
		if splitCompact {
			label = "VPS"
		}
	} else if a.RemoteLoading {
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

			// Tab Switcher: Mobile & Tunnel vs Remote VPS
			if a.RemoteModalTab == "" {
				a.RemoteModalTab = "mobile"
			}
			ui.Row(c).Padding(8, 20, 0, 20).Gap(6).Children(func() {
				tabBtn := func(id, title string) {
					active := a.RemoteModalTab == id
					btn := ui.Row(c.Key("remote-tab-"+id)).Height(28).Padding(0, 12).Radius(7).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if active {
						ApplyKeycapSurface(btn, tc)
					} else if btn.Hovered() {
						btn.Background(tc.Text.Alpha(0.05))
					}
					btn.Children(func() {
						fg := tc.TextMuted
						if active {
							fg = tc.Text
						}
						ui.Text(c, title).FontSize(11.5).FontWeight(500).TextColor(fg)
					})
					if btn.Clicked() {
						a.RemoteModalTab = id
					}
				}
				tabBtn("mobile", "Mobile & Tunnel")
				tabBtn("vps", "Remote VPS")
			})

			// Body
			ui.Scroll(c.Key("remote-modal-scroll")).MaxHeight(560).Children(func() {
				if a.RemoteModalTab == "vps" {
					a.renderRemoteVPSTab(c, tc)
					return
				}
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
							cfBtn := ui.Row(c.Key("remote-cf-btn")).Height(32).Padding(0, 10).Radius(8).
								AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer).
								Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border).
								Tooltip("Expose via cloudflared quick tunnel (no Tailscale needed)")
							if cfBtn.Hovered() {
								cfBtn.Background(tc.Text.Alpha(0.06))
							}
							cfBtn.Children(func() {
								ui.Text(c, "Cloudflared").FontSize(11.5).FontWeight(500).TextColor(tc.Text)
							})
							if cfBtn.Clicked() && a.Engine != nil {
								eng := a.Engine
								a.RemoteLoading = true
								go func() {
									u, err := eng.StartCloudflaredQuickTunnel(context.Background())
									a.runOnUI(func() {
										a.RemoteLoading = false
										if err != nil {
											a.RemoteError = err.Error()
										} else {
											a.RemoteError = ""
											a.setRemotePairingURL(u)
											a.RemoteStatusCache = eng.RemoteStatus()
										}
										a.invalidateUI()
									})
								}()
							}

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

func (a *AppUI) renderRemoteVPSTab(c *ui.Context, tc theme.ThemeColors) {
	if a.Engine == nil {
		return
	}
	if a.RemoteVPSNewKind == "" {
		a.RemoteVPSNewKind = string(remote.EnvKindSSH)
	}
	activeID := a.Engine.ActiveRemoteEnvID()
	envs := a.Engine.RemoteEnvironments()

	ui.Column(c.Key("remote-vps-tab")).Padding(16, 20).Gap(12).Children(func() {
		// Local host row
		localRow := ui.Row(c.Key("vps-env-local")).Padding(10, 12).Radius(10).Gap(10).
			AlignItems(ui.Center).Cursor(ui.CursorPointer)
		if activeID == "" {
			ApplyKeycapSurface(localRow, tc)
		} else {
			localRow.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
			if localRow.Hovered() {
				localRow.Background(tc.Text.Alpha(0.05))
			}
		}
		localRow.Children(func() {
			ui.Box(c).Size(8, 8).Radius(4).Background(tc.Success)
			ui.Column(c).Grow(1).Gap(1).Children(func() {
				ui.Text(c, "This Computer (Local)").FontSize(12.5).FontWeight(600).TextColor(tc.Text)
				ui.Text(c, "Run coding agents locally on this machine").FontSize(10.5).TextColor(tc.TextMuted)
			})
			if activeID == "" {
				Badge(c, tc, "Active", tc.Success)
			}
		})
		if localRow.Clicked() && activeID != "" {
			a.Engine.SetActiveRemoteEnvID("")
		}

		// Saved Remote VPS environments
		for _, env := range envs {
			env := env
			isSelected := activeID == env.ID
			dotColor := tc.TextMuted
			switch env.Status {
			case "online":
				dotColor = tc.Success
			case "connecting":
				dotColor = tc.Warning
			}

			card := ui.Column(c.Key("vps-env-"+env.ID)).Padding(10, 12).Radius(10).Gap(8)
			if isSelected {
				ApplyKeycapSurface(card, tc)
			} else {
				card.Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border.Alpha(0.7))
			}
			card.Children(func() {
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					ui.Box(c).Size(8, 8).Radius(4).Background(dotColor)
					ui.Column(c).Grow(1).Gap(1).Children(func() {
						ui.Text(c, env.Name).FontSize(12.5).FontWeight(600).TextColor(tc.Text).SingleLine()
						sub := env.URL
						if env.Kind == remote.EnvKindSSH {
							sub = fmt.Sprintf("ssh://%s:%d → :%d", env.Host, env.SSHPort, env.RemotePort)
							if env.LocalPort > 0 && env.Status == "online" {
								sub += fmt.Sprintf(" (tunnel :%d)", env.LocalPort)
							}
						}
						ui.Text(c, sub).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
					})

					if env.Kind == remote.EnvKindSSH {
						bootBtn := ui.Row(c.Key("vps-boot-"+env.ID)).Height(24).Padding(0, 8).Radius(6).
							Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border).
							AlignItems(ui.Center).Cursor(ui.CursorPointer).
							Tooltip("Install & enable systemd --user forge-ade-daemon on VPS via SSH")
						if bootBtn.Hovered() {
							bootBtn.Background(tc.Text.Alpha(0.06))
						}
						bootBtn.Children(func() {
							ui.Text(c, "Setup systemd").FontSize(10.5).TextColor(tc.Text)
						})
						if bootBtn.Clicked() && !a.RemoteVPSBusy {
							eng := a.Engine
							id := env.ID
							a.RemoteVPSBusy = true
							a.RemoteVPSLog = "Bootstrapping forge-ade-daemon on " + env.Host + "..."
							go func() {
								out, err := eng.BootstrapRemoteVPS(context.Background(), id)
								a.runOnUI(func() {
									a.RemoteVPSBusy = false
									if err != nil {
										a.RemoteVPSLog = err.Error()
									} else {
										a.RemoteVPSLog = "VPS daemon active: " + out
									}
									a.invalidateUI()
								})
							}()
						}
					}

					if env.Status == "online" {
						discBtn := ui.Row(c.Key("vps-disc-"+env.ID)).Height(24).Padding(0, 8).Radius(6).
							Background(tc.Error.Alpha(0.12)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.35)).
							AlignItems(ui.Center).Cursor(ui.CursorPointer)
						discBtn.Children(func() {
							ui.Text(c, "Disconnect").FontSize(10.5).FontWeight(600).TextColor(tc.Error)
						})
						if discBtn.Clicked() {
							a.Engine.DisconnectRemoteEnvironment(env.ID)
						}
					} else {
						connBtn := ui.Row(c.Key("vps-conn-"+env.ID)).Height(24).Padding(0, 10).Radius(6).
							Background(tc.Accent).AlignItems(ui.Center).Cursor(ui.CursorPointer)
						connBtn.Children(func() {
							ui.Text(c, "Connect").FontSize(10.5).FontWeight(600).TextColor(tc.AccentForeground)
						})
						if connBtn.Clicked() && !a.RemoteVPSBusy {
							eng := a.Engine
							id := env.ID
							a.RemoteVPSBusy = true
							a.RemoteVPSLog = "Connecting to " + env.Name + "..."
							go func() {
								_, err := eng.ConnectRemoteEnvironment(context.Background(), id)
								a.runOnUI(func() {
									a.RemoteVPSBusy = false
									if err != nil {
										a.RemoteVPSLog = err.Error()
									} else {
										a.RemoteVPSLog = "Connected to " + env.Name
									}
									a.invalidateUI()
								})
							}()
						}
					}

					delBtn := ui.Row(c.Key("vps-del-"+env.ID)).Size(24, 24).Radius(6).
						AlignItems(ui.Center).Justify(ui.Center).Cursor(ui.CursorPointer)
					if delBtn.Hovered() {
						delBtn.Background(tc.Error.Alpha(0.12))
					}
					delBtn.Children(func() {
						ui.Icon(c, icons.TablerTrash).Width(12).Height(12).TextColor(tc.IconMuted)
					})
					if delBtn.Clicked() {
						_ = a.Engine.RemoveRemoteEnvironment(env.ID)
					}
				})
				if env.LastError != "" {
					ui.Text(c, env.LastError).FontSize(10.5).TextColor(tc.Error)
				}
				ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
					arBtn := ui.Row(c.Key("vps-ar-"+env.ID)).Height(20).Padding(0, 7).Gap(5).Radius(5).
						AlignItems(ui.Center).Cursor(ui.CursorPointer).
						Tooltip("Automatically reconnect on wake from sleep or disconnect")
					if env.AutoReconnect {
						ApplyKeycapSurface(arBtn, tc)
					} else {
						arBtn.Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border.Alpha(0.5))
					}
					arBtn.Children(func() {
						dot := tc.TextMuted
						if env.AutoReconnect {
							dot = tc.Success
						}
						ui.Box(c).Size(5, 5).Radius(3).Background(dot)
						ui.Text(c, "Auto-reconnect").FontSize(10).TextColor(tc.TextMuted)
					})
					if arBtn.Clicked() {
						a.Engine.ToggleRemoteAutoReconnect(env.ID, !env.AutoReconnect)
					}
					if env.Status == "offline" && len(env.CachedChats) > 0 {
						ui.Text(c, fmt.Sprintf("· %d cached chats offline", len(env.CachedChats))).FontSize(10).TextColor(tc.TextMuted)
					}
				})
				if env.Status == "offline" && len(env.CachedChats) > 0 {
					ui.Column(c.Key("vps-cached-" + env.ID)).Padding(8).Radius(7).Gap(4).
						Background(tc.Canvas.Alpha(0.65)).BorderWidth(1).BorderColor(tc.Border.Alpha(0.5)).Children(func() {
						ui.Text(c, "OFFLINE CACHED CHATS").FontSize(9.5).FontWeight(700).TextColor(tc.TextMuted)
						limit := len(env.CachedChats)
						if limit > 4 {
							limit = 4
						}
						for i := 0; i < limit; i++ {
							ch := env.CachedChats[i]
							ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
								ui.Text(c, ch.Title).FontSize(11).TextColor(tc.Text).Grow(1).SingleLine()
								if ch.Model != "" {
									ui.Text(c, ch.Model).FontSize(10).TextColor(tc.TextMuted).SingleLine()
								}
							})
						}
					})
				}
			})
		}

		if a.RemoteVPSLog != "" {
			ui.Row(c).Padding(8, 10).Radius(8).Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border).Children(func() {
				ui.Text(c, a.RemoteVPSLog).FontSize(11).TextColor(tc.TextMuted)
			})
		}

		// Add Remote VPS Form
		ui.Column(c.Key("vps-add-form")).Padding(12).Radius(10).Gap(8).
			Background(tc.Canvas.Alpha(0.6)).BorderWidth(1).BorderColor(tc.Border).Children(func() {
			ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "Add Remote VPS").FontSize(12).FontWeight(600).TextColor(tc.Text).Grow(1)
				kindPill := func(k, lbl string) {
					active := a.RemoteVPSNewKind == k
					p := ui.Row(c.Key("vps-kind-"+k)).Height(22).Padding(0, 8).Radius(6).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if active {
						ApplyKeycapSurface(p, tc)
					} else if p.Hovered() {
						p.Background(tc.Text.Alpha(0.05))
					}
					p.Children(func() {
						ui.Text(c, lbl).FontSize(10.5).TextColor(tc.Text)
					})
					if p.Clicked() {
						a.RemoteVPSNewKind = k
					}
				}
				kindPill(string(remote.EnvKindSSH), "Over SSH")
				kindPill(string(remote.EnvKindTailscale), "Tailscale / URL")
			})

			ui.Row(c).Gap(8).Children(func() {
				ui.Row(c).Width(150).Height(30).Radius(7).Padding(0, 8).AlignItems(ui.Center).
					Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					ui.TextInputBase(c, &a.RemoteVPSNewName).Placeholder("Name (e.g. Prod VPS)").Grow(1)
				})
				if a.RemoteVPSNewKind == string(remote.EnvKindSSH) {
					ui.Row(c).Grow(1).Height(30).Radius(7).Padding(0, 8).AlignItems(ui.Center).
						Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Children(func() {
						ui.TextInputBase(c, &a.RemoteVPSNewHost).Placeholder("user@host (e.g. ubuntu@100.64.0.5)").Grow(1)
					})
				} else {
					ui.Row(c).Grow(1).Height(30).Radius(7).Padding(0, 8).AlignItems(ui.Center).
						Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Children(func() {
						ui.TextInputBase(c, &a.RemoteVPSNewURL).Placeholder("https://vps.tailnet.ts.net").Grow(1)
					})
				}
			})

			ui.Row(c).Children(func() {
				ui.Box(c).Grow(1)
				addBtn := ui.Row(c.Key("vps-add-submit")).Height(28).Padding(0, 12).Radius(7).
					Background(tc.Accent).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				addBtn.Children(func() {
					ui.Text(c, "Add Environment").FontSize(11.5).FontWeight(600).TextColor(tc.AccentForeground)
				})
				if addBtn.Clicked() {
					env := remote.RemoteEnvironment{
						Name: a.RemoteVPSNewName,
						Kind: remote.EnvironmentKind(a.RemoteVPSNewKind),
						Host: a.RemoteVPSNewHost,
						URL:  a.RemoteVPSNewURL,
					}
					if _, err := a.Engine.AddRemoteEnvironment(env); err != nil {
						a.RemoteVPSLog = err.Error()
					} else {
						a.RemoteVPSNewName = ""
						a.RemoteVPSNewHost = ""
						a.RemoteVPSNewURL = ""
						a.RemoteVPSLog = "Environment added."
					}
				}
			})
		})
	})
}
