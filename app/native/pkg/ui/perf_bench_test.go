package ui

import (
	"fmt"
	"image"
	"image/color"
	"image/png"
	"os"
	"path/filepath"
	"runtime"
	"strings"
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/engine"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/paint"
	corestudio "github.com/hasdev/forge-ade/core/studio"
)

func newBenchApp(b *testing.B) (*AppUI, *ui.Tester, func()) {
	b.Helper()
	tmpDir, err := os.MkdirTemp("", "forge-perf-*")
	if err != nil {
		b.Fatalf("mkdirtemp: %v", err)
	}
	b.Setenv("HOME", tmpDir)
	sampleGo := filepath.Join(tmpDir, "main.go")
	_ = os.WriteFile(sampleGo, []byte("package main\n\nimport \"fmt\"\n\nfunc main() {\n\tfmt.Println(\"hello forge-ade\")\n}\n"), 0o644)

	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	app.ShowLeftSidebar = true
	app.ShowRightDrawer = false

	// Populate a realistic agent session with messages.
	sess := &agent.AgentSession{
		ID:            "bench-sess",
		Title:         "Profile render performance",
		Status:        "idle",
		WorkspacePath: tmpDir,
		Tasks:         agent.NewTaskManager(),
		Messages: []*agent.ChatMessage{
			{ID: 1, Role: "user", Text: "Audit performance and memory footprint.", Done: true, Timestamp: time.Now()},
			{ID: 2, Role: "assistant", Text: "Running CPU and memory profiling across all modes:\n\n- Agent Mode\n- Editor Mode\n- Studio Mode\n- Settings Screen", Done: true, Timestamp: time.Now()},
		},
	}
	app.Agent.Lock()
	app.Agent.Sessions = []*agent.AgentSession{sess}
	app.Agent.ActiveSessionID = sess.ID
	app.Agent.Messages = sess.Messages
	app.Agent.Unlock()

	_, _ = app.Editor.OpenFile(sampleGo, "main.go")

	tw := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1440, 900, ui.TesterOptions{Dark: true})
	// Warmup frame
	tw.Frame()

	cleanup := func() {
		app.Close()
		_ = os.RemoveAll(tmpDir)
	}
	return app, tw, cleanup
}

func BenchmarkRenderAgentMode(b *testing.B) {
	app, tw, cleanup := newBenchApp(b)
	defer cleanup()
	app.Mode = ModeAgent
	tw.Frame()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tw.Frame()
	}
}

func BenchmarkRenderEditorMode(b *testing.B) {
	app, tw, cleanup := newBenchApp(b)
	defer cleanup()
	app.Mode = ModeEditor
	tw.Frame()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tw.Frame()
	}
}

func BenchmarkRenderStudioMode(b *testing.B) {
	app, tw, cleanup := newBenchApp(b)
	defer cleanup()
	app.Mode = ModeStudio
	tw.Frame()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tw.Frame()
	}
}

func BenchmarkRenderSettingsScreen(b *testing.B) {
	app, tw, cleanup := newBenchApp(b)
	defer cleanup()
	app.openSettings(settings.SettingsTabModels)
	tw.Frame()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tw.Frame()
	}
}

func TestResourceFootprintSnapshot(t *testing.T) {
	tmpDir, err := os.MkdirTemp("", "forge-mem-*")
	if err != nil {
		t.Fatalf("mkdirtemp: %v", err)
	}
	defer os.RemoveAll(tmpDir)

	runtime.GC()
	var before runtime.MemStats
	runtime.ReadMemStats(&before)
	goroutinesBefore := runtime.NumGoroutine()

	start := time.Now()
	eng := engine.NewEngine(tmpDir)
	app := NewAppUI(eng, tmpDir)
	tw := ui.NewTesterWith(func(c *ui.Context) { app.View(c) }, 1440, 900, ui.TesterOptions{Dark: true})
	tw.Frame()
	bootElapsed := time.Since(start)

	runtime.GC()
	var after runtime.MemStats
	runtime.ReadMemStats(&after)
	goroutinesAfter := runtime.NumGoroutine()

	t.Logf("Boot+1stFrame=%v | HeapAlloc=%.2fMB (delta %.2fMB) | HeapInuse=%.2fMB | Sys=%.2fMB | Goroutines=%d (delta +%d)",
		bootElapsed.Round(time.Millisecond),
		float64(after.HeapAlloc)/(1024*1024),
		float64(int64(after.HeapAlloc)-int64(before.HeapAlloc))/(1024*1024),
		float64(after.HeapInuse)/(1024*1024),
		float64(after.Sys)/(1024*1024),
		goroutinesAfter,
		goroutinesAfter-goroutinesBefore,
	)

	app.Close()
	time.Sleep(50 * time.Millisecond)
	runtime.GC()
	t.Logf("After Close(): Goroutines=%d (leaked vs before: %+d)", runtime.NumGoroutine(), runtime.NumGoroutine()-goroutinesBefore)
}

