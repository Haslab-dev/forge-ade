package main

import (
	"context"
	"fmt"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"

	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	nativeui "github.com/hasdev/forge-ade/app/native/pkg/ui"
	"github.com/hasdev/forge-ade/core/quota"
	"github.com/hasdev/forge-ade/core/remote"
)

// installHeadlessAgentHooks wires the native AgentState + BotStore into Engine's
// RemoteSessionHooks so daemon/headless mode shares the exact same session list,
// message history, Bots, ACP harnesses, and project grouping as the Desktop GUI.
func installHeadlessAgentHooks(eng *engine.Engine, workspace string) {
	if eng == nil {
		return
	}
	as := agent.NewAgentState(eng, workspace, func() {})
	acpMgr := agent.NewACPManagerLazy(eng, nil)
	as.ACPMgr = acpMgr
	acpMgr.OnTokenChunk = func(sessionID, text string) {
		as.HandleTokenChunk(as.MapInternalSession(sessionID), text)
	}
	acpMgr.OnThoughtChunk = func(sessionID, text string) {
		as.HandleThoughtChunk(as.MapInternalSession(sessionID), text)
	}
	acpMgr.OnToolEvent = func(ev agent.ToolEvent) {
		ev.SessionID = as.MapInternalSession(ev.SessionID)
		as.HandleToolEvent(ev)
	}
	acpMgr.OnTurnStart = func(sessionID, prompt string) {
		as.HandleTurnStart(as.MapInternalSession(sessionID), prompt)
	}
	acpMgr.OnAsk = func(req *agent.PermissionRequest) {
		req.SessionID = as.MapInternalSession(req.SessionID)
		as.HandleAsk(req)
	}
	acpMgr.OnQuestions = func(sessionID string, questions []agent.AgentQuestion) {
		nativeID := as.MapInternalSession(sessionID)
		if nativeID == "" {
			nativeID = as.ActiveSessionID
		}
		if nativeID != "" {
			as.HandleQuestions(nativeID, questions)
		}
	}
	acpMgr.OnUsage = func(sessionID string, u agent.UsageInfo) {
		as.HandleUsage(as.MapInternalSession(sessionID), u)
	}
	acpMgr.OnCommands = func(sessionID string, commands []string) {
		as.HandleCommands(as.MapInternalSession(sessionID), commands)
	}
	acpMgr.OnTurnDone = func(sessionID string, info agent.TurnEndInfo) {
		nativeID := as.MapInternalSession(sessionID)
		if next := as.HandleTurnDone(nativeID, info); next != "" {
			go as.TriggerTurnForSession(nativeID, next)
		}
	}
	bots := agent.NewBotStore(eng.DataDir)
	var mu sync.Mutex

	resolveProject := func(wsPath string) string {
		wsPath = strings.TrimSpace(wsPath)
		if wsPath == "" {
			return "General"
		}
		clean := filepath.Clean(wsPath)
		base := filepath.Base(clean)
		if base == "" || base == "." || base == string(filepath.Separator) || strings.EqualFold(base, "General") {
			return "General"
		}
		return base
	}

	sessionTitle := func(s *agent.AgentSession) string {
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

	toSummary := func(s *agent.AgentSession, botNames map[string]string) remote.AgentSessionSummary {
		proj := resolveProject(s.WorkspacePath)
		if s.BotID != "" {
			proj = "Bots"
		}
		status := s.Status
		if status == "" {
			status = "idle"
		}
		return remote.AgentSessionSummary{
			ID:          s.ID,
			Title:       sessionTitle(s),
			AgentID:     s.AgentID,
			Status:      status,
			Cwd:         s.WorkspacePath,
			Model:       s.Model,
			Source:      "internal",
			UpdatedAt:   s.UpdatedAt.UnixMilli(),
			ProjectName: proj,
			BotID:       s.BotID,
			BotName:     botNames[s.BotID],
		}
	}

	resolveSession := func(id string) *agent.AgentSession {
		if strings.HasPrefix(id, "bot:") && bots != nil {
			botID := strings.TrimPrefix(id, "bot:")
			for _, b := range bots.List() {
				if b != nil && b.ID == botID {
					return as.OpenBotHomeSession(bots, b)
				}
			}
			return nil
		}
		return as.FindSession(id)
	}

	projectPathForName := func(project string) string {
		if project == "" || strings.EqualFold(project, "General") {
			return ""
		}
		if workspace != "" && resolveProject(workspace) == project {
			return workspace
		}
		for _, s := range as.AllSessions() {
			if s != nil && s.WorkspacePath != "" && resolveProject(s.WorkspacePath) == project {
				return s.WorkspacePath
			}
		}
		return ""
	}

	applyAgent := func(s *agent.AgentSession, agentID string) {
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
		if as.ACPMgr != nil {
			if def := as.ACPMgr.FindAgent(aid); def != nil {
				normID = def.ID
			}
		}
		s.AgentID = normID
		s.AgentType = "acp"
		if m := as.ResolveModelForAgent(normID, s.Model); m != "" {
			s.Model = m
		}
	}

	eng.SetRemoteSessionHooks(engine.RemoteSessionHooks{
		ListSessions: func(_ context.Context) ([]remote.AgentSessionSummary, error) {
			mu.Lock()
			defer mu.Unlock()
			botNames := map[string]string{}
			seenBots := map[string]bool{}
			if bots != nil {
				for _, b := range bots.List() {
					if b != nil {
						botNames[b.ID] = b.Name
					}
				}
			}
			var out []remote.AgentSessionSummary
			for _, s := range as.AllSessions() {
				if s == nil || s.Archived {
					continue
				}
				if s.BotID != "" {
					seenBots[s.BotID] = true
				}
				out = append(out, toSummary(s, botNames))
			}
			if bots != nil {
				for _, b := range bots.List() {
					if b == nil || seenBots[b.ID] {
						continue
					}
					status := "idle"
					if b.Paused {
						status = "paused"
					}
					out = append(out, remote.AgentSessionSummary{
						ID:          "bot:" + b.ID,
						Title:       b.Name,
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
			sort.SliceStable(out, func(i, j int) bool { return out[i].UpdatedAt > out[j].UpdatedAt })
			return out, nil
		},

		ListProjects: func(_ context.Context) []string {
			mu.Lock()
			defer mu.Unlock()
			seen := map[string]bool{"General": true}
			names := []string{"General"}
			if bots != nil && len(bots.List()) > 0 {
				seen["Bots"] = true
				names = append([]string{"Bots"}, names...)
			}
			if workspace != "" {
				p := resolveProject(workspace)
				if !seen[p] {
					seen[p] = true
					names = append(names, p)
				}
			}
			for _, s := range as.AllSessions() {
				if s == nil || s.Archived {
					continue
				}
				p := resolveProject(s.WorkspacePath)
				if !seen[p] {
					seen[p] = true
					names = append(names, p)
				}
			}
			return names
		},

		GetSessionHistory: func(_ context.Context, id string) ([]remote.AgentMessageSummary, error) {
			mu.Lock()
			defer mu.Unlock()
			s := resolveSession(id)
			if s == nil {
				return nil, engine.ErrRemoteSessionNotFound
			}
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
			return out, nil
		},

		CreateSession: func(_ context.Context, opts remote.CreateSessionOpts) (remote.AgentSessionSummary, error) {
			mu.Lock()
			defer mu.Unlock()
			s := as.NewSession(strings.TrimSpace(opts.Title))
			if s == nil {
				return remote.AgentSessionSummary{}, fmt.Errorf("could not create session")
			}
			switch {
			case strings.TrimSpace(opts.Cwd) != "":
				s.WorkspacePath = strings.TrimSpace(opts.Cwd)
			case strings.EqualFold(strings.TrimSpace(opts.ProjectName), "General"):
				s.WorkspacePath = ""
			case strings.TrimSpace(opts.ProjectName) != "":
				if p := projectPathForName(strings.TrimSpace(opts.ProjectName)); p != "" {
					s.WorkspacePath = p
				}
			}
			applyAgent(s, opts.AgentID)
			if m := strings.TrimSpace(opts.Model); m != "" {
				s.Model = m
			}
			return toSummary(s, map[string]string{}), nil
		},

		DeleteSession: func(_ context.Context, id string) error {
			mu.Lock()
			defer mu.Unlock()
			if as.FindSession(id) == nil {
				return engine.ErrRemoteSessionNotFound
			}
			as.DeleteSession(id)
			return nil
		},

		SendPrompt: func(_ context.Context, id, prompt string) error {
			mu.Lock()
			defer mu.Unlock()
			prompt = strings.TrimSpace(prompt)
			if prompt == "" {
				return fmt.Errorf("prompt is empty")
			}
			s := resolveSession(id)
			if s == nil {
				return engine.ErrRemoteSessionNotFound
			}
			as.ActiveSessionID = s.ID
			as.InputText = prompt
			as.SubmitMessage()
			return nil
		},

		StopTurn: func(_ context.Context, id string) error {
			mu.Lock()
			defer mu.Unlock()
			s := resolveSession(id)
			if s == nil {
				return engine.ErrRemoteSessionNotFound
			}
			if as.IsInternalSession(s.ID) {
				as.StopInternalTurn(s.ID)
				return nil
			}
			as.ActiveSessionID = s.ID
			as.CancelStreaming()
			return nil
		},

		RespondApproval: func(_ context.Context, id, requestID string, allow bool, optionID string) error {
			mu.Lock()
			defer mu.Unlock()
			s := resolveSession(id)
			if s == nil {
				return engine.ErrRemoteSessionNotFound
			}
			if !as.IsInternalSession(s.ID) && optionID != "" && eng.ACPMgr != nil {
				return eng.ACPMgr.RespondPermissionOption(s.ID, requestID, allow, optionID)
			}
			return nil
		},

		RespondQuestion: func(_ context.Context, id string, answers map[string]any) error {
			mu.Lock()
			defer mu.Unlock()
			s := resolveSession(id)
			if s == nil {
				return engine.ErrRemoteSessionNotFound
			}
			return as.RespondInternalAsk(s.ID, answers)
		},

		ListModels: func(_ context.Context, sessionID, agentID string) ([]remote.ModelSummary, error) {
			mu.Lock()
			defer mu.Unlock()
			s := as.FindSession(sessionID)
			target := strings.TrimSpace(agentID)
			if target == "" && s != nil {
				target = strings.TrimSpace(s.AgentID)
			}
			if target == "" {
				target = strings.TrimSpace(as.ActiveAgentID)
			}
			curModel := ""
			if s != nil {
				curModel = strings.TrimSpace(s.Model)
			}
			isInternal := target == "" || target == "agent-internal" || strings.EqualFold(target, "internal")
			var out []remote.ModelSummary
			if isInternal {
				seen := map[string]bool{}
				if eng.LLMClient != nil {
					for _, p := range eng.LLMClient.GetProviderProfiles() {
						if !p.Enabled {
							continue
						}
						provName := p.Name
						if provName == "" {
							provName = p.ID
						}
						models := p.SelectedModels
						if len(models) == 0 {
							models = p.AvailableModels
						}
						for _, m := range models {
							id := p.ID + "/" + m
							if seen[id] {
								continue
							}
							seen[id] = true
							out = append(out, remote.ModelSummary{
								ID:       id,
								Name:     m,
								Provider: provName,
								AgentID:  "agent-internal",
								Active:   m == curModel || id == curModel,
							})
						}
					}
				}
				return out, nil
			}
			if as.ACPMgr != nil {
				for _, ag := range as.ACPMgr.Agents {
					if ag.ID != target {
						continue
					}
					models := ag.SupportedModels
					if ag.ID == "agent-agy" && eng.AntigravityAccounts != nil {
						if activeAcc := eng.AntigravityAccounts.ActiveAccount(); activeAcc != nil {
							if len(activeAcc.AvailableModels) > len(models) {
								models = activeAcc.AvailableModels
							} else if activeAcc.SupportsArgon() && len(quota.DefaultArgonModels()) > len(models) {
								models = quota.DefaultArgonModels()
							}
						}
					}
					for _, sm := range models {
						out = append(out, remote.ModelSummary{
							ID:       sm,
							Name:     sm,
							Provider: ag.Name,
							AgentID:  ag.ID,
							Active:   sm == curModel,
						})
					}
					break
				}
			}
			return out, nil
		},

		SetSessionModel: func(_ context.Context, sessionID, model string) error {
			mu.Lock()
			defer mu.Unlock()
			s := resolveSession(sessionID)
			if s == nil {
				return engine.ErrRemoteSessionNotFound
			}
			s.Model = strings.TrimSpace(model)
			return nil
		},

		ListAgents: func(_ context.Context) ([]remote.AgentSummary, string, error) {
			mu.Lock()
			defer mu.Unlock()
			var out []remote.AgentSummary
			hasInternal := false
			if as.ACPMgr != nil {
				for _, def := range as.ACPMgr.Agents {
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
			active := as.ActiveAgentID
			if active == "" {
				active = "agent-internal"
			}
			return out, active, nil
		},

		SetSessionAgent: func(_ context.Context, sessionID, agentID string) error {
			mu.Lock()
			defer mu.Unlock()
			if strings.TrimSpace(sessionID) == "" {
				return nil
			}
			s := resolveSession(sessionID)
			if s == nil {
				return engine.ErrRemoteSessionNotFound
			}
			applyAgent(s, agentID)
			return nil
		},

		ListBots: func(_ context.Context) ([]remote.BotSummary, error) {
			mu.Lock()
			defer mu.Unlock()
			var out []remote.BotSummary
			for _, b := range bots.List() {
				if b == nil {
					continue
				}
				tasks := as.BotTasks(bots, b.ID)
				running := 0
				var lastAct int64
				for _, t := range tasks {
					if t.Status == "running" {
						running++
					}
					if ts := t.UpdatedAt.UnixMilli(); ts > lastAct {
						lastAct = ts
					}
				}
				out = append(out, remote.BotSummary{
					ID:            b.ID,
					Name:          b.Name,
					Role:          b.Role,
					SystemPrompt:  b.SystemPrompt,
					Limitations:   b.Limitations,
					AgentID:       b.AgentID,
					AgentType:     b.AgentType,
					Model:         b.Model,
					WorkspacePath: b.WorkspacePath,
					HomeSessionID: b.HomeSessionID,
					Avatar:        b.Avatar,
					Paused:        b.Paused,
					CreatedAt:     b.CreatedAt.UnixMilli(),
					RunningTasks:  running,
					TotalTasks:    len(tasks),
					LastActivity:  lastAct,
				})
			}
			return out, nil
		},

		CreateBot: func(_ context.Context, req remote.BotCreateReq) (remote.BotSummary, error) {
			mu.Lock()
			defer mu.Unlock()
			name := strings.TrimSpace(req.Name)
			if name == "" {
				name = "New Bot"
			}
			b := bots.Create(agent.BotProfile{
				Name:          name,
				Role:          strings.TrimSpace(req.Role),
				SystemPrompt:  strings.TrimSpace(req.SystemPrompt),
				Limitations:   strings.TrimSpace(req.Limitations),
				AgentID:       strings.TrimSpace(req.AgentID),
				Model:         strings.TrimSpace(req.Model),
				WorkspacePath: strings.TrimSpace(req.WorkspacePath),
				Avatar:        strings.TrimSpace(req.Avatar),
			})
			if b == nil {
				return remote.BotSummary{}, fmt.Errorf("failed to create bot")
			}
			return remote.BotSummary{
				ID:            b.ID,
				Name:          b.Name,
				Role:          b.Role,
				SystemPrompt:  b.SystemPrompt,
				Limitations:   b.Limitations,
				AgentID:       b.AgentID,
				Model:         b.Model,
				WorkspacePath: b.WorkspacePath,
				Avatar:        b.Avatar,
				Paused:        b.Paused,
				CreatedAt:     b.CreatedAt.UnixMilli(),
			}, nil
		},

		UpdateBot: func(_ context.Context, req remote.BotUpdateReq) (remote.BotSummary, error) {
			mu.Lock()
			defer mu.Unlock()
			b := bots.Get(req.ID)
			if b == nil {
				return remote.BotSummary{}, fmt.Errorf("bot %q not found", req.ID)
			}
			if req.Avatar != nil {
				bots.UpdateAvatar(req.ID, strings.TrimSpace(*req.Avatar))
			}
			if req.Paused != nil && *req.Paused != b.Paused {
				bots.TogglePause(req.ID)
			}
			name := b.Name
			role := b.Role
			sys := b.SystemPrompt
			lim := b.Limitations
			ws := b.WorkspacePath
			if req.Name != nil {
				name = strings.TrimSpace(*req.Name)
			}
			if req.Role != nil {
				role = strings.TrimSpace(*req.Role)
			}
			if req.SystemPrompt != nil {
				sys = strings.TrimSpace(*req.SystemPrompt)
			}
			if req.Limitations != nil {
				lim = strings.TrimSpace(*req.Limitations)
			}
			if req.WorkspacePath != nil {
				ws = strings.TrimSpace(*req.WorkspacePath)
			}
			bots.UpdatePersona(req.ID, name, role, sys, lim, ws)
			b = bots.Get(req.ID)
			return remote.BotSummary{
				ID:            b.ID,
				Name:          b.Name,
				Role:          b.Role,
				SystemPrompt:  b.SystemPrompt,
				Limitations:   b.Limitations,
				AgentID:       b.AgentID,
				Model:         b.Model,
				WorkspacePath: b.WorkspacePath,
				HomeSessionID: b.HomeSessionID,
				Avatar:        b.Avatar,
				Paused:        b.Paused,
				CreatedAt:     b.CreatedAt.UnixMilli(),
			}, nil
		},

		DeleteBot: func(_ context.Context, id string) error {
			mu.Lock()
			defer mu.Unlock()
			bots.Delete(id)
			return nil
		},

		ListBotTasks: func(_ context.Context, botID string) ([]remote.BotTaskView, error) {
			mu.Lock()
			defer mu.Unlock()
			tasks := as.BotTasks(bots, botID)
			out := make([]remote.BotTaskView, 0, len(tasks))
			for _, t := range tasks {
				out = append(out, remote.BotTaskView{
					SessionID:   t.SessionID,
					BotID:       t.BotID,
					Title:       t.Title,
					Status:      t.Status,
					Harness:     t.HarnessLabel,
					CurrentStep: t.CurrentStep,
					Summary:     t.Summary,
					StepCount:   len(t.Steps),
					CreatedAt:   t.CreatedAt.UnixMilli(),
					UpdatedAt:   t.UpdatedAt.UnixMilli(),
				})
			}
			return out, nil
		},

		ListBotAvatars: func(_ context.Context) []string {
			return nativeui.BotAvatarPresets()
		},

		GetBotAvatar: func(_ context.Context, name string) ([]byte, string, error) {
			data, err := nativeui.ReadBotAvatarPNG(name)
			if err != nil {
				return nil, "", err
			}
			return data, "image/png", nil
		},
	})
}
