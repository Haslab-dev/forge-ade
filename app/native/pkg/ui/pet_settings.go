package ui

import (
	"fmt"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/pet"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

func (a *AppUI) renderSettingsTabPets(c *ui.Context, tc theme.ThemeColors, _ *settings.SettingsManager) {
	// 1. Visibility, Size & Position card
	ui.Column(c).FillWidth().Padding(16).Radius(10).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Gap(14).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Box(c).Size(30, 30).Radius(8).Background(tc.Accent.Alpha(0.12)).
				AlignItems(ui.Center).Justify(ui.Center).Children(func() {
				ui.Icon(c, icons.TablerRobot).Width(15).Height(15).TextColor(tc.Accent)
			})
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "Coding Pet").FontSize(13).FontWeight(600)
				ui.Text(c, "Interactive companion that reacts to your editor typing, saves, and AI agent activity.").FontSize(11).TextColor(tc.TextMuted)
			})
			toggle := ui.Toggle(c.Key("pet-show-toggle"), &a.ShowPet, "")
			if toggle.Changed() {
				a.SaveUIPrefs()
			}
		})

		ui.Box(c).FillWidth().Height(1).Background(tc.Border.Alpha(0.6))

		// Size selector
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "Pet Size").FontSize(12.5).FontWeight(500)
				ui.Text(c, "Adjust the floating pet size in the workspace.").FontSize(11).TextColor(tc.TextMuted)
			})
			curSize := defaultPetDisplaySize
			if a.Pet != nil && a.Pet.DisplaySize > 0 {
				curSize = a.Pet.DisplaySize
			}
			for _, sz := range []struct {
				Label string
				Val   float32
			}{
				{"Compact", 88},
				{"Normal", 104},
				{"Large", 128},
			} {
				thisSz := sz
				active := curSize == thisSz.Val
				btn := func() ui.Element {
					if active {
						return ui.PrimaryButton(c.Key("pet-sz-"+thisSz.Label), thisSz.Label).FontSize(11.5)
					}
					return ui.Button(c.Key("pet-sz-"+thisSz.Label), thisSz.Label).FontSize(11.5)
				}()
				if btn.Clicked() && a.Pet != nil {
					a.Pet.DisplaySize = thisSz.Val
					a.SaveUIPrefs()
				}
			}
			if ui.Button(c.Key("pet-reset-pos"), "Reset Position").FontSize(11.5).Clicked() && a.Pet != nil {
				a.Pet.OffsetRight = 18
				a.Pet.OffsetBottom = 14
				a.SaveUIPrefs()
			}
		})
	})

	// 2. Pet Pack Loader card
	ui.Column(c).FillWidth().Padding(16).Radius(10).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(10).Children(func() {
			ui.Column(c).Grow(1).Gap(2).Children(func() {
				ui.Text(c, "Pet Pack Loader").FontSize(13).FontWeight(600)
				ui.Text(c, "Import a .zip pet pack (sprite-sheet pet.json + spritesheet.webp/png, or nsgo-pet packs) into ~/.forge-ade/pets.").FontSize(11).TextColor(tc.TextMuted)
			})
			if ui.PrimaryButton(c.Key("pet-import-zip"), "Load Pet Pack (.zip)").FontSize(11.5).Clicked() {
				a.pickAndImportPetZip()
			}
		})
	})

	// 3. Installed Pets list
	activeID := "nsgo-chan"
	if a.Pet != nil && a.Pet.Pack != nil && a.Pet.Pack.ID != "" {
		activeID = a.Pet.Pack.ID
	}
	pets := AvailablePets()

	ui.Column(c).FillWidth().Padding(16).Radius(10).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Gap(10).Children(func() {
		ui.Text(c, fmt.Sprintf("Installed Pets (%d)", len(pets))).FontSize(13).FontWeight(600)

		for _, p := range pets {
			thisPet := p
			isActive := thisPet.ID == activeID
			row := ui.Row(c.Key("pet-row-"+thisPet.ID)).FillWidth().Padding(10, 12).Radius(8).
				AlignItems(ui.Center).Gap(10).
				Background(tc.Canvas).BorderWidth(1).BorderColor(tc.Border)
			if isActive {
				row.BorderColor(tc.Accent.Alpha(0.6)).Background(tc.Accent.Alpha(0.06))
			}
			row.Children(func() {
				ui.Column(c).Grow(1).Gap(2).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Gap(6).Children(func() {
						ui.Text(c, thisPet.Name).FontSize(12.5).FontWeight(600)
						if thisPet.BuiltIn {
							ui.Row(c).Padding(2, 6).Radius(999).Background(tc.Border.Alpha(0.45)).Children(func() {
								ui.Text(c, "Built-in").FontSize(10).TextColor(tc.TextMuted)
							})
						}
						if isActive {
							ui.Row(c).Padding(2, 6).Radius(999).Background(tc.Accent.Alpha(0.16)).Children(func() {
								ui.Text(c, "Active").FontSize(10).FontWeight(600).TextColor(tc.Accent)
							})
						}
					})
					if thisPet.Description != "" {
						ui.Text(c, thisPet.Description).FontSize(11).TextColor(tc.TextMuted)
					} else {
						ui.Text(c, thisPet.ID).FontSize(11).TextColor(tc.TextMuted)
					}
				})
				if !isActive {
					if ui.Button(c.Key("pet-use-"+thisPet.ID), "Use").FontSize(11.5).Clicked() {
						if a.Pet != nil {
							a.Pet.SwitchPet(thisPet.ID)
							a.ShowPet = true
							a.EnsurePetWindow()
							a.SaveUIPrefs()
						}
					}
				}
				if !thisPet.BuiltIn {
					if ui.Button(c.Key("pet-del-"+thisPet.ID), "Remove").FontSize(11.5).Clicked() {
						if err := pet.RemoveInstalledPet(pet.PetsDir(), thisPet.ID); err != nil {
							a.queueToast(ui.Toast{Title: "Remove failed", Description: err.Error(), Type: "error"})
						} else {
							if isActive && a.Pet != nil {
								a.Pet.SwitchPet("nsgo-chan")
								a.SaveUIPrefs()
							}
							a.queueToast(ui.Toast{Title: "Pet removed", Description: thisPet.Name, Type: "info"})
						}
					}
				}
			})
		}
	})
}

func (a *AppUI) pickAndImportPetZip() {
	if a.Window == nil {
		return
	}
	win := a.Window
	go func() {
		paths, err := mygo.Dialog.Open(mygo.OpenDialogOptions{
			Parent: win,
			Title:  "Load Coding Pet Pack (.zip)",
			Filters: []mygo.FileFilter{
				{
					Name:       "Pet Pack Archives",
					Extensions: []string{"zip"},
				},
			},
		})
		if err != nil || len(paths) == 0 {
			return
		}
		info, importErr := pet.ImportPetZip(paths[0], pet.PetsDir())
		a.runOnUI(func() {
			if importErr != nil {
				a.queueToast(ui.Toast{
					Title:       "Failed to load pet pack",
					Description: importErr.Error(),
					Type:        "error",
				})
				a.invalidateUI()
				return
			}
			if a.Pet != nil {
				a.Pet.SwitchPet(info.ID)
			} else {
				a.Pet = NewPetController(info.ID)
			}
			a.ShowPet = true
			a.EnsurePetWindow()
			a.SaveUIPrefs()
			a.queueToast(ui.Toast{
				Title:       "Pet loaded",
				Description: fmt.Sprintf("%s is now active!", info.Name),
				Type:        "success",
			})
			a.invalidateUI()
		})
	}()
}
