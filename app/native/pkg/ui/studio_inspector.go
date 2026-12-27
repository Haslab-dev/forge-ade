package ui

import (
	"fmt"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

// StudioInspectorWidth is the right-hand Live Parameters Inspector width.
const StudioInspectorWidth float32 = 264

// renderStudioInspectorPanel renders CR-S05 Live Parameters Inspector allowing
// real-time tweaking of window.forgeStudio parameters without reloading the page
// or invoking the LLM, plus Save as v(N+1).
func (a *AppUI) renderStudioInspectorPanel(c *ui.Context, tc theme.ThemeColors) {
	st := a.studioState()
	if !st.ShowInspector {
		return
	}
	active := st.activeManifest()

	ui.Column(c.Key("studio-inspector-panel")).Width(StudioInspectorWidth).FillHeight().Shrink(0).
		Background(tc.Pane).BorderWidth(0, 0, 0, 1).BorderColor(tc.BorderSubtle).Children(func() {

		// Header
		ui.Row(c).Height(38).Padding(0, 12).Gap(6).AlignItems(ui.Center).
			Background(tc.PaneSubtle).BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
			ui.Icon(c, icons.TablerWand).Width(13).Height(13).TextColor(tc.Running)
			ui.Text(c, "Scene Controls").FontSize(12).FontWeight(600).TextColor(tc.Text)
			ui.Box(c).Grow(1)
			closeBtn := IconButton(c, tc, icons.TablerX, 13)
			closeBtn.Tooltip("Hide Inspector (⌘\\)")
			if closeBtn.Clicked() {
				st.ShowInspector = false
			}
		})

		ui.Scroll(c.Key("studio-inspector-scroll")).Grow(1).FillWidth().Padding(10, 12).Children(func() {
			ui.Column(c).Gap(12).FillWidth().Children(func() {
				if active == nil {
					ui.Text(c, "Select an artifact to inspect live parameters.").FontSize(11).TextColor(tc.TextMuted)
					return
				}

				if len(st.DraftParams) == 0 && len(active.Params) > 0 {
					st.DraftParams = append([]corestudio.StudioParamDef(nil), active.Params...)
				}

				if len(st.DraftParams) == 0 {
					ui.Column(c).Padding(12).Radius(8).Background(tc.PaneSubtle).
						BorderWidth(1).BorderColor(tc.BorderSubtle).Gap(6).Children(func() {
						ui.Text(c, "No live parameters registered").FontSize(11.5).FontWeight(600).TextColor(tc.Text)
						ui.Text(c, "HTML artifacts expose sliders & colors via window.forgeStudio.registerParams([...]).").
							FontSize(10.5).TextColor(tc.TextMuted)
					})
					return
				}

				// Group parameters by Group label
				groups := []string{}
				grouped := map[string][]int{}
				for i, p := range st.DraftParams {
					g := p.Group
					if g == "" {
						g = "Parameters"
					}
					if _, ok := grouped[g]; !ok {
						groups = append(groups, g)
					}
					grouped[g] = append(grouped[g], i)
				}

				for _, gName := range groups {
					ui.Column(c.Key("insp-grp-" + gName)).Gap(8).Children(func() {
						ui.Text(c, gName).FontSize(10).FontWeight(700).LetterSpacing(0.6).TextColor(tc.TextMuted)
						for _, idx := range grouped[gName] {
							p := &st.DraftParams[idx]
							a.renderInspectorParamRow(c, tc, st, active.ID, p)
						}
					})
				}
			})
		})

		// Footer: Save as v(N+1)
		if active != nil {
			nextVer := active.ActiveVersion + 1
			ui.Row(c).Padding(10, 12).Gap(8).BorderWidth(1, 0, 0, 0).BorderColor(tc.BorderSubtle).
				Background(tc.PaneSubtle).Children(func() {
				saveBtn := ui.Row(c.Key("studio-insp-save-ver")).Height(30).Grow(1).Radius(7).
					Background(tc.RunningBg).BorderWidth(1).BorderColor(tc.Running.Alpha(0.4)).
					AlignItems(ui.Center).Justify(ui.Center).Gap(5).Cursor(ui.CursorPointer)
				saveBtn.Children(func() {
					ui.Icon(c, icons.TablerDeviceFloppy).Width(13).Height(13).TextColor(tc.Running)
					ui.Text(c, fmt.Sprintf("Save as v%d", nextVer)).FontSize(11.5).FontWeight(600).TextColor(tc.Running)
				})
				if saveBtn.Clicked() {
					_, err := st.Store.CreateVersion(
						active.ID,
						fmt.Sprintf("Tuned Parameters v%d", nextVer),
						"Saved from Live Parameters Inspector",
						"",
						nil,
						st.DraftParams,
						nil,
						nil,
						nil,
					)
					if err == nil {
						st.ParamsDirty = false
						a.queueToast(ui.Toast{Title: fmt.Sprintf("Saved as v%d", nextVer), Type: "success"})
					}
				}
			})
		}
	})
}

