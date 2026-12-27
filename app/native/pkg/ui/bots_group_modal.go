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

	a.renderKitModal(c, &a.ShowNewBotGroupModal, KitModalOpts{
		Key:       "bot-group-modal",
		Title:     "New Bot Group",
		Subtitle:  "Coordinate multiple dedicated bots in a shared workspace",
		Icon:      icons.TablerUsers,
		Width:     440,
		MaxHeight: 540,
		Footer: func() {
			if KitButton(c, tc, KitButtonOpts{Key: "bgm-cancel", Label: "Cancel", Style: KitBtnSecondary, Compact: true}).Clicked() {
				a.ShowNewBotGroupModal = false
			}
			if KitButton(c, tc, KitButtonOpts{Key: "bgm-create", Label: "Create Group", Icon: icons.TablerPlus, Style: KitBtnPrimary, Compact: true}).Clicked() {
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
		},
	}, func() {
		ui.Column(c).Padding(16, 18).Gap(14).Children(func() {
			ui.Column(c).Gap(5).Children(func() {
				ui.Text(c, "Group name").FontSize(11.5).FontWeight(600).TextColor(tc.TextMuted)
				ui.TextInput(c.Key("bgm-name"), &a.NewBotGroupName).Placeholder("e.g. Core team").FillWidth()
			})

			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "Members").FontSize(11.5).FontWeight(600).TextColor(tc.TextMuted)
				if len(bots) == 0 {
					KitEmptyState(c, tc, icons.TablerRobot, "No bots available", "Create a dedicated bot first to add group members.")
					return
				}
				for _, bt := range bots {
					b := bt
					selected := a.NewBotGroupMemberIDs[b.ID]
					row := ui.Row(c.Key("bgm-mem-"+b.ID)).Height(34).Padding(0, 10).Radius(6).Gap(8).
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
		})
	})
}
