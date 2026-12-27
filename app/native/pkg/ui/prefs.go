package ui

// prefs.go persists the UI preferences that the wails version kept in
// localStorage: theme, layout sizes/visibility, follow-agent, view modes,
// filter state. Stored as ~/.forge-ade/ui-prefs.json.

import (
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/fsutil"
)

// uiPrefs is the persisted shape.
type uiPrefs struct {
	Appearance           string                       `json:"appearance"`
	PaletteID            string                       `json:"palette_id"`
	GlassEnabled         bool                         `json:"glass_enabled,omitempty"`
	GlassOpacity         *float32                     `json:"glass_opacity,omitempty"`
	BackgroundKind       string                       `json:"background_kind,omitempty"`
	BackgroundPreset     string                       `json:"background_preset,omitempty"`
	BackgroundImage      string                       `json:"background_image,omitempty"`
	BackgroundOpacity    *float32                     `json:"background_opacity,omitempty"`
	BackgroundBlur       float32                      `json:"background_blur,omitempty"`
	ChatWidth            string                       `json:"chat_width"`
	DiffScheme           string                       `json:"diff_scheme"`
	ShowLeftSidebar      bool                         `json:"show_left_sidebar"`
	ShowRightDrawer      bool                         `json:"show_right_drawer"`
	ShowBottomTerminal   bool                         `json:"show_bottom_terminal"`
	EnableSnapshots      bool                         `json:"enable_snapshots,omitempty"`
	LeftSidebarWidth     float32                      `json:"left_sidebar_width"`
	RightDrawerWidth     float32                      `json:"right_drawer_width"`
	BottomTerminalHeight float32                      `json:"bottom_terminal_height"`
	FollowAgent          bool                         `json:"follow_agent"`
	LeftSidebarView      string                       `json:"left_sidebar_view"`
	SidebarListView      string                       `json:"sidebar_list_view"`
	ProjectFilter        string                       `json:"project_filter"`
	TaskSortBy           string                       `json:"task_sort_by"`
	ProjectOrder         []string                     `json:"project_order"` // custom sidebar project-group order
	RailPinnedProjects   []string                     `json:"rail_pinned_projects,omitempty"`
	RailHiddenProjects   []string                     `json:"rail_hidden_projects,omitempty"`
	ProjectIcons         map[string]ProjectIconConfig `json:"project_icons,omitempty"`
	CustomProjects       []CustomProject              `json:"custom_projects,omitempty"`
	RightDrawerTab       *int                         `json:"right_drawer_tab,omitempty"`
	DrawerTabs           []DrawerTabInstance          `json:"drawer_tabs,omitempty"`
	DrawerActiveIdx      int                          `json:"drawer_active_idx,omitempty"`
	SideFileTabs         []string                     `json:"side_file_tabs,omitempty"`
	ActiveSideFile       string                       `json:"active_side_file,omitempty"`
	SideFileDiffMode     map[string]bool              `json:"side_file_diff_mode,omitempty"`
	AgentOpenTabs        []string                     `json:"agent_open_tabs,omitempty"`
	ActiveSessionID      string                       `json:"active_session_id,omitempty"`
	AgentSplitSessionID  string                       `json:"agent_split_session_id,omitempty"`
	AgentSplitWidth      float32                      `json:"agent_split_width,omitempty"`
	ActiveModel          string                       `json:"active_model,omitempty"`
	ActiveAgentID        string                       `json:"active_agent_id,omitempty"`
	ShowPet              *bool                        `json:"show_pet,omitempty"`
	PetID                string                       `json:"pet_id,omitempty"`
	PetSize              *float32                     `json:"pet_size,omitempty"`
	PetOffsetRight       *float32                     `json:"pet_offset_right,omitempty"`
	PetOffsetBottom      *float32                     `json:"pet_offset_bottom,omitempty"`
}

func (a *AppUI) prefsPath() string {
	if a != nil && a.Engine != nil && a.Engine.DataDir != "" {
		return filepath.Join(a.Engine.DataDir, "ui-prefs.json")
	}
	home, err := os.UserHomeDir()
	if err != nil {
		return ""
	}
	return filepath.Join(home, ".forge-ade", "ui-prefs.json")
}