func (a *AppUI) renderInspectorParamRow(c *ui.Context, tc theme.ThemeColors, st *StudioState, artifactID string, p *corestudio.StudioParamDef) {
	ui.Column(c.Key("insp-param-" + p.Key)).Gap(4).FillWidth().Children(func() {
		switch p.Type {
		case "boolean":
			val, _ := p.Value.(bool)
			if ui.Checkbox(c.Key("chk-"+p.Key), &val, p.Label).FontSize(11.5).Clicked() {
				p.Value = val
				st.ParamsDirty = true
				a.pushLiveStudioParam(artifactID, st.DraftParams, p.Key, val)
			}

		case "color":
			hexVal, _ := p.Value.(string)
			if hexVal == "" {
				hexVal = "#38BDF8"
			}
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, p.Label).FontSize(11).FontWeight(500).TextColor(tc.Text).Grow(1)
				ui.Box(c).Size(18, 18).Radius(4).Background(ui.Hex(hexVal)).BorderWidth(1).BorderColor(tc.Border)
				input := ui.TextInput(c.Key("clr-"+p.Key), &hexVal).Width(78).FontSize(11)
				if input.Changed() {
					p.Value = hexVal
					st.ParamsDirty = true
					a.pushLiveStudioParam(artifactID, st.DraftParams, p.Key, hexVal)
				}
			})

		case "select":
			cur, _ := p.Value.(string)
			ui.Row(c).AlignItems(ui.Center).Gap(8).Children(func() {
				ui.Text(c, p.Label).FontSize(11).FontWeight(500).TextColor(tc.Text).Grow(1)
				sel := ui.Row(c.Key("sel-"+p.Key)).Height(24).Padding(0, 8).Gap(4).Radius(5).
					Background(tc.Elevated).BorderWidth(1).BorderColor(tc.Border).AlignItems(ui.Center).Cursor(ui.CursorPointer)
				sel.Children(func() {
					ui.Text(c, cur).FontSize(10.5).TextColor(tc.Text)
					ui.Icon(c, icons.TablerChevronDown).Width(10).Height(10).TextColor(tc.IconMuted)
				})
				sel.Menu(func(m *ui.Menu) {
					for _, opt := range p.Options {
						ov := opt
						if m.Item(ov).Chosen() {
							p.Value = ov
							st.ParamsDirty = true
							a.pushLiveStudioParam(artifactID, st.DraftParams, p.Key, ov)
						}
					}
				})
			})

		default: // "number"
			val := anyToFloat64(p.Value, p.Min)
			minV := p.Min
			maxV := p.Max
			if maxV <= minV {
				maxV = 1
			}
			ui.Row(c).AlignItems(ui.Center).Children(func() {
				ui.Text(c, p.Label).FontSize(11).FontWeight(500).TextColor(tc.Text).Grow(1)
				ui.Text(c, fmt.Sprintf("%.2f", val)).FontSize(10.5).FontWeight(600).TextColor(tc.TextMuted)
			})
			sl := ui.Slider(c.Key("sl-"+p.Key), &val, minV, maxV).FillWidth()
			if sl.Changed() {
				p.Value = val
				st.ParamsDirty = true
				a.pushLiveStudioParam(artifactID, st.DraftParams, p.Key, val)
			}
		}
	})
}

func (a *AppUI) pushLiveStudioParam(artifactID string, all []corestudio.StudioParamDef, key string, val any) {
	if st := a.studioState(); st.Store != nil {
		_ = st.Store.SaveParams(artifactID, all)
	}
	a.studioWebViewRun(corestudio.BuildParamChangeJS(key, val))
}

func anyToFloat64(v any, fallback float64) float64 {
	switch x := v.(type) {
	case float64:
		return x
	case float32:
		return float64(x)
	case int:
		return float64(x)
	case int64:
		return float64(x)
	default:
		return fallback
	}
}
