package ui

import (
	"embed"
	"fmt"
	"math/rand/v2"
	"os"
	"path/filepath"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/pet"
)

//go:embed assets/pets/nsgo-chan/pet.json assets/pets/nsgo-chan/animations.json assets/pets/nsgo-chan/clips/*.fpet
var embeddedPetFS embed.FS

const defaultPetDisplaySize float32 = 104

// PetController manages the active coding pet's playback, animation policy,
// drag position, and coding-activity reactivity inside AppUI.
type PetController struct {
	Pack    *pet.Pack
	Tracker *pet.ActivityTracker

	rnd         *rand.Rand
	player      *ui.VideoPlayer
	currentRule pet.Rule
	clipEndsAt  time.Time
	nextEventAt time.Time
	lastDaily   string

	dragging       bool
	dragMoved      bool
	wasCoding      bool
	bubbleUntil    time.Time
	bubbleOverride string

	// DisplaySize controls the rendered width/height in points (default 104).
	DisplaySize float32

	// OffsetRight and OffsetBottom position the pet relative to the window's
	// bottom-right corner.
	OffsetRight  float32
	OffsetBottom float32
}

// loadPetPack loads a pet by ID from ~/.forge-ade/pets/<id>, falling back to
// the built-in nsgo-chan pack.
func loadPetPack(petID string) *pet.Pack {
	if petID != "" && petID != "nsgo-chan" {
		if petsDir := pet.PetsDir(); petsDir != "" {
			extDir := filepath.Join(petsDir, petID)
			if info, statErr := os.Stat(filepath.Join(extDir, "pet.json")); statErr == nil && !info.IsDir() {
				if loaded, loadErr := pet.LoadPackDir(extDir, petID); loadErr == nil {
					return loaded
				}
			}
		}
	}
	loaded, err := pet.LoadPackFS(embeddedPetFS, "assets/pets/nsgo-chan", "nsgo-chan")
	if err != nil {
		return nil
	}
	return loaded
}

// NewPetController loads the default embedded pet (or an external pack from
// ~/.forge-ade/pets/<petID> if present) and starts the greeting clip.
func NewPetController(petID string) *PetController {
	pack := loadPetPack(petID)
	if pack == nil {
		return nil
	}

	now := time.Now()
	pc := &PetController{
		Pack:         pack,
		Tracker:      pet.NewActivityTracker(),
		rnd:          rand.New(rand.NewPCG(uint64(now.UnixNano()), 0x666F726765)),
		nextEventAt:  now.Add(time.Duration(pack.EventSeconds) * time.Second),
		DisplaySize:  defaultPetDisplaySize,
		OffsetRight:  18,
		OffsetBottom: 14,
	}
	if r := pack.Policy.Find(pack.Clips.Greeting); r.ID != "" {
		pc.playRule(r, false)
	} else {
		pc.pickNext(now)
	}
	pc.ShowBubble("Hey! Ready to code?", 3500*time.Millisecond)
	return pc
}

// SwitchPet swaps the active pet pack while preserving coding stats and position.
func (pc *PetController) SwitchPet(petID string) {
	if pc == nil {
		return
	}
	pack := loadPetPack(petID)
	if pack == nil {
		return
	}
	if pc.player != nil {
		pc.player.Close()
		pc.player = nil
	}
	now := time.Now()
	pc.Pack = pack
	pc.currentRule = pet.Rule{}
	pc.clipEndsAt = time.Time{}
	pc.nextEventAt = now.Add(time.Duration(pack.EventSeconds) * time.Second)
	if r := pack.Policy.Find(pack.Clips.Greeting); r.ID != "" {
		pc.playRule(r, false)
	} else {
		pc.pickNext(now)
	}
	pc.ShowBubble(fmt.Sprintf("%s joined!", pack.Name), 3500*time.Millisecond)
}

// AvailablePets returns the built-in pet plus all custom packs installed in
// ~/.forge-ade/pets.
func AvailablePets() []pet.PetInfo {
	out := []pet.PetInfo{
		{
			ID:          "nsgo-chan",
			Name:        "NSGo 酱",
			Description: "Built-in animated mascot from nsgo-pet",
			BuiltIn:     true,
		},
	}
	out = append(out, pet.ListInstalledPets(pet.PetsDir())...)
	return out
}