// loadUIPrefs applies persisted preferences onto the app state + theme.
func (a *AppUI) loadUIPrefs() {
	path := a.prefsPath()
	if path == "" {
		return
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return
	}
	var p uiPrefs
	if err := json.Unmarshal(data, &p); err != nil {
		return
	}

	if a.ThemeMgr != nil {
		switch p.Appearance {
		case "dark", "light":
			a.ThemeMgr.Appearance = p.Appearance
		}
		if theme.IsKnownPalette(p.PaletteID) {
			a.ThemeMgr.PaletteID = p.PaletteID
		}
		a.ThemeMgr.GlassEnabled = p.GlassEnabled
		if p.GlassOpacity != nil {
			a.ThemeMgr.GlassOpacity = *p.GlassOpacity
			a.ThemeMgr.GlassOpacitySet = true
		}
		switch p.BackgroundKind {
		case theme.BackgroundKindNone, theme.BackgroundKindPreset, theme.BackgroundKindImage:
			a.ThemeMgr.BackgroundKind = p.BackgroundKind
		}
		if _, ok := theme.LookupBackgroundPreset(p.BackgroundPreset); ok {
			a.ThemeMgr.BackgroundPreset = p.BackgroundPreset
		}
		if p.BackgroundImage != "" {
			a.ThemeMgr.BackgroundImage = p.BackgroundImage
		}
		if p.BackgroundOpacity != nil {
			a.ThemeMgr.BackgroundOpacity = *p.BackgroundOpacity
			a.ThemeMgr.BackgroundOpacitySet = true
		}
		if p.BackgroundBlur >= 0 {
			a.ThemeMgr.BackgroundBlur = p.BackgroundBlur
		}
		switch p.ChatWidth {
		case "comfortable", "wide", "full":
			a.ThemeMgr.ChatWidth = p.ChatWidth
		}
		switch p.DiffScheme {
		case "classic", "modern":
			a.ThemeMgr.DiffScheme = p.DiffScheme
		}
	}

	// Layout: restore sizes only within sane clamps so a corrupt file never
	// breaks the layout.
	if p.LeftSidebarWidth >= 200 && p.LeftSidebarWidth <= 600 {
		a.LeftSidebarWidth = p.LeftSidebarWidth
	}
	if p.RightDrawerWidth >= 280 && p.RightDrawerWidth <= 900 {
		a.RightDrawerWidth = p.RightDrawerWidth
	}
	if p.BottomTerminalHeight >= 120 && p.BottomTerminalHeight <= 600 {
		a.BottomTerminalHeight = p.BottomTerminalHeight
	}
	if p.ShowLeftSidebar != a.ShowLeftSidebar {
		a.ShowLeftSidebar = p.ShowLeftSidebar
	}
	a.ShowRightDrawer = p.ShowRightDrawer
	// Terminal dock starts closed on app launch (deliberately not auto-opened on startup).
	a.ShowBottomTerminal = false
	a.FollowAgent = p.FollowAgent
	// Intentional reset: the app always opens in chat view; agent_view_mode
	// is deliberately not persisted.
	a.AgentViewMode = AgentViewChat
	switch p.LeftSidebarView {
	case "tasks", "files":
		a.LeftSidebarView = p.LeftSidebarView
	}
	switch p.SidebarListView {
	case "project", "timeline":
		a.SidebarListView = p.SidebarListView
	}
	if p.ProjectFilter != "" {
		a.ProjectFilter = p.ProjectFilter
	}
	switch p.TaskSortBy {
	case "updated", "created":
		a.TaskSortBy = p.TaskSortBy
	}
	// Custom project-group order survives restarts; "General" is pinned by
	// the renderer regardless of what the stored list contains.
	if len(p.ProjectOrder) > 0 {
		a.ProjectOrder = p.ProjectOrder
	}
	if len(p.RailPinnedProjects) > 0 {
		a.RailPinnedProjects = p.RailPinnedProjects
	}
	if len(p.RailHiddenProjects) > 0 {
		a.RailHiddenProjects = p.RailHiddenProjects
	}
	if len(p.ProjectIcons) > 0 {
		a.ProjectIcons = p.ProjectIcons
	}
	if len(p.CustomProjects) > 0 {
		a.CustomProjects = p.CustomProjects
	}
	if a.Settings != nil {
		a.Settings.EnableSnapshots = p.EnableSnapshots
	}
	if a.Agent != nil {
		a.Agent.SetSnapshotsEnabled(p.EnableSnapshots)
	}
	if p.RightDrawerTab != nil {
		a.RightDrawerTab = *p.RightDrawerTab
	}
	if len(p.DrawerTabs) > 0 {
		restored := make([]DrawerTabInstance, 0, len(p.DrawerTabs))
		for _, dt := range p.DrawerTabs {
			// Skip ephemeral terminal/chat instances without backing process;
			// singleton panes & launcher restore directly.
			if dt.Kind == RightTabTerminal || dt.Kind == RightTabChat {
				continue
			}
			restored = append(restored, dt)
		}
		if len(restored) > 0 {
			a.DrawerTabs = restored
			idx := p.DrawerActiveIdx
			if idx < 0 || idx >= len(restored) {
				idx = 0
			}
			a.drawerActiveIdx = idx
			a.RightDrawerTab = restored[idx].Kind
		}
	}
	if len(p.SideFileTabs) > 0 {
		a.SideFileTabs = append([]string(nil), p.SideFileTabs...)
		a.ActiveSideFile = p.ActiveSideFile
		if a.ActiveSideFile == "" && len(a.SideFileTabs) > 0 {
			a.ActiveSideFile = a.SideFileTabs[0]
		}
	}
	if len(p.SideFileDiffMode) > 0 {
		if a.SideFileDiffMode == nil {
			a.SideFileDiffMode = make(map[string]bool)
		}
		for k, v := range p.SideFileDiffMode {
			a.SideFileDiffMode[k] = v
		}
	}
	if len(p.AgentOpenTabs) > 0 {
		a.pendingOpenTabs = append([]string(nil), p.AgentOpenTabs...)
	}
	if p.ActiveSessionID != "" {
		a.pendingActiveSessionID = p.ActiveSessionID
	}
	if p.AgentSplitSessionID != "" {
		a.pendingSplitSessionID = p.AgentSplitSessionID
	}
	if p.AgentSplitWidth > 0 {
		a.AgentSplitWidth = p.AgentSplitWidth
	}
	if p.ActiveModel != "" {
		a.pendingActiveModel = p.ActiveModel
	}
	if p.ActiveAgentID != "" {
		a.pendingActiveAgentID = p.ActiveAgentID
	}
	if p.ShowPet != nil {
		a.ShowPet = *p.ShowPet
		a.EnsurePetWindow()
	}
	if a.Pet != nil {
		if p.PetID != "" && (a.Pet.Pack == nil || a.Pet.Pack.ID != p.PetID) {
			a.Pet.SwitchPet(p.PetID)
		}
		if p.PetSize != nil && *p.PetSize > 0 {
			a.Pet.DisplaySize = *p.PetSize
		}
		if p.PetOffsetRight != nil {
			a.Pet.OffsetRight = *p.PetOffsetRight
		}
		if p.PetOffsetBottom != nil {
			a.Pet.OffsetBottom = *p.PetOffsetBottom
		}
	}
}

