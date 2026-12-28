package quota

import (
	"bytes"
	"context"
	"encoding/json"
	"fmt"
	"os/exec"
	"strings"
	"time"
)

// GrokAccountInfo mirrors `grok whoami --format json`.
type GrokAccountInfo struct {
	Status          string `json:"status"`
	IsAuthenticated bool   `json:"isAuthenticated"`
	HasAccessToken  bool   `json:"hasAccessToken"`
	HasRefreshToken bool   `json:"hasRefreshToken"`
	UserInfo        struct {
		Email     string `json:"email"`
		UserID    int64  `json:"userId"`
		FirstName string `json:"firstName"`
		LastName  string `json:"lastName"`
	} `json:"userInfo"`
}

// GrokQuotaResult holds the parsed plan usage returned by `grok usage --json`.
type GrokQuotaResult struct {
	Status              string    `json:"status"`
	Plan                string    `json:"plan"`
	Period              string    `json:"period"`
	UsedPercent         float64   `json:"usedPercent"`
	RemainingPercent    float64   `json:"remainingPercent"`
	ResetsAt            string    `json:"resetsAt"`
	PayAsYouGoMode      string    `json:"payAsYouGoMode,omitempty"`
	PayAsYouGoUsedCents int64     `json:"payAsYouGoUsedCents,omitempty"`
	CheckedAt           time.Time `json:"checkedAt"`
	UpstreamOK          bool      `json:"upstreamOk"`
	UpstreamError       string    `json:"upstreamError,omitempty"`
}

// extractJSONObject trims non-JSON CLI preamble/epilogue lines (such as
// "Finishing session…") and returns the outermost JSON object substring.
func extractJSONObject(raw []byte) []byte {
	trimmed := bytes.TrimSpace(raw)
	start := bytes.IndexByte(trimmed, '{')
	end := bytes.LastIndexByte(trimmed, '}')
	if start < 0 || end < start {
		return trimmed
	}
	return trimmed[start : end+1]
}

// ParseGrokAccountJSON parses the JSON output of `grok whoami --format json`.
func ParseGrokAccountJSON(raw []byte) (GrokAccountInfo, error) {
	var info GrokAccountInfo
	body := extractJSONObject(raw)
	if len(body) == 0 {
		return info, fmt.Errorf("empty grok whoami output")
	}
	if err := json.Unmarshal(body, &info); err != nil {
		return info, fmt.Errorf("parse grok whoami json: %w", err)
	}
	return info, nil
}

// ParseGrokQuotaJSON parses the JSON output of `grok usage --json`.
func ParseGrokQuotaJSON(raw []byte, now time.Time) (GrokQuotaResult, error) {
	var wire struct {
		Status      string  `json:"status"`
		Plan        string  `json:"plan"`
		Period      string  `json:"period"`
		UsedPercent float64 `json:"usedPercent"`
		ResetsAt    string  `json:"resetsAt"`
		PayAsYouGo  *struct {
			Mode      string `json:"mode"`
			UsedCents int64  `json:"usedCents"`
		} `json:"payAsYouGo"`
		Error string `json:"error"`
	}
	body := extractJSONObject(raw)
	if len(body) == 0 {
		return GrokQuotaResult{CheckedAt: now, UpstreamError: "empty grok usage output"}, fmt.Errorf("empty grok usage output")
	}
	if err := json.Unmarshal(body, &wire); err != nil {
		return GrokQuotaResult{CheckedAt: now, UpstreamError: err.Error()}, fmt.Errorf("parse grok usage json: %w", err)
	}

	used := wire.UsedPercent
	if used < 0 {
		used = 0
	}
	if used > 100 {
		used = 100
	}
	res := GrokQuotaResult{
		Status:           wire.Status,
		Plan:             wire.Plan,
		Period:           wire.Period,
		UsedPercent:      used,
		RemainingPercent: 100 - used,
		ResetsAt:         wire.ResetsAt,
		CheckedAt:        now,
		UpstreamOK:       wire.Status == "ok" || (wire.Error == "" && wire.Plan != ""),
	}
	if wire.PayAsYouGo != nil {
		res.PayAsYouGoMode = wire.PayAsYouGo.Mode
		res.PayAsYouGoUsedCents = wire.PayAsYouGo.UsedCents
	}
	if !res.UpstreamOK {
		if wire.Error != "" {
			res.UpstreamError = wire.Error
		} else {
			res.UpstreamError = "status=" + wire.Status
		}
	}
	return res, nil
}

// FormatGrokResetCountdown converts an RFC3339 resetsAt timestamp into a short
// human countdown matching ForgeADE quota bars (e.g. "in 3d 6h" or "in 45m").
func FormatGrokResetCountdown(resetsAt string, now time.Time) string {
	s := strings.TrimSpace(resetsAt)
	if s == "" {
		return ""
	}
	t, err := time.Parse(time.RFC3339, s)
	if err != nil {
		return s
	}
	d := t.Sub(now)
	if d <= 0 {
		return "resetting soon"
	}
	hours := int(d.Hours())
	mins := int(d.Minutes()) % 60
	if hours >= 24 {
		return fmt.Sprintf("in %dd %dh", hours/24, hours%24)
	}
	if hours > 0 {
		return fmt.Sprintf("in %dh %dm", hours, mins)
	}
	if mins < 1 {
		mins = 1
	}
	return fmt.Sprintf("in %dm", mins)
}

// FetchGrokAccount executes `grok whoami --format json` with optional extra env vars.
func FetchGrokAccount(ctx context.Context, extraEnv map[string]string) (GrokAccountInfo, error) {
	if _, err := exec.LookPath("grok"); err != nil {
		return GrokAccountInfo{}, fmt.Errorf("grok CLI not found on PATH")
	}
	cmd := exec.CommandContext(ctx, "grok", "whoami", "--format", "json")
	if len(extraEnv) > 0 {
		cmd.Env = cmd.Environ()
		for k, v := range extraEnv {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return GrokAccountInfo{}, fmt.Errorf("grok whoami failed: %w", err)
	}
	return ParseGrokAccountJSON(out)
}

// FetchGrokQuota executes `grok usage --json` with optional extra env vars.
func FetchGrokQuota(ctx context.Context, extraEnv map[string]string) GrokQuotaResult {
	now := time.Now()
	if _, err := exec.LookPath("grok"); err != nil {
		return GrokQuotaResult{CheckedAt: now, UpstreamError: "grok CLI not found on PATH"}
	}
	cmd := exec.CommandContext(ctx, "grok", "usage", "--json")
	if len(extraEnv) > 0 {
		cmd.Env = cmd.Environ()
		for k, v := range extraEnv {
			cmd.Env = append(cmd.Env, k+"="+v)
		}
	}
	out, err := cmd.Output()
	if err != nil && len(out) == 0 {
		return GrokQuotaResult{CheckedAt: now, UpstreamError: err.Error()}
	}
	res, parseErr := ParseGrokQuotaJSON(out, now)
	if parseErr != nil {
		return res
	}
	return res
}
