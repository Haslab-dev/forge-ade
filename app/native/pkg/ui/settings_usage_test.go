package ui

import (
	"testing"
	"time"

	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/settings"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/app/native/pkg/usage"
)

func TestRenderSettingsTabUsage(t *testing.T) {
	appUI := &AppUI{
		ThemeMgr: theme.NewThemeManager(),
	}
	appUI.Settings = settings.NewSettingsManager(nil, nil)

	tmpDir := t.TempDir()
	appUI.UsageMgr = usage.NewUsageManager(tmpDir, nil)

	// Record some sample turns
	appUI.UsageMgr.RecordTurn("s1", "Task 1", "deepseek-v4-1-flash", "DeepSeek", 1200, 300, 600, 1500, 0.003, 0)
	appUI.UsageMgr.RecordTurn("s2", "Task 2", "gemini-2.5-pro", "Google Gemini", 2500, 500, 1250, 3000, 0.007, 0)

	tc := appUI.ThemeMgr.Colors()

	// Verify renderSettingsTabUsage runs without panics in Model grouping mode
	appUI.Settings.UsageGroupBy = "model"
	appUI.Settings.UsageTimeRange = "7d"
	ui.NewTesterWith(func(c *ui.Context) {
		appUI.renderSettingsTabUsage(c, tc, appUI.Settings)
	}, 1280, 800, ui.TesterOptions{Dark: true})

	// Verify renderSettingsTabUsage runs in Provider grouping mode
	appUI.Settings.UsageGroupBy = "provider"
	ui.NewTesterWith(func(c *ui.Context) {
		appUI.renderSettingsTabUsage(c, tc, appUI.Settings)
	}, 1280, 800, ui.TesterOptions{Dark: true})

	// Verify renderSettingsTabUsage runs in Custom Date Range mode
	appUI.Settings.UsageTimeRange = "custom"
	appUI.Settings.UsageCustomStart = time.Now().Add(-2 * 24 * time.Hour).Format("2006-01-02")
	appUI.Settings.UsageCustomEnd = time.Now().Format("2006-01-02")
	ui.NewTesterWith(func(c *ui.Context) {
		appUI.renderSettingsTabUsage(c, tc, appUI.Settings)
	}, 1280, 800, ui.TesterOptions{Dark: true})
}

// newUsageLayoutApp builds an app whose usage log holds names as long as
// the ones real providers report. They used to wrap onto four lines and
// squeeze the metric columns off the table.
func newUsageLayoutApp(t *testing.T) (*AppUI, theme.ThemeColors) {
	t.Helper()
	appUI := &AppUI{ThemeMgr: theme.NewThemeManager()}
	appUI.Settings = settings.NewSettingsManager(nil, nil)
	appUI.UsageMgr = usage.NewUsageManager(t.TempDir(), nil)
	appUI.UsageMgr.RecordTurn("s1", "Task 1", "gemini-4-hydrogen-medium", "Antigravity (Google)", 136914, 53257, 52000, 190171, 0.01, 60000)
	appUI.UsageMgr.RecordTurn("s2", "Task 2", "glm-5.4", "Zhipu Kantor", 6608, 2570, 2500, 9178, 0.001, 40000)
	appUI.Settings.UsageTimeRange = "7d"
	return appUI, appUI.ThemeMgr.Colors()
}

// renderUsageAt renders the Usage tab inside the same content lane chain
// as the real settings screen (padding + centered MaxWidth lane).
func renderUsageAt(t *testing.T, appUI *AppUI, tc theme.ThemeColors, w, h int) *ui.Tester {
	t.Helper()
	return ui.NewTesterWith(func(c *ui.Context) {
		ui.Column(c).FillWidth().Padding(22, 32, 36, 32).AlignItems(ui.Center).Children(func() {
			ui.Column(c).FillWidth().MaxWidth(1040).Gap(18).Children(func() {
				appUI.renderSettingsTabUsage(c, tc, appUI.Settings)
			})
		})
	}, w, h, ui.TesterOptions{Dark: true})
}

// mustFind returns the rect of the label s, exactly as rendered.
func mustFind(t *testing.T, tester *ui.Tester, s string) ui.Rect {
	t.Helper()
	r, ok := tester.Find(s)
	if !ok {
		t.Fatalf("label %q is not rendered", s)
	}
	return r
}