func cloneStringSlice(in []string) []string {
	if len(in) == 0 {
		return nil
	}
	out := make([]string, len(in))
	copy(out, in)
	return out
}

func cloneStringMap(in map[string]string) map[string]string {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]string, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

func cloneBoolMap(in map[string]bool) map[string]bool {
	if len(in) == 0 {
		return nil
	}
	out := make(map[string]bool, len(in))
	for k, v := range in {
		out[k] = v
	}
	return out
}

// buildUIPrefsSnapshot builds a deep-copied, immutable uiPrefs value on the UI
// thread so background JSON marshaling never races with live UI maps/slices.
func (a *AppUI) buildUIPrefsSnapshot() uiPrefs {
	var appearance, paletteID, bgKind, bgPreset, bgImage, chatWidth, diffScheme string
	var glassEnabled bool
	var glassOp, bgOp, bgBlur float32
	if a.ThemeMgr != nil {
		appearance = a.ThemeMgr.Appearance
		paletteID = a.ThemeMgr.PaletteID
		glassEnabled = a.ThemeMgr.GlassEnabled
		glassOp = a.ThemeMgr.EffectiveGlassOpacity()
		bgKind = a.ThemeMgr.BackgroundKind
		bgPreset = a.ThemeMgr.BackgroundPreset
		bgImage = a.ThemeMgr.BackgroundImage
		bgOp = a.ThemeMgr.EffectiveBackgroundOpacity()
		bgBlur = a.ThemeMgr.EffectiveBackgroundBlur()
		chatWidth = a.ThemeMgr.ChatWidth
		diffScheme = a.ThemeMgr.DiffScheme
	}
	rdTab := a.RightDrawerTab
	activeSessID := ""
	activeModel := a.SelectedAgentModel
	activeAgentID := a.SelectedHarnessID
	if a.Agent != nil {
		a.Agent.Lock()
		activeSessID = a.Agent.ActiveSessionID
		if a.Agent.ActiveModel != "" {
			activeModel = a.Agent.ActiveModel
		}
		if a.Agent.ActiveAgentID != "" {
			activeAgentID = a.Agent.ActiveAgentID
		}
		a.Agent.Unlock()
	}
	showPet := a.ShowPet
	var petID string
	var petSize, petRight, petBottom *float32
	if a.Pet != nil {
		if a.Pet.Pack != nil {
			petID = a.Pet.Pack.ID
		}
		sz, r, b := a.Pet.DisplaySize, a.Pet.OffsetRight, a.Pet.OffsetBottom
		petSize, petRight, petBottom = &sz, &r, &b
	}
	enableSnapshots := false
	if a.Settings != nil {
		enableSnapshots = a.Settings.EnableSnapshots
	}
	var drawerTabs []DrawerTabInstance
	if len(a.DrawerTabs) > 0 {
		drawerTabs = make([]DrawerTabInstance, len(a.DrawerTabs))
		copy(drawerTabs, a.DrawerTabs)
	}
	var projectIcons map[string]ProjectIconConfig
	if len(a.ProjectIcons) > 0 {
		projectIcons = make(map[string]ProjectIconConfig, len(a.ProjectIcons))
		for k, v := range a.ProjectIcons {
			projectIcons[k] = v
		}
	}
	var customProjects []CustomProject
	if len(a.CustomProjects) > 0 {
		customProjects = make([]CustomProject, len(a.CustomProjects))
		copy(customProjects, a.CustomProjects)
	}
	return uiPrefs{
		Appearance:           appearance,
		PaletteID:            paletteID,
		GlassEnabled:         glassEnabled,
		GlassOpacity:         &glassOp,
		BackgroundKind:       bgKind,
		BackgroundPreset:     bgPreset,
		BackgroundImage:      bgImage,
		BackgroundOpacity:    &bgOp,
		BackgroundBlur:       bgBlur,
		ChatWidth:            chatWidth,
		DiffScheme:           diffScheme,
		ShowLeftSidebar:      a.ShowLeftSidebar,
		ShowRightDrawer:      a.ShowRightDrawer,
		ShowBottomTerminal:   a.ShowBottomTerminal,
		EnableSnapshots:      enableSnapshots,
		LeftSidebarWidth:     a.LeftSidebarWidth,
		RightDrawerWidth:     a.RightDrawerWidth,
		BottomTerminalHeight: a.BottomTerminalHeight,
		FollowAgent:          a.FollowAgent,
		LeftSidebarView:      a.LeftSidebarView,
		SidebarListView:      a.SidebarListView,
		ProjectFilter:        a.ProjectFilter,
		TaskSortBy:           a.TaskSortBy,
		ProjectOrder:         cloneStringSlice(a.ProjectOrder),
		RailPinnedProjects:   cloneStringSlice(a.RailPinnedProjects),
		RailHiddenProjects:   cloneStringSlice(a.RailHiddenProjects),
		ProjectIcons:         projectIcons,
		CustomProjects:       customProjects,
		RightDrawerTab:       &rdTab,
		DrawerTabs:           drawerTabs,
		DrawerActiveIdx:      a.drawerActiveIdx,
		SideFileTabs:         cloneStringSlice(a.SideFileTabs),
		ActiveSideFile:       a.ActiveSideFile,
		SideFileDiffMode:     cloneBoolMap(a.SideFileDiffMode),
		AgentOpenTabs:        cloneStringSlice(a.AgentOpenTabs),
		ActiveSessionID:      activeSessID,
		AgentSplitSessionID:  a.AgentSplitSessionID,
		AgentSplitWidth:      a.AgentSplitWidth,
		ActiveModel:          activeModel,
		ActiveAgentID:        activeAgentID,
		ShowPet:              &showPet,
		PetID:                petID,
		PetSize:              petSize,
		PetOffsetRight:       petRight,
		PetOffsetBottom:      petBottom,
	}
}