// Close releases the active video player.
func (pc *PetController) Close() {
	if pc == nil {
		return
	}
	if pc.player != nil {
		pc.player.Close()
		pc.player = nil
	}
}

// ShowBubble displays a temporary speech bubble above the pet.
func (pc *PetController) ShowBubble(msg string, dur time.Duration) {
	if pc == nil {
		return
	}
	pc.bubbleOverride = msg
	pc.bubbleUntil = time.Now().Add(dur)
}

// Tick advances coding-activity timers and transitions clips when a non-looping
// clip finishes or when coding activity spikes. Returns true if the UI should
// invalidate to reflect a state change.
func (pc *PetController) Tick(now time.Time) bool {
	if pc == nil || pc.Pack == nil {
		return false
	}
	pc.Tracker.Tick(now)

	if pc.dragging {
		return false
	}

	ctx := pc.Tracker.Context(now)
	if ctx.Coding && !pc.wasCoding {
		pc.wasCoding = true
		// React promptly when the user starts coding while idle.
		if pc.currentRule.Pool == "Idle" {
			if r, ok := pc.Pack.Policy.Pick("Event", ctx, pc.rnd); ok && r.WorkKind == "Coding" {
				pc.playRule(r, false)
				return true
			}
		}
	} else if !ctx.Coding {
		pc.wasCoding = false
	}

	if !pc.clipEndsAt.IsZero() && now.After(pc.clipEndsAt) {
		pc.pickNext(now)
		return true
	}
	return false
}

func (pc *PetController) pickNext(now time.Time) {
	if pc == nil || pc.Pack == nil || pc.Pack.Policy == nil {
		return
	}
	ctx := pc.Tracker.Context(now)

	// Daily clip check
	today := now.Format("2006-01-02")
	if pc.Pack.Clips.Daily != "" && now.Hour() == pc.Pack.Clips.DailyHour && pc.lastDaily != today {
		if r := pc.Pack.Policy.Find(pc.Pack.Clips.Daily); r.ID != "" {
			pc.lastDaily = today
			pc.playRule(r, false)
			return
		}
	}

	// Periodic event clip check
	if !pc.nextEventAt.IsZero() && now.After(pc.nextEventAt) {
		pc.nextEventAt = now.Add(time.Duration(pc.Pack.EventSeconds) * time.Second)
		if r, ok := pc.Pack.Policy.Pick("Event", ctx, pc.rnd); ok {
			pc.playRule(r, false)
			return
		}
	}

	// Idle pool
	if r, ok := pc.Pack.Policy.Pick("Idle", ctx, pc.rnd); ok {
		pc.playRule(r, false)
		return
	}
	if r := pc.Pack.Policy.Find(pc.Pack.Clips.Idle); r.ID != "" {
		pc.playRule(r, false)
	}
}

func (pc *PetController) playRule(r pet.Rule, loop bool) {
	if pc == nil || pc.Pack == nil || r.File == "" {
		return
	}
	dec, clipDur, err := pc.Pack.OpenClipDecoder(r.File)
	if err != nil {
		return
	}
	vp, err := ui.NewVideoPlayer(dec)
	if err != nil {
		return
	}
	vp.SetLoop(loop)

	if pc.player != nil {
		pc.player.Close()
	}
	pc.player = vp
	pc.currentRule = r

	if loop {
		pc.clipEndsAt = time.Time{}
	} else {
		if clipDur < 1500*time.Millisecond {
			clipDur = 2500 * time.Millisecond
		}
		pc.clipEndsAt = time.Now().Add(clipDur)
	}
}

