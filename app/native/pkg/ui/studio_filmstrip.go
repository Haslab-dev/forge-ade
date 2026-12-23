package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

// StudioFilmstripHeight is the collapsible bottom artifact filmstrip height.
const StudioFilmstripHeight float32 = 82

// renderStudioFilmstrip renders the collapsible horizontal bottom thumbnail strip
// allowing instant switching between recent Studio artifacts without entering Vault.
func (a *AppUI) renderStudioFilmstrip(c *ui.Context, tc theme.ThemeColors) {
	st := a.studioV2()
	if !st.ShowFilmstrip || st.Store == nil {
		return
	}
	entries := st.Store.List("", false, "")

	ui.Row(c.Key("studio-filmstrip")).Height(StudioFilmstripHeight).FillWidth().Shrink(0).
		Padding(8, 12).Gap(8).AlignItems(ui.Center).
		Background(tc.PaneSubtle).BorderWidth(1, 0, 0, 0).BorderColor(tc.BorderSubtle).Children(func() {

		ui.ScrollHorizontal(c.Key("studio-filmstrip-scroll")).Grow(1).FillHeight().Scrollbars(false).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).FillHeight().Children(func() {
				for _, entry := range entries {
					e := entry
					isAct := e.ID == st.ActiveArtifactID
					card := ui.Column(c.Key("filmstrip-" + e.ID)).Width(114).Height(66).Radius(8).
						Clip().Cursor(ui.CursorPointer).Shrink(0).BorderWidth(1.5).Background(tc.Elevated)
					if isAct {
						card.BorderColor(tc.Running)
					} else if card.Hovered() {
						card.BorderColor(tc.BorderStrong)
					} else {
						card.BorderColor(tc.Border)
					}
					card.Children(func() {
						ui.Box(c).Grow(1).FillWidth().Background(tc.StudioMat).Clip().Children(func() {
							if src := st.loadThumb(e.CoverPath); src != nil {
								ui.Image(c, src).Fit(ui.Cover).Fill()
							} else {
								a.queueHTMLThumbnailCapture(e, false)
								lbl := e.Kind.DisplayLabel()
								if st.isThumbPending(e.ID) {
									lbl = "…"
								}
								ui.Box(c).Fill().AlignItems(ui.Center).Justify(ui.Center).Children(func() {
									ui.Text(c, lbl).FontSize(8.5).FontWeight(700).TextColor(tc.TextMuted)
								})
							}
							ui.Row(c).Absolute().Left(0).Right(0).Bottom(0).Height(20).Padding(0, 6).
								Background(ui.Hex("#080A0E").Alpha(0.86)).AlignItems(ui.Center).Children(func() {
								ui.Text(c, fmt.Sprintf("%s · v%d", e.Title, e.ActiveVersion)).
									FontSize(9.5).FontWeight(600).TextColor(ui.Hex("#F8FAFC")).SingleLine()
							})
						})
					})
					if card.Clicked() {
						st.openArtifact(e.ID)
					}
				}

				// + New card
				newCard := ui.Column(c.Key("filmstrip-new")).Width(72).Height(60).Radius(8).Shrink(0).
					Background(tc.Pane).BorderWidth(1).BorderColor(tc.Border).
					AlignItems(ui.Center).Justify(ui.Center).Gap(3).Cursor(ui.CursorPointer).
					Tooltip("Create new Studio artifact")
				if newCard.Hovered() {
					newCard.Background(tc.Hover).BorderColor(tc.BorderStrong)
				}
				newCard.Children(func() {
					ui.Icon(c, icons.TablerPlus).Width(14).Height(14).TextColor(tc.TextMuted)
					ui.Text(c, "New").FontSize(9.5).FontWeight(600).TextColor(tc.TextMuted)
				})
				if newCard.Clicked() {
					st.ShowNewArtifact = true
					st.NewArtifactTitle = ""
				}
			})
		})
	})
}
