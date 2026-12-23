package ui

import (
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

// StudioSettingsDraft holds transient form values during editing.
type StudioSettingsDraft struct {
	Loaded        bool
	ImageProvider string
	ImageEndpoint string
	ImageAPIKey   string
	ImageModel    string

	VideoProvider string
	VideoEndpoint string
	VideoAPIKey   string
	VideoModel    string

	TTSProvider string
	TTSEndpoint string
	TTSAPIKey   string
	TTSVoiceID  string

	SavedNotice bool
	ShowKeys    bool
}

var studioDraft StudioSettingsDraft

func loadStudioDraft() {
	if studioDraft.Loaded {
		return
	}
	cfg := corestudio.LoadStudioConfig()
	studioDraft = StudioSettingsDraft{
		Loaded:        true,
		ImageProvider: cfg.ImageProvider,
		ImageEndpoint: cfg.ImageEndpoint,
		ImageAPIKey:   cfg.ImageAPIKey,
		ImageModel:    cfg.ImageModel,
		VideoProvider: cfg.VideoProvider,
		VideoEndpoint: cfg.VideoEndpoint,
		VideoAPIKey:   cfg.VideoAPIKey,
		VideoModel:    cfg.VideoModel,
		TTSProvider:   cfg.TTSProvider,
		TTSEndpoint:   cfg.TTSEndpoint,
		TTSAPIKey:     cfg.TTSAPIKey,
		TTSVoiceID:    cfg.TTSVoiceID,
	}
}

// renderSettingsTabStudio renders the configuration screen for Studio Voice (TTS) settings.
// Legacy Image & Video generator sections have been removed per CR-FORGE-STUDIO-2026-03.
func (a *AppUI) renderSettingsTabStudio(c *ui.Context, tc theme.ThemeColors, sm *settings.SettingsManager) {
	settingsSectionHeader(c, tc, "Studio & Voice (TTS)",
		"Configure Voice/TTS credentials for Motion compositions and Studio exports.")

	loadStudioDraft()

	ui.Column(c.Key("settings-studio-pane")).Gap(20).Children(func() {

		// Text-to-Speech (TTS) & Voice Synthesis Card (ElevenLabs / OpenAI / Local)
		renderSettingSectionCard(c, tc, "TEXT-TO-SPEECH (TTS) & VOICE SYNTHESIS", icons.TablerPlayerPlay, func() {
			ui.Column(c).Gap(12).Children(func() {
				ui.Row(c).Gap(12).Children(func() {
					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Text(c, "TTS Provider").FontSize(11).FontWeight(600).TextColor(tc.Text)
						ui.TextInput(c, &studioDraft.TTSProvider).Placeholder("elevenlabs, openai, or local").Grow(1)
					})
					ui.Column(c).Grow(1).Gap(4).Children(func() {
						ui.Text(c, "Default Voice ID").FontSize(11).FontWeight(600).TextColor(tc.Text)
						ui.TextInput(c, &studioDraft.TTSVoiceID).Placeholder("e.g. 21m00Tcm4TlvDq8ikWAM (Rachel)").Grow(1)
					})
				})

				ui.Column(c).Gap(4).Children(func() {
					ui.Row(c).AlignItems(ui.Center).Children(func() {
						ui.Text(c, "ElevenLabs / TTS API Key").FontSize(11).FontWeight(600).TextColor(tc.Text)
						ui.Box(c).Grow(1)
						tog := ui.Row(c.Key("studio-toggle-keys")).Gap(4).AlignItems(ui.Center).Cursor(ui.CursorPointer)
						tog.Children(func() {
							ic := icons.TablerEye
							lbl := "Show key"
							if studioDraft.ShowKeys {
								ic = icons.TablerEyeOff
								lbl = "Hide key"
							}
							ui.Icon(c, ic).Width(11).Height(11).TextColor(tc.IconMuted)
							ui.Text(c, lbl).FontSize(10).TextColor(tc.TextMuted)
						})
						if tog.Clicked() {
							studioDraft.ShowKeys = !studioDraft.ShowKeys
						}
					})
					ttsKey := ui.TextInput(c, &studioDraft.TTSAPIKey).Placeholder("xi-api-key-...").Grow(1)
					if !studioDraft.ShowKeys {
						ttsKey.Password()
					}
				})
			})
		})

		// Save Action Row
		ui.Row(c.Key("studio-settings-actions")).AlignItems(ui.Center).Gap(12).Children(func() {
			saveBtn := ui.Row(c.Key("btn-save-studio-settings")).Height(32).Padding(0, 16).Radius(7).
				Background(tc.Accent).AlignItems(ui.Center).Gap(6).Cursor(ui.CursorPointer)
			saveBtn.Children(func() {
				ui.Icon(c, icons.TablerCheck).Width(13).Height(13).TextColor(tc.AccentForeground)
				ui.Text(c, "Save Studio Settings").FontSize(12).FontWeight(600).TextColor(tc.AccentForeground)
			})
			if saveBtn.Clicked() {
				cfg := corestudio.LoadStudioConfig()
				cfg.TTSProvider = studioDraft.TTSProvider
				cfg.TTSEndpoint = studioDraft.TTSEndpoint
				cfg.TTSAPIKey = studioDraft.TTSAPIKey
				cfg.TTSVoiceID = studioDraft.TTSVoiceID
				_ = corestudio.SaveStudioConfig(cfg)
				studioDraft.SavedNotice = true
				c.AddToast(ui.Toast{Title: "Saved", Description: "Studio settings saved", Type: "success"})
			}

			if studioDraft.SavedNotice {
				ui.Row(c).Padding(4, 10).Radius(5).Background(tc.Success.Alpha(0.15)).Gap(5).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerCircleCheck).Width(12).Height(12).TextColor(tc.Success)
					ui.Text(c, "Studio settings saved").FontSize(11).FontWeight(500).TextColor(tc.Success)
				})
			}
		})
	})
}

func renderSettingSectionCard(c *ui.Context, tc theme.ThemeColors, title string, icon *ui.SVG, content func()) {
	ui.Column(c.Key("card-"+title)).Radius(12).Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).
		Padding(16, 18).Gap(12).Children(func() {
		ui.Row(c).AlignItems(ui.Center).Gap(7).Children(func() {
			ui.Icon(c, icon).Width(14).Height(14).TextColor(tc.Accent)
			ui.Text(c, title).FontSize(11).FontWeight(700).LetterSpacing(0.6).TextColor(tc.Text)
		})
		ui.Box(c).Height(1).FillWidth().Background(tc.Border.Alpha(0.7))
		content()
	})
}
