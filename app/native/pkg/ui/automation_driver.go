package ui

import (
	"bufio"
	"encoding/json"
	"net"
	"os"
	"strings"
)

// AutomationRequest is a JSON-lines command accepted by the live UI automation driver.
type AutomationRequest struct {
	Command string `json:"command"`
	Value   string `json:"value,omitempty"`
}

// AutomationStateSnapshot summarizes the live AppUI state for automated checks.
type AutomationStateSnapshot struct {
	Mode              string   `json:"mode"`
	ActiveSessionID   string   `json:"activeSessionId"`
	ComposerText      string   `json:"composerText"`
	ActiveModel       string   `json:"activeModel"`
	ArmedSwitchAgent  string   `json:"armedSwitchAgent,omitempty"`
	OpenModals        []string `json:"openModals"`
	SnapshotCount     int      `json:"snapshotCount"`
	ThreadNoteCount   int      `json:"threadNoteCount"`
	PromptQueueLength int      `json:"promptQueueLength"`
}

// AutomationResponse is the JSON-lines reply returned by UIDriver.
type AutomationResponse struct {
	OK    bool                     `json:"ok"`
	Error string                   `json:"error,omitempty"`
	State *AutomationStateSnapshot `json:"state,omitempty"`
}

// UIDriver exposes an opt-in Unix socket (FORGE_UI_DRIVE_SOCK) and in-process
// command handler for inspecting and driving AppUI in automated tests.
type UIDriver struct {
	app      *AppUI
	listener net.Listener
	sockPath string
}

// NewUIDriver creates an automation driver bound to app.
func NewUIDriver(app *AppUI) *UIDriver {
	return &UIDriver{app: app}
}

// StartFromEnv starts the Unix socket listener if FORGE_UI_DRIVE_SOCK is set.
func (d *UIDriver) StartFromEnv() error {
	sock := strings.TrimSpace(os.Getenv("FORGE_UI_DRIVE_SOCK"))
	if sock == "" {
		return nil
	}
	_ = os.Remove(sock)
	ln, err := net.Listen("unix", sock)
	if err != nil {
		return err
	}
	d.listener = ln
	d.sockPath = sock
	go d.serve()
	return nil
}

// Close shuts down the socket listener and cleans up the socket file.
func (d *UIDriver) Close() {
	if d.listener != nil {
		_ = d.listener.Close()
		d.listener = nil
	}
	if d.sockPath != "" {
		_ = os.Remove(d.sockPath)
		d.sockPath = ""
	}
}

func (d *UIDriver) serve() {
	for {
		conn, err := d.listener.Accept()
		if err != nil {
			return
		}
		go d.handleConn(conn)
	}
}

func (d *UIDriver) handleConn(conn net.Conn) {
	defer conn.Close()
	scanner := bufio.NewScanner(conn)
	enc := json.NewEncoder(conn)
	for scanner.Scan() {
		var req AutomationRequest
		if err := json.Unmarshal(scanner.Bytes(), &req); err != nil {
			_ = enc.Encode(AutomationResponse{OK: false, Error: err.Error()})
			continue
		}
		_ = enc.Encode(d.Dispatch(req))
	}
}

// Dispatch executes one automation command against AppUI.
func (d *UIDriver) Dispatch(req AutomationRequest) AutomationResponse {
	if d.app == nil {
		return AutomationResponse{OK: false, Error: "app is nil"}
	}
	switch req.Command {
	case "ping":
		return AutomationResponse{OK: true}
	case "state":
		return AutomationResponse{OK: true, State: d.SnapshotState()}
	case "set_input":
		if d.app.Agent != nil {
			d.app.Agent.InputText = req.Value
			d.app.setComposerExpanded(true)
		}
		d.invalidate()
		return AutomationResponse{OK: true, State: d.SnapshotState()}
	case "set_mode":
		switch strings.ToLower(strings.TrimSpace(req.Value)) {
		case "agent":
			d.app.Mode = ModeAgent
		case "editor":
			d.app.Mode = ModeEditor
		case "studio":
			d.app.Mode = ModeStudio
		default:
			return AutomationResponse{OK: false, Error: "unknown mode: " + req.Value}
		}
		d.invalidate()
		return AutomationResponse{OK: true, State: d.SnapshotState()}
	case "open_modal":
		switch req.Value {
		case "snapshots":
			d.app.OpenSnapshotsModal()
		case "notes":
			d.app.OpenThreadNotesModal()
		case "model_popover":
			d.app.ShowModelPopover = true
		case "model_palette":
			d.app.ShowModelPalette = true
		case "handoff":
			d.app.OpenHandoffModal()
		default:
			return AutomationResponse{OK: false, Error: "unknown modal: " + req.Value}
		}
		d.invalidate()
		return AutomationResponse{OK: true, State: d.SnapshotState()}
	case "close_modals":
		d.app.ShowSnapshotsModal = false
		d.app.ShowThreadNotesModal = false
		d.app.ShowModelPopover = false
		d.app.ShowModelPalette = false
		d.app.ShowHandoffModal = false
		d.invalidate()
		return AutomationResponse{OK: true, State: d.SnapshotState()}
	default:
		return AutomationResponse{OK: false, Error: "unknown command: " + req.Command}
	}
}

// SnapshotState captures a read-only summary of AppUI state.
func (d *UIDriver) SnapshotState() *AutomationStateSnapshot {
	a := d.app
	mode := "agent"
	switch a.Mode {
	case ModeEditor:
		mode = "editor"
	case ModeStudio:
		mode = "studio"
	}
	armedID := ""
	if armed := a.currentArmedSwitch(); armed != nil {
		armedID = armed.AgentID
	}
	snap := &AutomationStateSnapshot{
		Mode:             mode,
		ArmedSwitchAgent: armedID,
		SnapshotCount:    len(a.WorkspaceSnapshots),
	}
	if a.Agent != nil {
		snap.ActiveSessionID = a.Agent.SnapshotActiveSessionID()
		snap.ComposerText = a.Agent.InputText
		snap.ActiveModel = a.Agent.ActiveModel
		snap.ThreadNoteCount = len(a.Agent.SessionNotes())
		snap.PromptQueueLength = len(a.Agent.SteerQueueSnapshot())
	}
	if a.ShowSnapshotsModal {
		snap.OpenModals = append(snap.OpenModals, "snapshots")
	}
	if a.ShowThreadNotesModal {
		snap.OpenModals = append(snap.OpenModals, "notes")
	}
	if a.ShowModelPopover {
		snap.OpenModals = append(snap.OpenModals, "model_popover")
	}
	if a.ShowModelPalette {
		snap.OpenModals = append(snap.OpenModals, "model_palette")
	}
	if a.ShowHandoffModal {
		snap.OpenModals = append(snap.OpenModals, "handoff")
	}
	return snap
}

func (d *UIDriver) invalidate() {
	if d.app.Window != nil {
		d.app.Window.Invalidate()
	}
}
