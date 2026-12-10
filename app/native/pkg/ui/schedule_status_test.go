package ui

import (
	"testing"
	"time"

	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
)

func TestFormatScheduleSummary(t *testing.T) {
	if got := formatScheduleSummary(1, 2); got != "1 active · 2 done" {
		t.Fatalf("got %q, want %q", got, "1 active · 2 done")
	}
	if got := formatScheduleSummary(3, 0); got != "3 active" {
		t.Fatalf("got %q, want %q", got, "3 active")
	}
	if got := formatScheduleSummary(0, 4); got != "4 done" {
		t.Fatalf("got %q, want %q", got, "4 done")
	}
	if got := formatScheduleSummary(0, 0); got != "" {
		t.Fatalf("got %q, want empty", got)
	}
}

func TestScheduleStatusBadge(t *testing.T) {
	tc := theme.NewThemeManager().Colors()
	now := time.Now()

	// Active countdown
	active := agent.SessionSchedule{
		ID:      "s1",
		Active:  true,
		NextRun: now.Add(45 * time.Second),
		Status:  "active",
	}
	label, color, _ := scheduleStatusBadge(active, tc, now)
	if label != "45s" || color != tc.Accent {
		t.Fatalf("active badge = (%q, %v), want (45s, Accent)", label, color)
	}

	// Early done
	early := agent.SessionSchedule{
		ID:     "s2",
		Active: false,
		Status: "fired",
		Early:  true,
	}
	label, color, _ = scheduleStatusBadge(early, tc, now)
	if label != "early done" || color != tc.Success {
		t.Fatalf("early badge = (%q, %v), want (early done, Success)", label, color)
	}

	// Regular timer fired
	fired := agent.SessionSchedule{
		ID:     "s3",
		Active: false,
		Status: "fired",
		Early:  false,
	}
	label, color, _ = scheduleStatusBadge(fired, tc, now)
	if label != "timer fired" || color != tc.Warning {
		t.Fatalf("fired badge = (%q, %v), want (timer fired, Warning)", label, color)
	}
}
