package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// renderSideToolsBottomTray renders the ForgeADE v2 compact bottom tray inside
// the Side Tools Drawer: SSH Tunnel Card and Delegated Subagents mini-feed.
func (a *AppUI) renderSideToolsBottomTray(c *ui.Context, tc theme.ThemeColors) {
	connected, host := a.activeSSHHostStatus()
	activeSubs := 0
	if a.Agent != nil {
		activeSubs = len(a.activeSubagents(a.Agent.SnapshotActiveSessionID()))
	}
	if !connected && activeSubs == 0 {
		return
	}

	ui.Column(c.Key("v2-side-tools-tray")).FillWidth().Padding(8, 10).Gap(6).
		Background(tc.PaneSubtle).BorderWidth(1, 0, 0, 0).BorderColor(tc.BorderSubtle).Children(func() {
		if connected {
			ui.Row(c.Key("v2-ssh-tunnel-card")).Padding(7, 9).Gap(8).Radius(theme.RadiusCardV2).
				AlignItems(ui.Center).Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).Children(func() {
				ui.Box(c).Size(6, 6).Radius(3).Background(tc.Ok).Shrink(0)
				ui.Column(c).Grow(1).MinWidth(0).Gap(1).Children(func() {
					ui.Text(c, host).FontSize(11).FontWeight(600).Font(theme.FontMono).TextColor(tc.Text).SingleLine()
					ui.Text(c, "SSH tunnel active").FontSize(9.5).TextColor(tc.TextMuted)
				})
				disc := ui.Row(c.Key("v2-tray-disc")).Height(22).Padding(0, 7).Radius(theme.RadiusPillV2).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.PaneSubtle).
					BorderWidth(1).BorderColor(tc.Border)
				disc.Children(func() {
					ui.Text(c, "Disconnect").FontSize(10).FontWeight(500).TextColor(tc.TextMuted)
				})
				if disc.Hovered() {
					disc.Background(tc.DangerBg).BorderColor(tc.Danger.Alpha(0.35))
				}
				if disc.Clicked() {
					a.DisconnectSSH()
				}
			})
		}

		if activeSubs > 0 {
			feed := ui.Row(c.Key("v2-sub-feed")).Padding(6, 9).Gap(6).Radius(theme.RadiusCardV2).
				AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.RunningBg).
				BorderWidth(1).BorderColor(tc.Running.Alpha(0.3))
			feed.Children(func() {
				ui.Icon(c, icons.TablerBot).Width(12).Height(12).TextColor(tc.Running)
				ui.Text(c, fmt.Sprintf("%d delegated subagents running", activeSubs)).
					FontSize(10.5).FontWeight(500).TextColor(tc.Text).Grow(1).SingleLine()
				ui.Icon(c, icons.TablerChevronRight).Width(11).Height(11).TextColor(tc.TextMuted)
			})
			if feed.Clicked() {
				a.ShowRightDrawer = true
				a.RightDrawerTab = RightTabSubagent
			}
		}
	})
}

// renderSSHDisconnectedBanner renders a non-blocking reconnect banner at the top of
// terminal or editor panes when an SSH connection drops unexpectedly.
func (a *AppUI) renderSSHDisconnectedBanner(c *ui.Context, tc theme.ThemeColors, host string, onReconnect, onLocal func()) {
	ui.Row(c.Key("v2-ssh-drop-banner")).FillWidth().Height(30).Padding(0, 12).Gap(8).
		AlignItems(ui.Center).Background(tc.WarnBg).BorderWidth(0, 0, 1, 0).BorderColor(tc.Warn.Alpha(0.35)).Children(func() {
		ui.Box(c).Size(6, 6).Radius(3).Background(tc.Warn)
		ui.Text(c, fmt.Sprintf("SSH connection to %s interrupted", host)).FontSize(11).FontWeight(500).TextColor(tc.Text).Grow(1).SingleLine()
		rec := ui.Row(c.Key("v2-ssh-rec-btn")).Height(20).Padding(0, 8).Radius(theme.RadiusPillV2).
			AlignItems(ui.Center).Cursor(ui.CursorPointer).Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border)
		rec.Children(func() {
			ui.Text(c, "Reconnect Now").FontSize(10).FontWeight(600).TextColor(tc.Text)
		})
		if rec.Clicked() && onReconnect != nil {
			onReconnect()
		}
		loc := ui.Row(c.Key("v2-ssh-local-btn")).Height(20).Padding(0, 8).Radius(theme.RadiusPillV2).
			AlignItems(ui.Center).Cursor(ui.CursorPointer)
		loc.Children(func() {
			ui.Text(c, "Switch to Local").FontSize(10).TextColor(tc.TextMuted)
		})
		if loc.Clicked() && onLocal != nil {
			onLocal()
		}
	})
}
