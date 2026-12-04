package ui

import (
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
)

// PetWindow hosts the coding pet in a small always-on-top frameless window,
// so pet animation (12fps repaints) never invalidates the main ForgeADE window.
type PetWindow struct {
	Win   *mygo.Window
	appUI *AppUI
}

const petWindowPad = 140 // room above sprite for the speech bubble

// petEnabled is a temporary kill switch: set to true to re-enable the coding
// pet overlay + detached window. All entry points no-op while false.
const petEnabled = false

// EnsurePetWindow creates or destroys the detached pet window to match ShowPet.
func (a *AppUI) EnsurePetWindow() {
	if a == nil || !petEnabled || !a.ShowPet {
		a.ClosePetWindow()
		return
	}
	if a.PetWindow != nil && a.PetWindow.Win != nil && !a.PetWindow.Win.IsDestroyed() {
		return
	}
	a.PetWindow = &PetWindow{appUI: a}
	a.PetWindow.open()
}

func (pw *PetWindow) open() {
	a := pw.appUI
	pc := a.Pet
	if pc == nil {
		return
	}
	size := pc.DisplaySize
	if size <= 0 {
		size = defaultPetDisplaySize
	}
	win := mygo.NewWindow(mygo.WindowOptions{
		Title:         "Coding Pet",
		Width:         int(size) + 24,
		Height:        int(size) + petWindowPad,
		Frameless:     true,
		Transparent:   true,
		AlwaysOnTop:   true,
		SkipTaskbar:   true,
		DisableResize: true,
		CornerRadius:  12,
		Content:       ui.View(pw.render),
	})
	pw.Win = win

	// Pet window mirrors main-window close ( quitting the app quits both).
	win.OnClosed(func() {
		if a.PetWindow != nil && a.PetWindow.Win == win {
			a.PetWindow.Win = nil
		}
	})

	// Warm the first frame so the sprite shows immediately.
	a.runOnUI(func() {
		if pc := a.Pet; pc != nil && pc.Pack != nil {
			_ = pc.Tracker.Snapshot(time.Now())
		}
	})
}

// ClosePetWindow destroys the detached window if present.
func (a *AppUI) ClosePetWindow() {
	if a == nil || a.PetWindow == nil {
		return
	}
	if w := a.PetWindow.Win; w != nil && !w.IsDestroyed() {
		w.Close()
	}
	a.PetWindow = nil
}

// render draws the pet sprite + bubble as the detached window's content.
// Dragging anywhere on the sprite moves the window (no offset math needed).
func (pw *PetWindow) render(c *ui.Context) {
	a := pw.appUI
	pc := a.Pet
	if a == nil || pc == nil || pc.Pack == nil {
		return
	}
	tc := a.ThemeMgr.Colors()
	now := time.Now()
	snap := pc.Tracker.Snapshot(now)
	size := pc.DisplaySize
	if size <= 0 {
		size = defaultPetDisplaySize
	}

	root := ui.Column(c.Key("pet-window-root")).Fill().AlignItems(ui.Center).Gap(4)
	root.Children(func() {
		showBubble := !pc.bubbleUntil.IsZero() && now.Before(pc.bubbleUntil)
		if showBubble {
			text := pc.bubbleOverride
			if text == "" {
				text = snap.BubbleText
			}
			ui.Row(c.Key("pet-bubble")).
				Padding(4, 9).
				Radius(10).
				Background(tc.SurfaceOverlay).
				BorderWidth(1).
				BorderColor(tc.Border).
				Shadow(0, 3, 10, 0, ui.RGBA(0, 0, 0, 0.18)).
				Children(func() {
					ui.Text(c, text).FontSize(10.5).FontWeight(500).TextColor(tc.Text).SingleLine()
				})
		}

		petBox := ui.Box(c.Key("pet-sprite-box")).
			Size(size, size).
			Cursor(ui.CursorPointer).
			DragWindow() // moves the frameless window itself

		petBox.ContextMenu(func(m *ui.Menu) {
			m.Item(pc.Pack.Name + " • " + snap.BubbleText).Disabled(true)
			m.Separator()
			if m.Item("Give Snack / Coffee ☕").Chosen() {
				pc.Tracker.GiveRest(15 * time.Minute)
				pc.playAny([]string{"snack", "high-five"}, false)
				pc.ShowBubble("Refreshed!", 4*time.Second)
			}
			if m.Item("Show Coding Stats").Chosen() {
				pc.ShowBubble(snap.BubbleText, 5*time.Second)
			}
			if m.Item("Coding Pet Settings...").Chosen() {
				if a.Settings != nil {
					a.Settings.ActiveTab = 19
				}
				a.openSettings()
			}
			if m.Item("Hide Pet").Chosen() {
				a.ShowPet = false
				a.SaveUIPrefs()
			}
		})

		petBox.Children(func() {
			if pc.bitmap != nil {
				ui.Box(c.Key("pet-canvas")).Fill().Draw(func(p *ui.Painter, r ui.Rect) {
					pc.drawFrame(p, r)
				})
			}
			if snap.Dizzy || snap.Exhausted {
				badge := "😮‍💨"
				badgeBg := tc.Warning.Alpha(0.92)
				if snap.Dizzy {
					badge = "💫"
					badgeBg = tc.Error.Alpha(0.92)
				}
				ui.Row(c.Key("pet-mood-badge")).
					Absolute().Top(2).Right(2).
					Padding(2, 5).Radius(999).
					Background(badgeBg).
					Children(func() {
						ui.Text(c, badge).FontSize(10)
					})
			}
		})

		if petBox.Hovered() || snap.Coding || snap.Dizzy || snap.Exhausted || snap.AgentBusy {
			dotColor := tc.TextMuted
			switch {
			case snap.Dizzy:
				dotColor = tc.Error
			case snap.Exhausted:
				dotColor = tc.Warning
			case snap.Coding:
				dotColor = tc.Accent
			}
			ui.Row(c.Key("pet-activity-dot")).
				Padding(2, 8).Radius(999).
				Background(dotColor.Alpha(0.85)).
				Children(func() {
					ui.Text(c, "coding").FontSize(9).TextColor(tc.Text)
				})
		}
	})
}

// InvalidatePetWindow repaints only the pet window (cheap, small surface).
func (a *AppUI) InvalidatePetWindow() {
	if a == nil || a.PetWindow == nil {
		return
	}
	if w := a.PetWindow.Win; w != nil && !w.IsDestroyed() {
		w.Invalidate()
	}
}