// renderPetOverlay draws the floating interactive coding pet in the bottom-right
// corner (draggable anywhere within the window).
func (a *AppUI) renderPetOverlay(c *ui.Context) {
	if !a.ShowPet || a.Pet == nil || a.Pet.Pack == nil {
		return
	}
	pc := a.Pet
	tc := a.ThemeMgr.Colors()

	bottomOffset := pc.OffsetBottom
	if a.Mode == ModeAgent && bottomOffset < AgentBottomBarHeight+8 {
		bottomOffset = AgentBottomBarHeight + 8
	}
	rightOffset := pc.OffsetRight

	size := pc.DisplaySize
	if size <= 0 {
		size = defaultPetDisplaySize
	}

	// Keep the pet within reasonable bounds of the viewport.
	if rightOffset < 4 {
		rightOffset = 4
	}
	if bottomOffset < 4 {
		bottomOffset = 4
	}
	maxW, maxH := c.Size()
	if maxW > 0 && rightOffset > maxW-size-8 {
		rightOffset = maxW - size - 8
	}
	if maxH > 0 && bottomOffset > maxH-size-40 {
		bottomOffset = maxH - size - 40
	}

	now := time.Now()
	snap := pc.Tracker.Snapshot(now)

	container := ui.Column(c.Key("coding-pet-root")).
		Absolute().
		Right(rightOffset).
		Bottom(bottomOffset).
		AlignItems(ui.Center).
		Gap(4)

	container.Children(func() {
		// Speech bubble (shown temporarily on click/greeting/milestones)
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

		// Pet sprite box (draggable + clickable + context menu)
		petBox := ui.Box(c.Key("pet-sprite-box")).
			Size(size, size).
			Cursor(ui.CursorPointer)

		dx, dy, held := petBox.Dragged()
		if held {
			if !pc.dragging {
				pc.dragging = true
				pc.dragMoved = false
				if r := pc.Pack.Policy.Find(pc.Pack.Clips.Drag); r.ID != "" {
					pc.playRule(r, true)
				}
			}
			if dx != 0 || dy != 0 {
				pc.dragMoved = true
				pc.OffsetRight -= dx
				pc.OffsetBottom -= dy
				if pc.OffsetRight < 4 {
					pc.OffsetRight = 4
				}
				if pc.OffsetBottom < 4 {
					pc.OffsetBottom = 4
				}
			}
		} else if pc.dragging {
			pc.dragging = false
			pc.pickNext(now)
		}

		if petBox.Clicked() && !pc.dragMoved {
			ctx := pc.Tracker.Context(now)
			if r, ok := pc.Pack.Policy.Pick("Click", ctx, pc.rnd); ok {
				pc.playRule(r, false)
			}
			pc.ShowBubble(snap.BubbleText, 4*time.Second)
		}

		petBox.ContextMenu(func(m *ui.Menu) {
			m.Item(fmt.Sprintf("%s • %s", pc.Pack.Name, snap.BubbleText)).Disabled(true)
			m.Separator()
			if m.Item("Code Together").Chosen() {
				if r := pc.Pack.Policy.Find("coding"); r.ID != "" {
					pc.playRule(r, false)
				}
			}
			if m.Item("High Five").Chosen() {
				if r := pc.Pack.Policy.Find("high-five"); r.ID != "" {
					pc.playRule(r, false)
				}
			}
			if m.Item("Peek").Chosen() {
				if r := pc.Pack.Policy.Find("peek"); r.ID != "" {
					pc.playRule(r, false)
				}
			}
			if m.Item("Snack Time").Chosen() {
				if r := pc.Pack.Policy.Find("snack"); r.ID != "" {
					pc.playRule(r, false)
				}
			}
			m.Separator()
			if m.Item("Show Coding Stats").Chosen() {
				pc.ShowBubble(snap.BubbleText, 5*time.Second)
			}
			if m.Item("Coding Pet Settings...").Chosen() {
				if a.Settings != nil {
					a.Settings.ActiveTab = 19 // settings.SettingsTabPets
				}
				a.openSettings()
			}
			if m.Item("Reset Position").Chosen() {
				pc.OffsetRight = 18
				pc.OffsetBottom = 14
			}
			if m.Item("Hide Pet").Chosen() {
				a.ShowPet = false
			}
		})

		petBox.Children(func() {
			if pc.player != nil {
				ui.Video(c, pc.player).Fill().Fit(ui.Contain)
			}
		})

		// Subtle activity pill on hover or while actively coding
		if petBox.Hovered() || snap.Coding {
			dotColor := tc.TextMuted
			if snap.Coding {
				dotColor = tc.Success
			} else if snap.AgentBusy {
				dotColor = tc.Accent
			}
			ui.Row(c.Key("pet-status-pill")).
				Height(18).
				Padding(0, 7).
				Radius(999).
				Gap(5).
				AlignItems(ui.Center).
				Background(tc.SurfaceOverlay.Alpha(0.92)).
				BorderWidth(1).
				BorderColor(tc.Border).
				Children(func() {
					ui.Box(c).Size(5, 5).Radius(2.5).Background(dotColor)
					ui.Text(c, snap.StatusLabel).FontSize(10).FontWeight(500).TextColor(tc.TextMuted).SingleLine()
				})
		}
	})
}
