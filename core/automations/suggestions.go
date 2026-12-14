package automations

import (
	"crypto/sha1"
	"encoding/hex"
	"strings"
	"time"
)

// PromptSample is one historical user prompt used for local repeatable-ask detection.
type PromptSample struct {
	Text      string
	Timestamp time.Time
}

// Suggestion represents a locally detected repeatable request that can be
// turned into a scheduled automation.
type Suggestion struct {
	ID            string `json:"id"`
	Prompt        string `json:"prompt"`
	DaysCount     int    `json:"daysCount"`
	TimingHint    string `json:"timingHint"`
	SuggestedCron string `json:"suggestedCron"`
}

// DetectRepeatablePrompts scans prompts from the last 30 days on-device (no LLM
// calls) and surfaces suggestions for cadence phrases or prompts repeated on 3+ days.
func DetectRepeatablePrompts(samples []PromptSample, now time.Time) []Suggestion {
	cutoff := now.Add(-30 * 24 * time.Hour)
	type group struct {
		sample  string
		days    map[string]bool
		cadence string
		cron    string
	}
	groups := map[string]*group{}
	var order []string

	for _, s := range samples {
		if s.Timestamp.Before(cutoff) {
			continue
		}
		norm := strings.ToLower(strings.TrimSpace(s.Text))
		if len(norm) < 10 {
			continue
		}
		dayKey := s.Timestamp.Format("2006-01-02")
		cadence, cron := inferCadence(norm)
		g, ok := groups[norm]
		if !ok {
			g = &group{
				sample:  strings.TrimSpace(s.Text),
				days:    map[string]bool{},
				cadence: cadence,
				cron:    cron,
			}
			groups[norm] = g
			order = append(order, norm)
		}
		g.days[dayKey] = true
	}

	var out []Suggestion
	for _, k := range order {
		g := groups[k]
		if len(g.days) >= 3 || g.cadence != "" {
			hint := g.cadence
			cron := g.cron
			if hint == "" {
				hint = "Daily at 9:00 AM"
				cron = "0 9 * * *"
			}
			h := sha1.Sum([]byte(k))
			out = append(out, Suggestion{
				ID:            hex.EncodeToString(h[:8]),
				Prompt:        g.sample,
				DaysCount:     len(g.days),
				TimingHint:    hint,
				SuggestedCron: cron,
			})
		}
	}
	return out
}

func inferCadence(lower string) (string, string) {
	switch {
	case strings.Contains(lower, "every weekday") || strings.Contains(lower, "weekdays"):
		return "Weekdays at 9:00 AM", "0 9 * * 1-5"
	case strings.Contains(lower, "every morning") || strings.Contains(lower, "daily"):
		return "Daily at 9:00 AM", "0 9 * * *"
	case strings.Contains(lower, "weekly") || strings.Contains(lower, "every week"):
		return "Weekly on Monday at 9:00 AM", "0 9 * * 1"
	case strings.Contains(lower, "every hour") || strings.Contains(lower, "hourly"):
		return "Every hour", "0 * * * *"
	default:
		return "", ""
	}
}