func makeHeavyStreamingMessages(nPairs int) []*agent.ChatMessage {
	var msgs []*agent.ChatMessage
	mdBody := "## Implementation Summary\n\nUpdated core handlers across packages:\n\n```go\nfunc processStream(ctx context.Context, ch <-chan string) error {\n\tfor tok := range ch {\n\t\tif tok == \"\" {\n\t\t\tcontinue\n\t\t}\n\t\tfmt.Println(tok)\n\t}\n\treturn nil\n}\n```\n\n- Verified `snapshotMessageLocked` thread safety\n- Checked `ActiveTranscriptSnapshot` caching behavior\n- Inspected `renderBoundedMarkdown` frame latency\n"
	for i := 0; i < nPairs; i++ {
		msgs = append(msgs, &agent.ChatMessage{
			ID:        i*2 + 1,
			Role:      "user",
			Text:      fmt.Sprintf("Inspect and optimize module %d performance and allocations.", i+1),
			Done:      true,
			Timestamp: time.Now(),
		})
		tools := make([]*agent.ToolExecution, 0, 4)
		blocks := make([]*agent.MessageBlock, 0, 6)
		for tIdx := 0; tIdx < 4; tIdx++ {
			tid := fmt.Sprintf("t-%d-%d", i, tIdx)
			tools = append(tools, &agent.ToolExecution{
				ID:         tid,
				ToolName:   "ReadFile",
				Command:    fmt.Sprintf(`{"path":"app/native/pkg/ui/file_%d_%d.go"}`, i, tIdx),
				Status:     "completed",
				DurationMs: 18,
				Output:     "package ui\n// file content preview\n",
			})
			blocks = append(blocks, &agent.MessageBlock{Kind: "tool", ToolID: tid})
		}
		blocks = append(blocks, &agent.MessageBlock{Kind: "text", Text: mdBody})
		msgs = append(msgs, &agent.ChatMessage{
			ID:              i*2 + 2,
			Role:            "assistant",
			Text:            mdBody,
			Thinking:        "Analyzing call paths and memory allocations...",
			ThinkingTimeSec: 3.2,
			Tools:           tools,
			Blocks:          blocks,
			Done:            true,
			Timestamp:       time.Now(),
		})
	}
	// Active streaming tail message with 12 tools + growing markdown
	streamTools := make([]*agent.ToolExecution, 0, 12)
	streamBlocks := make([]*agent.MessageBlock, 0, 14)
	streamBlocks = append(streamBlocks, &agent.MessageBlock{
		Kind:        "thinking",
		Text:        "Comparing render cost between static frames and streaming frames across sidebar and markdown blocks...",
		StartedAtMs: time.Now().Add(-4 * time.Second).UnixMilli(),
	})
	for tIdx := 0; tIdx < 12; tIdx++ {
		tid := fmt.Sprintf("stream-t-%d", tIdx)
		status := "completed"
		if tIdx == 11 {
			status = "running"
		}
		streamTools = append(streamTools, &agent.ToolExecution{
			ID:         tid,
			ToolName:   "Grep",
			Command:    fmt.Sprintf(`{"pattern":"renderAgent%d","path":"app/native/pkg/ui"}`, tIdx),
			Status:     status,
			DurationMs: 24,
			Output:     "app/native/pkg/ui/agent_view.go:916:func (a *AppUI) renderAgentChat\n",
		})
		streamBlocks = append(streamBlocks, &agent.MessageBlock{Kind: "tool", ToolID: tid})
	}
	streamText := strings.Repeat(mdBody+"\n", 4)
	streamBlocks = append(streamBlocks, &agent.MessageBlock{Kind: "text", Text: streamText})
	msgs = append(msgs, &agent.ChatMessage{
		ID:            nPairs*2 + 1,
		Role:          "assistant",
		Text:          streamText,
		IsThinking:    true,
		ShowTools:     true,
		TurnStartedAt: time.Now().Add(-5 * time.Second),
		Tools:         streamTools,
		Blocks:        streamBlocks,
		Done:          false,
		Timestamp:     time.Now(),
	})
	return msgs
}

func BenchmarkRenderAgentHeavyStreaming(b *testing.B) {
	app, tw, cleanup := newBenchApp(b)
	defer cleanup()
	app.Mode = ModeAgent
	msgs := makeHeavyStreamingMessages(15)
	app.Agent.Lock()
	sess := app.Agent.Sessions[0]
	sess.Status = "running"
	sess.Messages = msgs
	app.Agent.Messages = msgs
	app.Agent.Unlock()
	tw.Frame()

	tailMsg := msgs[len(msgs)-1]
	tailBlk := tailMsg.Blocks[len(tailMsg.Blocks)-1]

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		app.Agent.Lock()
		if len(tailMsg.Text) > 16000 {
			tailMsg.Text = tailMsg.Text[:8000]
		}
		tailMsg.Text += " word"
		tailBlk.Text = tailMsg.Text
		app.Agent.Unlock()
		tw.Frame()
	}
}

