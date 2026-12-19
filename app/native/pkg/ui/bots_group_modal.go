package ui

import (
	"strings"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
)

func (a *AppUI) renderNewBotGroupModal(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	if a.NewBotGroupMemberIDs == nil {
		a.NewBotGroupMemberIDs = make(map[string]bool)
	}
	var bots []*agent.BotProfile
	if a.Bots != nil {
		bots = a.Bots.List()
	}

	ui.Box(c.Key("bot-group-modal-backdrop")).Absolute().Top(0).Right(0).Bottom(0).Left(0).
		Background(tc.Canvas.Alpha(0.65)).Center().Children(func() {
		ui.Column(c.Key("bot-group-modal")).Width(420).Padding(20).Gap(14).Radius(16).
			Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border).Children(func() {
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, "New Bot Group").FontSize(15).FontWeight(600).TextColor(tc.Text).Grow(1)
				if zCircleIconBtn(c, tc, "bgm-close", icons.TablerX, 13, "Close").Clicked() {
					a.ShowNewBotGroupModal = false
				}
			})

			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, "Group name").FontSize(11.5).FontWeight(500).TextColor(tc.TextMuted)
				ui.TextInput(c.Key("bgm-name"), &a.NewBotGroupName).Placeholder("e.g. Core team").FillWidth()
			})

			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "Members").FontSize(11.5).FontWeight(500).TextColor(tc.TextMuted)
				for _, bt := range bots {
					b := bt
					selected := a.NewBotGroupMemberIDs[b.ID]
					row := ui.Row(c.Key("bgm-mem-"+b.ID)).Height(32).Padding(0, 10).Radius(8).Gap(8).
						AlignItems(ui.Center).Cursor(ui.CursorPointer)
					if selected {
						row.Background(tc.SidebarRowActive)
					} else if row.Hovered() {
						row.Background(tc.ToolbarControlHover)
					}
					row.Children(func() {
						a.renderBotAvatar(c, tc, b, 20, 6)
						ui.Text(c, b.Name).FontSize(12.5).TextColor(tc.Text).Grow(1).SingleLine()
						if b.ID == a.NewBotGroupLeadID {
							ui.Text(c, "Lead").FontSize(10.5).FontWeight(600).TextColor(tc.Warning)
						}
						if selected {
							ui.Icon(c, icons.TablerCheck).Width(12).Height(12).TextColor(tc.Success)
						}
					})
					if row.Clicked() {
						a.NewBotGroupMemberIDs[b.ID] = !selected
						if a.NewBotGroupMemberIDs[b.ID] && a.NewBotGroupLeadID == "" {
							a.NewBotGroupLeadID = b.ID
						}
					}
				}
			})

			ui.Row(c).Gap(8).Justify(ui.End).Children(func() {
				if zSecondaryCTA(c, tc, "bgm-cancel", nil, "Cancel").Clicked() {
					a.ShowNewBotGroupModal = false
				}
				if zPrimaryCTA(c, tc, "bgm-create", icons.TablerPlus, "Create group").Clicked() {
					name := strings.TrimSpace(a.NewBotGroupName)
					if name == "" {
						name = "New group"
					}
					var members []string
					for _, b := range bots {
						if a.NewBotGroupMemberIDs[b.ID] {
							members = append(members, b.ID)
						}
					}
					leadID := a.NewBotGroupLeadID
					if leadID == "" && len(members) > 0 {
						leadID = members[0]
					}
					if a.BotGroups != nil {
						g := a.BotGroups.Create(agent.BotGroup{
							Name:         name,
							LeadBotID:    leadID,
							MemberBotIDs: members,
							WhoAnswers:   "lead",
							BeforeAct:    "ask",
							MaxHandoffs:  3,
						})
						if g != nil {
							a.ActiveBotGroupID = g.ID
							a.BotsNavSection = "group"
						}
					}
					a.ShowNewBotGroupModal = false
				}
			})
		})
	})
}
