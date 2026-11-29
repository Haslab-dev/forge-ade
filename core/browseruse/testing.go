package browseruse

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"
)

// ActionStep defines one step in a multi-step frontend test or automation flow.
type ActionStep struct {
	Action    string `json:"action"`
	URL       string `json:"url,omitempty"`
	Ref       string `json:"ref,omitempty"`
	Target    string `json:"target,omitempty"`
	Text      string `json:"text,omitempty"`
	Submit    bool   `json:"submit,omitempty"`
	Key       string `json:"key,omitempty"`
	Direction string `json:"direction,omitempty"`
	Amount    int    `json:"amount,omitempty"`
	Script    string `json:"script,omitempty"`
	TimeoutMs int    `json:"timeout_ms,omitempty"`
	Clear     bool   `json:"clear,omitempty"`
}

// evalCapable is implemented by every engine that can evaluate page JS.
type evalCapable interface {
	evalString(ctx context.Context, script string) (string, error)
}

func evalPageJS(ctx context.Context, ev evalCapable, script string) (any, error) {
	if strings.TrimSpace(script) == "" {
		return nil, fmt.Errorf("script is required")
	}
	raw, err := ev.evalString(ctx, buildEvalScript(script))
	if err != nil {
		return nil, err
	}
	var out struct {
		OK    bool   `json:"ok"`
		Value any    `json:"value"`
		Error string `json:"error"`
	}
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return raw, nil
	}
	if !out.OK {
		return nil, fmt.Errorf("page eval error: %s", out.Error)
	}
	return out.Value, nil
}

func waitForPageTarget(ctx context.Context, ev evalCapable, target string, timeoutMs int) (map[string]any, error) {
	target = strings.TrimSpace(target)
	if target == "" {
		return nil, fmt.Errorf("target is required")
	}
	if timeoutMs <= 0 {
		timeoutMs = 5000
	}
	if timeoutMs > 60000 {
		timeoutMs = 60000
	}
	deadline := time.Now().Add(time.Duration(timeoutMs) * time.Millisecond)
	script := fmt.Sprintf(waitForTargetScript, target)

	for {
		raw, err := ev.evalString(ctx, script)
		if err == nil {
			var res map[string]any
			if json.Unmarshal([]byte(raw), &res) == nil {
				if found, _ := res["found"].(bool); found {
					if vis, ok := res["visible"].(bool); !ok || vis {
						res["waited"] = true
						return res, nil
					}
				}
			}
		}
		if time.Now().After(deadline) {
			return nil, fmt.Errorf("timed out after %dms waiting for %q", timeoutMs, target)
		}
		select {
		case <-ctx.Done():
			return nil, ctx.Err()
		case <-time.After(150 * time.Millisecond):
		}
	}
}

func readPageDiagnostics(ctx context.Context, ev evalCapable, clear bool) (map[string]any, error) {
	// Ensure bootstrap diagnostics hook exists even on engines without doc-start injection.
	_, _ = ev.evalString(ctx, loadCounterScript+"; 'ok'")
	raw, err := ev.evalString(ctx, fmt.Sprintf(diagnosticsScript, clear))
	if err != nil {
		return nil, err
	}
	var out map[string]any
	if err := json.Unmarshal([]byte(raw), &out); err != nil {
		return nil, fmt.Errorf("decode diagnostics: %w", err)
	}
	return out, nil
}

// RunSteps executes a sequence of frontend test/automation steps in one call.
func (m *Manager) RunSteps(ctx context.Context, steps []ActionStep) (map[string]any, error) {
	if len(steps) == 0 {
		return nil, fmt.Errorf("at least one step is required")
	}
	results := make([]map[string]any, 0, len(steps))
	for i, step := range steps {
		action := strings.ToLower(strings.TrimSpace(step.Action))
		res, err := m.executeStep(ctx, action, step)
		entry := map[string]any{
			"step":   i + 1,
			"action": action,
		}
		if err != nil {
			entry["ok"] = false
			entry["error"] = err.Error()
			results = append(results, entry)
			return map[string]any{
				"passed":          false,
				"failed_step":     i + 1,
				"completed_steps": i,
				"total_steps":     len(steps),
				"error":           err.Error(),
				"results":         results,
			}, err
		}
		entry["ok"] = true
		if res != nil {
			entry["result"] = res
		}
		results = append(results, entry)
	}
	return map[string]any{
		"passed":          true,
		"completed_steps": len(steps),
		"total_steps":     len(steps),
		"status":          m.Status(),
		"results":         results,
	}, nil
}

func (m *Manager) executeStep(ctx context.Context, action string, step ActionStep) (any, error) {
	target := step.Target
	if target == "" {
		target = step.Ref
	}
	switch action {
	case "navigate", "open", "goto":
		return m.Navigate(ctx, step.URL)
	case "wait", "wait_for":
		return m.WaitFor(ctx, target, step.TimeoutMs)
	case "click":
		return m.Click(ctx, target)
	case "type", "fill":
		return m.Type(ctx, target, step.Text, step.Submit)
	case "key", "press":
		k := step.Key
		if k == "" {
			k = step.Text
		}
		return m.Key(ctx, k)
	case "scroll":
		return m.Scroll(ctx, step.Direction, step.Amount)
	case "eval", "evaluate":
		return m.Eval(ctx, step.Script)
	case "diagnostics":
		return m.Diagnostics(ctx, step.Clear)
	case "snapshot":
		return m.Snapshot(ctx)
	case "screenshot":
		path, err := m.Screenshot(ctx)
		if err != nil {
			return nil, err
		}
		return map[string]any{"screenshot_path": path}, nil
	case "back", "forward", "reload":
		return m.HistoryNav(ctx, action)
	case "assert_text":
		want := step.Text
		if want == "" {
			want = target
		}
		if want == "" {
			return nil, fmt.Errorf("assert_text requires text or target")
		}
		return m.WaitFor(ctx, "text:"+want, step.TimeoutMs)
	case "assert_selector":
		sel := target
		if sel == "" {
			return nil, fmt.Errorf("assert_selector requires target")
		}
		if !strings.HasPrefix(sel, "css:") && !strings.HasPrefix(sel, "@") {
			sel = "css:" + sel
		}
		return m.WaitFor(ctx, sel, step.TimeoutMs)
	case "assert_no_errors":
		diag, err := m.Diagnostics(ctx, step.Clear)
		if err != nil {
			return nil, err
		}
		ce, _ := diag["consoleErrors"].([]any)
		pe, _ := diag["pageErrors"].([]any)
		ne, _ := diag["networkErrors"].([]any)
		if len(ce) > 0 || len(pe) > 0 || len(ne) > 0 {
			raw, _ := json.Marshal(map[string]any{
				"consoleErrors": ce,
				"pageErrors":    pe,
				"networkErrors": ne,
			})
			return nil, fmt.Errorf("frontend errors detected: %s", string(raw))
		}
		return diag, nil
	default:
		return nil, fmt.Errorf("unsupported action %q", step.Action)
	}
}