func BenchmarkRenderAgentSidebar150Sessions(b *testing.B) {
	app, tw, cleanup := newBenchApp(b)
	defer cleanup()
	app.Mode = ModeAgent
	app.ShowLeftSidebar = true
	app.ShowRightDrawer = true

	app.Agent.Lock()
	baseWs := app.Agent.Sessions[0].WorkspacePath
	sessions := make([]*agent.AgentSession, 0, 150)
	for i := 0; i < 150; i++ {
		ws := fmt.Sprintf("%s/proj-%02d", baseWs, i%12)
		if i == 0 {
			ws = baseWs
		}
		sessions = append(sessions, &agent.AgentSession{
			ID:            fmt.Sprintf("sess-%03d", i),
			Title:         fmt.Sprintf("Task #%d: Optimize native rendering", i),
			Status:        "idle",
			WorkspacePath: ws,
			UpdatedAt:     time.Now().Add(-time.Duration(i) * time.Minute),
			Tasks:         agent.NewTaskManager(),
			Messages:      app.Agent.Messages,
		})
	}
	app.Agent.Sessions = sessions
	app.Agent.ActiveSessionID = sessions[0].ID
	app.Agent.Unlock()
	tw.Frame()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tw.Frame()
	}
}

func BenchmarkRenderAgentGlassBackground(b *testing.B) {
	app, tw, cleanup := newBenchApp(b)
	defer cleanup()

	bgPath := filepath.Join(filepath.Dir(app.Workspace.RootDir), "bench-bg.png")
	img := image.NewRGBA(image.Rect(0, 0, 1280, 720))
	for y := 0; y < 720; y += 8 {
		for x := 0; x < 1280; x += 8 {
			img.SetRGBA(x, y, color.RGBA{R: uint8(x), G: uint8(y), B: 140, A: 255})
		}
	}
	if f, err := os.Create(bgPath); err == nil {
		_ = png.Encode(f, img)
		_ = f.Close()
	}
	defer os.Remove(bgPath)

	app.ThemeMgr.GlassEnabled = true
	app.ThemeMgr.GlassOpacity = 0.71
	app.ThemeMgr.BackgroundKind = theme.BackgroundKindImage
	app.ThemeMgr.BackgroundImage = bgPath
	app.ThemeMgr.BackgroundOpacity = 0.42
	app.ThemeMgr.BackgroundBlur = 14
	app.ShowLeftSidebar = true
	app.ShowRightDrawer = true
	app.ShowPet = true
	tw.Frame()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tw.Frame()
	}
}

func BenchmarkRenderEditorLargeFile(b *testing.B) {
	app, tw, cleanup := newBenchApp(b)
	defer cleanup()
	app.Mode = ModeEditor
	app.ShowLeftSidebar = true
	app.ShowRightDrawer = true

	var sb strings.Builder
	sb.WriteString("package main\n\nimport \"fmt\"\n\n")
	for i := 0; i < 400; i++ {
		fmt.Fprintf(&sb, "func handler%03d(x int) int {\n\tif x > 0 {\n\t\treturn x * 2\n\t}\n\tfmt.Println(\"step\", x)\n\treturn 0\n}\n\n", i)
	}
	largeGo := filepath.Join(app.Workspace.RootDir, "large.go")
	_ = os.WriteFile(largeGo, []byte(sb.String()), 0o644)
	_, _ = app.Editor.OpenFile(largeGo, "large.go")
	tw.Frame()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tw.Frame()
	}
}

func BenchmarkRenderStudioPaintMultiLayer(b *testing.B) {
	app, tw, cleanup := newBenchApp(b)
	defer cleanup()

	app.Mode = ModeStudio
	st := app.studioState()
	st.SubMode = corestudio.SubModePaint
	st.ShowLayersPanel = true
	if app.Engine != nil && app.Engine.PaintMgr != nil {
		cv := app.Engine.PaintMgr.Active()
		if cv != nil {
			for i := 0; i < 6; i++ {
				cv.AddLayer(fmt.Sprintf("Layer %d", i+2), paint.BlendNormal, 0.9, false)
			}
		}
	}
	tw.Frame()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tw.Frame()
	}
}

func BenchmarkRenderStudioVault20(b *testing.B) {
	app, tw, cleanup := newBenchApp(b)
	defer cleanup()

	app.Mode = ModeStudio
	st := app.studioState()
	st.SubMode = corestudio.SubModeVault
	if st.Store != nil {
		for i := 0; i < 20; i++ {
			_, _ = st.Store.Create(
				fmt.Sprintf("Artifact %02d", i+1),
				corestudio.Kind3D,
				"16:9",
				[]byte("<!doctype html><html><body>scene</body></html>"),
				nil,
				"bench prompt",
				[]string{"3d", "bench"},
			)
		}
	}
	tw.Frame()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tw.Frame()
	}
}

func BenchmarkRenderBotsScreen(b *testing.B) {
	app, tw, cleanup := newBenchApp(b)
	defer cleanup()

	app.Mode = ModeBots
	tw.Frame()

	b.ResetTimer()
	b.ReportAllocs()
	for i := 0; i < b.N; i++ {
		tw.Frame()
	}
}
