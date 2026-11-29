package ui

import (
	"context"
	"fmt"
	"net/http"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"time"

	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/quota"
	"github.com/hasdev/forge-ade/core/remote"
)

// remoteUITimeout bounds how long a remote RPC waits for the UI thread.
const remoteUITimeout = 10 * time.Second

// installRemoteSessionHooks plugs the desktop sidebar's AgentState into the
// engine's remote server so the mobile PWA sees the same sessions, grouped by
// the same projects (including "General"), and can chat with them.
func (a *AppUI) installRemoteSessionHooks() {
	if a == nil || a.Engine == nil || a.Agent == nil {
		return
	}
	a.Engine.SetRemoteSessionHooks(engine.RemoteSessionHooks{
		ListSessions:       a.remoteListSessions,
		ListProjects:       a.remoteListProjects,
		GetSessionHistory:  a.remoteSessionHistory,
		CreateSession:      a.remoteCreateSession,
		DeleteSession:      a.remoteDeleteSession,
		SendPrompt:         a.remoteSendPrompt,
		StopTurn:           a.remoteStopTurn,
		RespondApproval:    a.remoteRespondApproval,
		RespondQuestion:    a.remoteRespondQuestion,
		ListModels:         a.remoteListModels,
		SetSessionModel:    a.remoteSetSessionModel,
		ListAgents:         a.remoteListAgents,
		SetSessionAgent:    a.remoteSetSessionAgent,
		GetTheme:           a.remoteGetTheme,
		GetBackgroundImage: a.remoteGetBackgroundImage,
	})
}

// onUIWait runs fn on the UI thread and waits for it (UI-owned state must not
// be read or mutated from RPC goroutines).
func (a *AppUI) onUIWait(ctx context.Context, fn func() error) error {
	done := make(chan error, 1)
	a.runOnUI(func() {
		defer func() {
			if r := recover(); r != nil {
				done <- fmt.Errorf("panic: %v", r)
			}
		}()
		done <- fn()
	})
	select {
	case err := <-done:
		a.invalidateUI()
		return err
	case <-ctx.Done():
		return ctx.Err()
	case <-time.After(remoteUITimeout):
		return fmt.Errorf("timed out waiting for desktop UI")
	}
}

func remoteProjectOf(workspacePath string) string {
	if strings.TrimSpace(workspacePath) == "" {
		return "General"
	}
	return resolveProjectName(workspacePath)
}

func remoteSessionTitle(s *agent.AgentSession) string {
	if t := strings.TrimSpace(s.Title); t != "" {
		return t
	}
	for _, m := range s.Messages {
		if m != nil && m.Role == "user" {
			if t := strings.Join(strings.Fields(m.Text), " "); t != "" {
				if len(t) > 48 {
					t = t[:45] + "..."
				}
				return t
			}
		}
	}
	id := s.ID
	if len(id) > 8 {
		id = id[:8]
	}
	return "Chat " + id
}

func (a *AppUI) resolveRemoteBotSession(id string) *agent.AgentSession {
	if a.Agent == nil {
		return nil
	}
	if strings.HasPrefix(id, "bot:") && a.Bots != nil {
		botID := strings.TrimPrefix(id, "bot:")
		for _, b := range a.Bots.List() {
			if b != nil && b.ID == botID {
				return a.Agent.OpenBotHomeSession(a.Bots, b)
			}
		}
		return nil
	}
	return a.Agent.FindSession(id)
}

func remoteSummary(s *agent.AgentSession) remote.AgentSessionSummary {
	proj := remoteProjectOf(s.WorkspacePath)
	if s.BotID != "" {
		proj = "Bots"
	}
	return remote.AgentSessionSummary{
		ID:          s.ID,
		Title:       remoteSessionTitle(s),
		AgentID:     s.AgentID,
		Status:      s.Status,
		Cwd:         s.WorkspacePath,
		Model:       s.Model,
		Source:      "internal",
		UpdatedAt:   s.UpdatedAt.UnixMilli(),
		ProjectName: proj,
		BotID:       s.BotID,
	}
}

