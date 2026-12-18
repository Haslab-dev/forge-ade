package ui

import (
	"testing"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
)

func TestSettingsCatalogAndSubTabs(t *testing.T) {
	cat := settingsCatalog()
	if len(cat) != 9 {
		t.Fatalf("expected 9 core settings menu items, got %d", len(cat))
	}

	// All active SettingsTab* routes must resolve to a catalog section.
	allTabs := []int{
		settings.SettingsTabGeneral,
		settings.SettingsTabAppearance,
		settings.SettingsTabPets,
		settings.SettingsTabShortcuts,
		settings.SettingsTabModels,
		settings.SettingsTabAgents,
		settings.SettingsTabAccounts,
		settings.SettingsTabAntigravityQuota,
		settings.SettingsTabUsage,
		settings.SettingsTabAutos,
		settings.SettingsTabMCP,
		settings.SettingsTabSkills,
		settings.SettingsTabPlugins,
		settings.SettingsTabCommands,
		settings.SettingsTabHooks,
		settings.SettingsTabMemory,
		settings.SettingsTabIndexing,
		settings.SettingsTabSearch,
		settings.SettingsTabBrowser,
		settings.SettingsTabComputer,
		settings.SettingsTabStudio,
	}
	for _, tab := range allTabs {
		if _, ok := findSettingsSection(tab); !ok {
			t.Errorf("settings tab %d is missing from settingsCatalog()", tab)
		}
	}

	// Rendering Settings on MCP shows the consolidated Extensions breadcrumb and segmented sub-tabs.
	tmpDir := t.TempDir()
	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	app.Settings.IsOpen = true
	app.Settings.ActiveTab = settings.SettingsTabMCP
	app.Mode = ModeSettings

	tw := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})
	for _, want := range []string{"Extensions", "Tools & Context", "MCP", "Skills", "Plugins", "Commands", "Hooks"} {
		if _, ok := tw.Find(want); !ok {
			t.Fatalf("expected %q in consolidated Settings UI", want)
		}
	}

	// Unified search matches sub-tabs by keyword (e.g. "pet" -> Coding Pet).
	app.Settings.SearchQuery = "pet"
	twSearch := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})
	if _, ok := twSearch.Find("Coding Pet"); !ok {
		t.Fatal("expected unified search for 'pet' to find 'Coding Pet'")
	}
}

func TestSettingsAdvancedChangedAndShortcuts(t *testing.T) {
	tmpDir := t.TempDir()
	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	app.Settings.IsOpen = true
	app.Settings.ActiveTab = settings.SettingsTabGeneral
	app.Mode = ModeSettings

	// Default General state hides Advanced section and changed footer.
	app.Settings.AutoSave = true
	app.Settings.EnableSnapshots = false
	app.SettingsShowAdvanced = false
	tw := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})
	if _, ok := tw.Find("Full-Access Safety Whitelist"); ok {
		t.Fatal("expected Full-Access Safety Whitelist hidden while Advanced is off")
	}
	if _, ok := tw.Find("Reset General"); ok {
		t.Fatal("expected Reset General footer hidden when all General settings are default")
	}

	// Turning on Advanced reveals the section; changing Snapshots shows changed footer.
	app.SettingsShowAdvanced = true
	app.Settings.EnableSnapshots = true
	twAdv := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1280, 800, ui.TesterOptions{Dark: true})
	if _, ok := twAdv.Find("Full-Access Safety Whitelist"); !ok {
		t.Fatal("expected Full-Access Safety Whitelist visible when Advanced is on")
	}
	if _, ok := twAdv.Find("1 changed in General"); !ok {
		t.Fatal("expected changed count footer when EnableSnapshots differs from default")
	}

	// Shortcuts reserved key guard + conflict detection.
	if !isReservedMacShortcut("⌘Q") || !isReservedMacShortcut("cmd+tab") {
		t.Fatal("expected macOS reserved shortcut guard to flag ⌘Q and cmd+tab")
	}
	if isReservedMacShortcut("⌘J") {
		t.Fatal("did not expect ⌘J to be flagged as macOS reserved")
	}
}