func (a *AppUI) capturePendingPrefsSnapshot() {
	snap := a.buildUIPrefsSnapshot()
	a.prefsSnapMu.Lock()
	a.pendingPrefsSnap = &snap
	a.prefsSnapMu.Unlock()
}

func (a *AppUI) savePendingPrefsSnapshot() {
	a.prefsSnapMu.Lock()
	snap := a.pendingPrefsSnap
	a.pendingPrefsSnap = nil
	a.prefsSnapMu.Unlock()
	if snap == nil {
		return
	}
	a.writeUIPrefsValue(*snap)
}

func (a *AppUI) writeUIPrefsValue(p uiPrefs) {
	path := a.prefsPath()
	if path == "" {
		return
	}
	a.prefsSaveMu.Lock()
	defer a.prefsSaveMu.Unlock()
	data, err := json.MarshalIndent(p, "", "  ")
	if err != nil {
		return
	}
	_ = fsutil.WriteFileAtomic(path, data, 0o644)
}

// SaveUIPrefs snapshots the current preferences and writes them atomically to disk.
func (a *AppUI) SaveUIPrefs() {
	a.writeUIPrefsValue(a.buildUIPrefsSnapshot())
}

var _ = theme.ThemePaletteDefault

// prefsSnapshot renders a compact signature of the persisted fields so the
// periodic saver can detect changes without writing every second.
func (a *AppUI) prefsSnapshot() string {
	f := func(b bool) string {
		if b {
			return "1"
		}
		return "0"
	}
	f32 := func(v float32) string { return fmt.Sprintf("%.0f", v) }
	var petID string
	var petSz, petR, petB float32
	if a.Pet != nil {
		if a.Pet.Pack != nil {
			petID = a.Pet.Pack.ID
		}
		petSz, petR, petB = a.Pet.DisplaySize, a.Pet.OffsetRight, a.Pet.OffsetBottom
	}
	return prefsSnap{
		a.ThemeMgr.Appearance, a.ThemeMgr.PaletteID, a.ThemeMgr.ChatWidth, a.ThemeMgr.DiffScheme,
		f(a.ThemeMgr.GlassEnabled), fmt.Sprintf("%.2f", a.ThemeMgr.EffectiveGlassOpacity()),
		a.ThemeMgr.BackgroundKind, a.ThemeMgr.BackgroundPreset, a.ThemeMgr.BackgroundImage,
		fmt.Sprintf("%.2f", a.ThemeMgr.EffectiveBackgroundOpacity()), fmt.Sprintf("%.1f", a.ThemeMgr.EffectiveBackgroundBlur()),
		f(a.ShowLeftSidebar), f(a.ShowRightDrawer), f(a.ShowBottomTerminal),
		f32(a.LeftSidebarWidth), f32(a.RightDrawerWidth), f32(a.BottomTerminalHeight),
		f(a.FollowAgent), a.LeftSidebarView, a.SidebarListView, a.ProjectFilter, a.TaskSortBy,
		strings.Join(a.ProjectOrder, ","),
		fmt.Sprintf("%d:%d:%s:%s", len(a.ProjectIcons), len(a.CustomProjects), strings.Join(a.RailPinnedProjects, ","), strings.Join(a.RailHiddenProjects, ",")),
		fmt.Sprintf("%d:%d:%d:%s:%s:%s:%.0f:%s:%s:%s:%s:%.0f:%.0f:%.0f",
			a.RightDrawerTab, len(a.DrawerTabs), a.drawerActiveIdx,
			strings.Join(a.SideFileTabs, ","), a.ActiveSideFile,
			strings.Join(a.AgentOpenTabs, ","), a.AgentSplitWidth,
			a.SelectedAgentModel, a.SelectedHarnessID,
			f(a.ShowPet), petID, petSz, petR, petB),
	}.String()
}

type prefsSnap [25]string

func (p prefsSnap) String() string {
	return strings.Join(p[:], "|")
}