func (a *AppUI) remoteListSessions(ctx context.Context) ([]remote.AgentSessionSummary, error) {
	out := []remote.AgentSessionSummary{}
	err := a.onUIWait(ctx, func() error {
		seenBots := make(map[string]bool)
		botNames := make(map[string]string)
		botByHome := make(map[string]*agent.BotProfile)
		if a.Bots != nil {
			for _, b := range a.Bots.List() {
				if b != nil {
					botNames[b.ID] = b.Name
					if b.HomeSessionID != "" {
						botByHome[b.HomeSessionID] = b
					}
				}
			}
		}
		for _, s := range a.Agent.AllSessions() {
			if s == nil || s.Archived {
				continue
			}
			sum := remoteSummary(s)
			if sum.BotID == "" {
				if b := botByHome[s.ID]; b != nil {
					sum.BotID = b.ID
					sum.ProjectName = "Bots"
				}
			}
			if sum.BotID != "" {
				seenBots[sum.BotID] = true
				sum.BotName = botNames[sum.BotID]
			}
			out = append(out, sum)
		}
		if a.Bots != nil {
			for _, b := range a.Bots.List() {
				if b == nil || seenBots[b.ID] {
					continue
				}
				status := "idle"
				if b.Paused {
					status = "paused"
				}
				title := b.Name
				if b.Role != "" {
					title = b.Name + " · " + b.Role
				}
				out = append(out, remote.AgentSessionSummary{
					ID:          "bot:" + b.ID,
					Title:       title,
					AgentID:     b.AgentID,
					Status:      status,
					Model:       b.Model,
					Source:      "bot",
					ProjectName: "Bots",
					BotID:       b.ID,
					BotName:     b.Name,
				})
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}
	sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
	return out, nil
}

func (a *AppUI) remoteListProjects(ctx context.Context) []string {
	names := []string{"General"}
	_ = a.onUIWait(ctx, func() error {
		names = a.sidebarProjectNames("")
		if a.Bots != nil && len(a.Bots.List()) > 0 {
			names = append([]string{"Bots"}, names...)
		}
		return nil
	})
	return names
}

func remoteMessages(s *agent.AgentSession) []remote.AgentMessageSummary {
	out := make([]remote.AgentMessageSummary, 0, len(s.Messages))
	for _, m := range s.Messages {
		if m == nil || (m.Role != "user" && m.Role != "assistant") {
			continue
		}
		var calls []remote.ToolCallSummary
		for _, t := range m.Tools {
			if t == nil {
				continue
			}
			cmd := strings.Join(strings.Fields(t.Command), " ")
			if len(cmd) > 120 {
				cmd = cmd[:117] + "..."
			}
			calls = append(calls, remote.ToolCallSummary{ID: t.ID, Name: t.ToolName, Status: t.Status, Summary: cmd})
		}
		if m.Text == "" && m.Thinking == "" && len(calls) == 0 {
			continue
		}
		out = append(out, remote.AgentMessageSummary{
			ID:        s.ID + "-" + strconv.Itoa(m.ID),
			Role:      m.Role,
			Content:   m.Text,
			Thinking:  m.Thinking,
			ToolCalls: calls,
			Timestamp: m.Timestamp.UnixMilli(),
		})
	}
	return out
}

func (a *AppUI) remoteSessionHistory(ctx context.Context, id string) ([]remote.AgentMessageSummary, error) {
	var out []remote.AgentMessageSummary
	err := a.onUIWait(ctx, func() error {
		s := a.resolveRemoteBotSession(id)
		if s == nil {
			return engine.ErrRemoteSessionNotFound
		}
		out = remoteMessages(s)
		return nil
	})
	return out, err
}

// remoteProjectPath resolves a project name to a workspace folder via the
// sidebar's open/recent workspaces and existing sessions.
func (a *AppUI) remoteProjectPath(project string) string {
	if project == "" || strings.EqualFold(project, "General") {
		return ""
	}
	if a.Workspace.RootDir != "" && resolveProjectName(a.Workspace.RootDir) == project {
		return a.Workspace.RootDir
	}
	for _, ws := range a.OpenWorkspaces {
		if ws != "" && resolveProjectName(ws) == project {
			return ws
		}
	}
	for _, rp := range a.RecentWorkspaces {
		if resolveProjectName(rp) == project {
			return rp
		}
	}
	for _, s := range a.Agent.AllSessions() {
		if s != nil && s.WorkspacePath != "" && resolveProjectName(s.WorkspacePath) == project {
			return s.WorkspacePath
		}
	}
	return ""
}

func (a *AppUI) applySessionAgent(s *agent.AgentSession, agentID string) {
	aid := strings.TrimSpace(agentID)
	if aid == "" {
		if s.AgentID == "" {
			s.AgentID = "agent-internal"
			s.AgentType = "internal"
		}
		return
	}
	if strings.EqualFold(aid, "internal") || strings.EqualFold(aid, "agent-internal") {
		s.AgentID = "agent-internal"
		s.AgentType = "internal"
		return
	}
	normID := aid
	if a.Agent != nil && a.Agent.ACPMgr != nil {
		if def := a.Agent.ACPMgr.FindAgent(aid); def != nil {
			normID = def.ID
		}
	}
	s.AgentID = normID
	s.AgentType = "acp"
	if a.Agent != nil {
		if m := a.Agent.ResolveModelForAgent(normID, s.Model); m != "" {
			s.Model = m
		}
	}
}

func (a *AppUI) remoteCreateSession(ctx context.Context, opts remote.CreateSessionOpts) (remote.AgentSessionSummary, error) {
	var sum remote.AgentSessionSummary
	err := a.onUIWait(ctx, func() error {
		title := strings.TrimSpace(opts.Title)
		s := a.Agent.NewSession(title)
		if s == nil {
			return fmt.Errorf("could not create session")
		}
		switch {
		case strings.TrimSpace(opts.Cwd) != "":
			s.WorkspacePath = strings.TrimSpace(opts.Cwd)
		case strings.EqualFold(strings.TrimSpace(opts.ProjectName), "General"):
			s.WorkspacePath = ""
		case strings.TrimSpace(opts.ProjectName) != "":
			if p := a.remoteProjectPath(strings.TrimSpace(opts.ProjectName)); p != "" {
				s.WorkspacePath = p
			}
		}
		a.applySessionAgent(s, opts.AgentID)
		if strings.TrimSpace(opts.AgentID) != "" && s.ID == a.Agent.ActiveSessionID {
			a.Agent.ActiveAgentID = s.AgentID
			a.Agent.ActiveAgentType = s.AgentType
			a.SelectedAgentID = s.AgentID
			a.SelectedHarnessID = s.AgentID
		}
		if m := strings.TrimSpace(opts.Model); m != "" {
			s.Model = m
		}
		sum = remoteSummary(s)
		return nil
	})
	return sum, err
}

func (a *AppUI) remoteDeleteSession(ctx context.Context, id string) error {
	return a.onUIWait(ctx, func() error {
		if a.Agent.FindSession(id) == nil {
			return engine.ErrRemoteSessionNotFound
		}
		a.Agent.DeleteSession(id)
		return nil
	})
}

func (a *AppUI) remoteSendPrompt(ctx context.Context, id, prompt string) error {
	prompt = strings.TrimSpace(prompt)
	if prompt == "" {
		return fmt.Errorf("prompt is empty")
	}
	return a.onUIWait(ctx, func() error {
		s := a.resolveRemoteBotSession(id)
		if s == nil {
			return engine.ErrRemoteSessionNotFound
		}
		// Same path as typing into the desktop composer: activate the session
		// then submit (queues as a steer message if a turn is running).
		a.selectAgentSession(s)
		a.Agent.InputText = prompt
		a.Agent.SubmitMessage()
		return nil
	})
}

func (a *AppUI) remoteStopTurn(ctx context.Context, id string) error {
	return a.onUIWait(ctx, func() error {
		s := a.resolveRemoteBotSession(id)
		if s == nil {
			return engine.ErrRemoteSessionNotFound
		}
		if a.Agent.IsInternalSession(s.ID) {
			a.Agent.StopInternalTurn(s.ID)
			return nil
		}
		a.selectAgentSession(s)
		a.Agent.CancelStreaming()
		return nil
	})
}

func (a *AppUI) remoteRespondApproval(ctx context.Context, id, requestID string, allow bool, optionID string) error {
	return a.onUIWait(ctx, func() error {
		s := a.resolveRemoteBotSession(id)
		if s == nil {
			return engine.ErrRemoteSessionNotFound
		}
		if !a.Agent.IsInternalSession(s.ID) && optionID != "" && a.ACPMgr != nil {
			return a.ACPMgr.RespondPermissionOption(s.ID, requestID, optionID)
		}
		always := allow && (optionID == "allow_always" || optionID == "always")
		return a.respondApproval(s.ID, requestID, allow, always)
	})
}

func (a *AppUI) remoteRespondQuestion(ctx context.Context, id string, answers map[string]any) error {
	return a.onUIWait(ctx, func() error {
		s := a.resolveRemoteBotSession(id)
		if s == nil {
			return engine.ErrRemoteSessionNotFound
		}
		return a.Agent.RespondInternalAsk(s.ID, answers)
	})
}

func (a *AppUI) remoteListModels(ctx context.Context, sessionID, agentID string) ([]remote.ModelSummary, error) {
	var out []remote.ModelSummary
	err := a.onUIWait(ctx, func() error {
		var sess *agent.AgentSession
		if sessionID != "" && a.Agent != nil {
			sess = a.Agent.FindSession(sessionID)
		}

		targetAgent := strings.TrimSpace(agentID)
		if targetAgent == "" && sess != nil {
			targetAgent = strings.TrimSpace(sess.AgentID)
		}
		if targetAgent == "" && a.Agent != nil {
			targetAgent = strings.TrimSpace(a.Agent.ActiveAgentID)
		}

		currentModel := ""
		if sess != nil {
			currentModel = strings.TrimSpace(sess.Model)
		}

		isInternal := targetAgent == "" || targetAgent == "agent-internal" || strings.EqualFold(targetAgent, "internal")
		if isInternal {
			if currentModel == "" {
				if a.Engine != nil && a.Engine.LLMClient != nil {
					currentModel = strings.TrimSpace(a.Engine.LLMClient.GetConfig().Model)
				}
				if currentModel == "" && a.Settings != nil {
					currentModel = strings.TrimSpace(a.Settings.Model)
				}
				if currentModel == "" && a.Agent != nil {
					currentModel = strings.TrimSpace(a.Agent.ActiveModel)
				}
			}

			seen := make(map[string]bool)
			addInternal := func(provID, provName, modelID string) {
				modelID = strings.TrimSpace(modelID)
				if modelID == "" {
					return
				}
				key := provID + "::" + modelID
				if provID == "" {
					key = provName + "::" + modelID
				}
				if seen[key] {
					return
				}
				seen[key] = true
				out = append(out, remote.ModelSummary{
					ID:       modelID,
					Name:     modelID,
					Provider: provName,
					AgentID:  "agent-internal",
					Active:   modelID == currentModel,
				})
			}

			if a.Settings != nil {
				profiles := a.Settings.GetProfiles()
				for _, prof := range profiles {
					if !prof.Enabled && len(profiles) > 1 {
						continue
					}
					provName := prof.Name
					if provName == "" {
						provName = prof.ID
					}
					for _, mName := range prof.SelectedModels {
						addInternal(prof.ID, provName, mName)
					}
					for _, mName := range prof.AvailableModels {
						addInternal(prof.ID, provName, mName)
					}
				}
			}

			if a.Engine != nil && a.Engine.LLMClient != nil {
				profiles := a.Engine.LLMClient.GetProviderProfiles()
				for _, prof := range profiles {
					if !prof.Enabled && len(profiles) > 1 {
						continue
					}
					provName := prof.Name
					if provName == "" {
						provName = prof.ID
					}
					for _, mName := range prof.SelectedModels {
						addInternal(prof.ID, provName, mName)
					}
					for _, mName := range prof.AvailableModels {
						addInternal(prof.ID, provName, mName)
					}
				}
			}

			if a.Settings != nil && a.Settings.Model != "" {
				provName := a.Settings.Provider
				if provName == "" {
					provName = "Configured"
				}
				provID := a.Settings.SelectedProviderID
				if provID == "" {
					provID = a.Settings.Provider
				}
				addInternal(provID, provName, a.Settings.Model)
			}

			if a.Engine != nil && a.Engine.LLMClient != nil {
				cfg := a.Engine.LLMClient.GetConfig()
				if cfg.Model != "" {
					addInternal(cfg.ProviderID, cfg.ProviderID, cfg.Model)
				}
			}

			if a.Agent != nil {
				for _, m := range a.Agent.AvailableModels {
					addInternal("custom", "custom", m)
				}
			}

			for _, m := range defaultInternalModels {
				addInternal(m.ProviderID, m.Provider, m.ID)
			}
			return nil
		}

		acpMgr := a.ACPMgr
		if acpMgr == nil && a.Agent != nil {
			acpMgr = a.Agent.ACPMgr
		}
		if acpMgr != nil {
			for _, ag := range acpMgr.Agents {
				if ag.ID != targetAgent {
					continue
				}
				models := ag.SupportedModels
				if ag.ID == "agent-agy" {
					a.ensureAgyModelsFetchedAsync()
					if a.Settings != nil {
						if acctMgr := a.Settings.AntigravityAccountMgr(); acctMgr != nil {
							if activeAcc := acctMgr.ActiveAccount(); activeAcc != nil {
								if len(activeAcc.AvailableModels) > len(models) {
									models = activeAcc.AvailableModels
								} else if activeAcc.SupportsArgon() && len(quota.DefaultArgonModels()) > len(models) {
									models = quota.DefaultArgonModels()
								}
							}
						}
					}
				}
				for _, sm := range models {
					out = append(out, remote.ModelSummary{
						ID:       sm,
						Name:     sm,
						Provider: ag.Name,
						AgentID:  ag.ID,
						Active:   sm == currentModel,
					})
				}
				if len(models) == 0 && ag.Model != "" {
					out = append(out, remote.ModelSummary{
						ID:       ag.Model,
						Name:     ag.Model,
						Provider: ag.Name,
						AgentID:  ag.ID,
						Active:   ag.Model == currentModel,
					})
				}
				break
			}
		}
		return nil
	})
	return out, err
}

func (a *AppUI) remoteSetSessionModel(ctx context.Context, id, model string) error {
	return a.onUIWait(ctx, func() error {
		s := a.Agent.FindSession(id)
		if s == nil {
			return engine.ErrRemoteSessionNotFound
		}
		old := s.Model
		s.Model = strings.TrimSpace(model)
		a.Agent.RecordModelChange(id, old, s.Model)
		return nil
	})
}

func (a *AppUI) remoteListAgents(ctx context.Context) ([]remote.AgentSummary, string, error) {
	var out []remote.AgentSummary
	var active string
	err := a.onUIWait(ctx, func() error {
		hasInternal := false
		if a.Agent != nil && a.Agent.ACPMgr != nil {
			for _, def := range a.Agent.ACPMgr.Agents {
				kind := "acp"
				if def.Type == "internal" || def.ID == "agent-internal" {
					kind = "internal"
					hasInternal = true
				}
				out = append(out, remote.AgentSummary{
					ID:        def.ID,
					Name:      def.Name,
					Kind:      kind,
					Available: def.Available,
				})
			}
		}
		if !hasInternal {
			out = append([]remote.AgentSummary{{
				ID:        "agent-internal",
				Name:      "ForgeADE Internal",
				Kind:      "internal",
				Available: true,
			}}, out...)
		}
		if a.Agent != nil {
			active = a.Agent.ActiveAgentID
		}
		if active == "" {
			active = "agent-internal"
		}
		return nil
	})
	return out, active, err
}

func (a *AppUI) remoteSetSessionAgent(ctx context.Context, id, agentID string) error {
	return a.onUIWait(ctx, func() error {
		s := a.Agent.FindSession(id)
		if s == nil {
			return engine.ErrRemoteSessionNotFound
		}
		a.applySessionAgent(s, agentID)
		if s.ID == a.Agent.ActiveSessionID {
			a.Agent.ActiveAgentID = s.AgentID
			a.Agent.ActiveAgentType = s.AgentType
			a.SelectedAgentID = s.AgentID
			a.SelectedHarnessID = s.AgentID
			if s.Model != "" {
				a.Agent.ActiveModel = s.Model
				a.SelectedAgentModel = s.Model
			}
		}
		a.Agent.SaveSessionToDisk(s)
		return nil
	})
}

func mimeTypeForImage(path string, data []byte) string {
	switch strings.ToLower(filepath.Ext(path)) {
	case ".png":
		return "image/png"
	case ".jpg", ".jpeg":
		return "image/jpeg"
	case ".webp":
		return "image/webp"
	case ".gif":
		return "image/gif"
	case ".svg":
		return "image/svg+xml"
	default:
		return http.DetectContentType(data)
	}
}

func (a *AppUI) remoteGetTheme(ctx context.Context) (remote.ThemeSummary, error) {
	var out remote.ThemeSummary
	err := a.onUIWait(ctx, func() error {
		if a.ThemeMgr == nil {
			return fmt.Errorf("theme manager unavailable")
		}
		tm := a.ThemeMgr
		tc := tm.Colors()
		appearance := tm.Appearance
		if appearance == "" {
			if tm.IsDark() {
				appearance = "dark"
			} else {
				appearance = "light"
			}
		}

		colors := map[string]string{
			"bg":             colorToCSS(tc.Canvas),
			"surface":        colorToCSS(tc.Surface),
			"surfaceRaised":  colorToCSS(tc.SurfaceRaised),
			"surfaceOverlay": colorToCSS(tc.SurfaceOverlay),
			"border":         colorToCSS(tc.Border),
			"text":           colorToCSS(tc.Text),
			"textMuted":      colorToCSS(tc.TextMuted),
			"accent":         colorToCSS(tc.Accent),
			"success":        colorToCSS(tc.Success),
			"warning":        colorToCSS(tc.Warning),
			"error":          colorToCSS(tc.Error),
		}

		if tm.BackgroundKind == theme.BackgroundKindPreset {
			if preset, ok := theme.LookupBackgroundPreset(tm.BackgroundPreset); ok {
				if tm.IsDark() {
					colors["glowA"] = colorToCSS(preset.DarkGlowA)
					colors["glowB"] = colorToCSS(preset.DarkGlowB)
				} else {
					colors["glowA"] = colorToCSS(preset.LightGlowA)
					colors["glowB"] = colorToCSS(preset.LightGlowB)
				}
			}
		}

		out = remote.ThemeSummary{
			Appearance:         appearance,
			PaletteID:          tm.PaletteID,
			GlassEnabled:       tm.IsGlassActive(),
			GlassOpacity:       tm.EffectiveGlassOpacity(),
			BackgroundKind:     tm.BackgroundKind,
			BackgroundPreset:   tm.BackgroundPreset,
			BackgroundOpacity:  tm.EffectiveBackgroundOpacity(),
			BackgroundBlur:     tm.EffectiveBackgroundBlur(),
			HasBackgroundImage: tm.BackgroundKind == theme.BackgroundKindImage && strings.TrimSpace(tm.BackgroundImage) != "",
			Colors:             colors,
		}
		return nil
	})
	return out, err
}

func (a *AppUI) remoteGetBackgroundImage(ctx context.Context) ([]byte, string, error) {
	var kind, imgPath string
	err := a.onUIWait(ctx, func() error {
		if a.ThemeMgr == nil {
			return nil
		}
		kind = a.ThemeMgr.BackgroundKind
		imgPath = strings.TrimSpace(a.ThemeMgr.BackgroundImage)
		return nil
	})
	if err != nil {
		return nil, "", err
	}
	if kind != theme.BackgroundKindImage || imgPath == "" {
		return nil, "", nil
	}
	data, err := os.ReadFile(imgPath)
	if err != nil {
		return nil, "", err
	}
	return data, mimeTypeForImage(imgPath, data), nil
}