// near reports whether a and b differ by less than a pixel.
func near(a, b float32) bool { return a-b < 1 && b-a < 1 }

// TestRenderSettingsTabUsageKpiGrid locks in the KPI grid: the six cards
// wrap into rows of three inside the lane instead of overflowing it.
func TestRenderSettingsTabUsageKpiGrid(t *testing.T) {
	appUI, tc := newUsageLayoutApp(t)
	kpis := []string{"INPUT TOKENS", "OUTPUT TOKENS", "CACHED TOKENS", "CACHE HIT RATE", "TOTAL USAGE", "OUTPUT TPS"}

	check := func(t *testing.T, w int, rects []ui.Rect) {
		t.Helper()
		for i, title := range kpis {
			r := rects[i]
			if r.H > 22 {
				t.Errorf("%q title wraps onto several lines (height %.0f)", title, r.H)
			}
			if r.X+r.W > float32(w)-32+0.5 {
				t.Errorf("%q overflows the content pane (right edge %.0f)", title, r.X+r.W)
			}
		}
	}

	t.Run("1440 window", func(t *testing.T) {
		tester := renderUsageAt(t, appUI, tc, 1440, 900)
		rects := make([]ui.Rect, len(kpis))
		for i, title := range kpis {
			rects[i] = mustFind(t, tester, title)
		}
		check(t, 1440, rects)
		for i := 1; i < len(kpis); i++ {
			if i%3 == 0 {
				continue
			}
			if rects[i].X <= rects[i-1].X {
				t.Errorf("%q should sit to the right of %q", kpis[i], kpis[i-1])
			}
			if !near(rects[i].Y, rects[i-1].Y) {
				t.Errorf("%q should share a row with %q", kpis[i], kpis[i-1])
			}
		}
		if near(rects[3].Y, rects[0].Y) {
			t.Errorf("cards should wrap after three, but the fourth continues the row")
		}
		if !near(rects[3].X, rects[0].X) {
			t.Errorf("second row should start under the first (x %.0f vs %.0f)", rects[3].X, rects[0].X)
		}
	})

	t.Run("900 window", func(t *testing.T) {
		tester := renderUsageAt(t, appUI, tc, 900, 700)
		rects := make([]ui.Rect, len(kpis))
		for i, title := range kpis {
			rects[i] = mustFind(t, tester, title)
		}
		check(t, 900, rects)
	})
}

// TestRenderSettingsTabUsageTable locks in the breakdown table: model and
// provider names stay on one line, and every value sits under its header.
func TestRenderSettingsTabUsageTable(t *testing.T) {
	appUI, tc := newUsageLayoutApp(t)
	for _, group := range []string{"model", "provider"} {
		appUI.Settings.UsageGroupBy = group
		tester := renderUsageAt(t, appUI, tc, 1440, 900)

		// UsageManager canonicalizes provider names, so take the rendered
		// names from the query result instead of the raw fixture strings.
		sum := appUI.UsageMgr.Query(usage.QueryOptions{TimeRange: appUI.Settings.UsageTimeRange})
		names := []string{sum.ByModel[0].Provider}
		if group == "model" {
			names = append(names, sum.ByModel[0].Model, sum.ByModel[1].Model)
		} else {
			names = append(names, sum.ByProvider[0].Provider, sum.ByProvider[1].Provider)
		}
		for _, name := range names {
			if r := mustFind(t, tester, name); r.H > 24 {
				t.Errorf("[%s] %q wraps onto several lines (height %.0f)", group, name, r.H)
			}
		}

		for _, col := range []struct{ head, value string }{
			{"INPUT", "136,914"},
			{"OUTPUT", "53,257"},
			{"TOTAL", "190,171"},
		} {
			head, value := mustFind(t, tester, col.head), mustFind(t, tester, col.value)
			if !near(head.X+head.W, value.X+value.W) {
				t.Errorf("[%s] %q (right edge %.0f) does not line up under %q (right edge %.0f)",
					group, col.value, value.X+value.W, col.head, head.X+head.W)
			}
		}
	}
}
