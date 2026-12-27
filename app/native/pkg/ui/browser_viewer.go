package ui

// browser_viewer.go provides the dual-mode Browser Automation & Viewer UI:
//   - Docked in the right drawer (RightTabBrowser) by default for side-by-side testing
//   - Popped out into a dedicated mygo.Window for full-size desktop/responsive testing
// Both views share the same toolbar, viewport presets, diagnostics panel,
// element picker, and live BrowserUse event synchronization.

import (
	"context"
	"encoding/json"
	"fmt"
	"net"
	"os"
	"path/filepath"
	"sort"
	"strconv"
	"strings"
	"sync"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/egoist/mygo/ui/markdown"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
	"github.com/hasdev/forge-ade/app/native/pkg/icons"
	"github.com/hasdev/forge-ade/app/native/pkg/theme"
	"github.com/hasdev/forge-ade/core/browseruse"
)

type browserDiagItem struct {
	Kind   string `json:"kind"`
	Detail string `json:"detail"`
}

// normalizeBrowserAddress normalizes user-entered URLs including local dev servers
// (localhost:3000, 127.0.0.1:5173, bare domains, or search queries).
func normalizeBrowserAddress(raw string) string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return ""
	}
	if strings.Contains(raw, "://") || strings.HasPrefix(raw, "about:") || strings.HasPrefix(raw, "data:") || strings.HasPrefix(raw, "file:") {
		return raw
	}
	if strings.HasPrefix(raw, "localhost") || strings.HasPrefix(raw, "127.0.0.1") || strings.HasPrefix(raw, "[::1]") || strings.HasPrefix(raw, "0.0.0.0") {
		return "http://" + raw
	}
	if i := strings.Index(raw, ":"); i > 0 && !strings.Contains(raw[:i], "/") {
		if _, err := strconv.Atoi(strings.TrimSuffix(raw[i+1:], "/")); err == nil {
			return "http://" + raw
		}
	}
	if strings.Contains(raw, " ") || !strings.Contains(raw, ".") {
		return "https://duckduckgo.com/?q=" + strings.ReplaceAll(raw, " ", "+")
	}
	return "https://" + raw
}

func (a *AppUI) isBrowserPopoutActive() bool {
	return a != nil && a.BrowserPopoutWin != nil && !a.BrowserPopoutWin.IsDestroyed()
}

func (a *AppUI) activeBrowserWebView() *mygo.WebView {
	if a.isBrowserPopoutActive() && a.BrowserPopoutWebView != nil && !a.BrowserPopoutWebView.IsDestroyed() {
		return a.BrowserPopoutWebView
	}
	if a.BrowserWebView != nil && !a.BrowserWebView.IsDestroyed() {
		return a.BrowserWebView
	}
	return nil
}

// handleBrowserEvent syncs Engine.BrowserUse automation events to the live UI
// viewer (either popped-out window or right drawer when BrowserAutoFollow is enabled).
func (a *AppUI) handleBrowserEvent(event string, data map[string]any) {
	if a == nil || event != "browser:status" || data == nil {
		return
	}
	state, _ := data["state"].(string)
	url, _ := data["url"].(string)
	a.runOnUI(func() {
		a.BrowserStatusState = state
		a.BrowserAgentActive = state == "running" || state == "navigated"
		if url != "" && !strings.HasPrefix(url, "data:") {
			a.BrowserURLCurrent = url
			a.BrowserURLInput = url
			if a.BrowserAutoFollow {
				if a.isBrowserPopoutActive() {
					if a.BrowserPopoutWebView != nil && !a.BrowserPopoutWebView.IsDestroyed() && a.BrowserPopoutWebView.Page().URL() != url {
						_ = a.BrowserPopoutWebView.Page().LoadURL(url)
					}
				} else if a.Window != nil {
					a.pickDrawerPaneSingleton(RightTabBrowser, "Browser")
					a.openBrowserTab(url)
				}
			}
		}
		if a.BrowserPopoutWin != nil && !a.BrowserPopoutWin.IsDestroyed() {
			a.BrowserPopoutWin.Invalidate()
		}
		a.invalidateUI()
	})
}

// openBrowserTab creates the native web view (singleton) and activates the Browser drawer tab.
func (a *AppUI) openBrowserTab(startURL string) {
	if a.isBrowserPopoutActive() {
		if startURL != "" {
			a.navigateWebView(a.BrowserPopoutWebView, startURL)
		}
		a.BrowserPopoutWin.Show()
		a.BrowserPopoutWin.Focus()
		return
	}
	if a.BrowserWebView != nil && !a.BrowserWebView.IsDestroyed() {
		a.RightDrawerTab = RightTabBrowser
		a.ShowRightDrawer = true
		if startURL != "" {
			norm := normalizeBrowserAddress(startURL)
			if norm != "" && a.BrowserWebView.Page().URL() != norm {
				a.navigateBrowser(norm)
			}
		}
		return
	}
	if a.Window == nil || !mygo.WebViewAvailable() {
		if a.Window != nil {
			a.Window.Invalidate()
		}
		return
	}
	target := normalizeBrowserAddress(startURL)
	wv, err := a.Window.NewWebView(mygo.WebViewOptions{URL: target})
	if err != nil {
		return
	}
	a.BrowserWebView = wv
	if target != "" {
		a.BrowserURLCurrent = target
		a.BrowserURLInput = target
	}
	if a.BrowserZoom <= 0 {
		a.BrowserZoom = 1.0
	}
	a.RightDrawerTab = RightTabBrowser
	a.ShowRightDrawer = true
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// closeBrowserTab destroys the docked web view and leaves the tab.
func (a *AppUI) closeBrowserTab() {
	if a.BrowserWebView != nil && !a.BrowserWebView.IsDestroyed() {
		a.BrowserWebView.Destroy()
	}
	a.BrowserWebView = nil
	if a.RightDrawerTab == RightTabBrowser {
		a.RightDrawerTab = RightTabChanges
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
}

// openBrowserPopout detaches/opens the browser viewer into a dedicated testing window.
func (a *AppUI) openBrowserPopout(startURL string) {
	target := normalizeBrowserAddress(startURL)
	if target == "" {
		target = normalizeBrowserAddress(a.BrowserURLCurrent)
	}
	if target == "" {
		target = normalizeBrowserAddress(a.BrowserURLInput)
	}

	if a.isBrowserPopoutActive() {
		if target != "" && a.BrowserPopoutWebView != nil && !a.BrowserPopoutWebView.IsDestroyed() {
			a.navigateWebView(a.BrowserPopoutWebView, target)
		}
		a.BrowserPopoutWin.Show()
		a.BrowserPopoutWin.Focus()
		return
	}

	if !mygo.WebViewAvailable() {
		a.queueToast(ui.Toast{Title: "WebView Unavailable", Description: "Native WebView is not available on this runtime.", Type: "error"})
		return
	}

	w, h := 1280, 820
	switch a.BrowserViewportMode {
	case "mobile":
		w, h = 430, 880
	case "mobile-landscape":
		w, h = 884, 490
	}

	win := mygo.NewWindow(mygo.WindowOptions{
		Title:     "ForgeADE Browser Automation",
		Width:     w,
		Height:    h,
		MinWidth:  380,
		MinHeight: 420,
		Content:   ui.View(a.renderBrowserPopoutWindow),
	})

	wv, err := win.NewWebView(mygo.WebViewOptions{URL: target})
	if err != nil {
		win.Close()
		a.queueToast(ui.Toast{Title: "Pop-out Failed", Description: err.Error(), Type: "error"})
		return
	}

	// Tear down the docked webview so only one live webview owns the drawer slot.
	if a.BrowserWebView != nil && !a.BrowserWebView.IsDestroyed() {
		a.BrowserWebView.Destroy()
		a.BrowserWebView = nil
	}

	a.BrowserPopoutWin = win
	a.BrowserPopoutWebView = wv
	if target != "" {
		a.BrowserURLCurrent = target
		a.BrowserURLInput = target
	}
	if a.BrowserZoom <= 0 {
		a.BrowserZoom = 1.0
	}

	win.OnClosed(func() {
		a.runOnUI(func() {
			if a.BrowserPopoutWebView != nil && !a.BrowserPopoutWebView.IsDestroyed() {
				if cur := a.BrowserPopoutWebView.Page().URL(); cur != "" {
					a.BrowserURLCurrent = cur
					a.BrowserURLInput = cur
				}
			}
			a.BrowserPopoutWebView = nil
			a.BrowserPopoutWin = nil
			a.invalidateUI()
		})
	})

	a.invalidateUI()
}

// dockBrowserFromPopout closes the dedicated pop-out window and restores the
// browser back into the right drawer at the latest URL.
func (a *AppUI) dockBrowserFromPopout() {
	url := a.BrowserURLCurrent
	if a.BrowserPopoutWebView != nil && !a.BrowserPopoutWebView.IsDestroyed() {
		if cur := a.BrowserPopoutWebView.Page().URL(); cur != "" {
			url = cur
		}
	}
	a.closeBrowserPopout()
	a.pickDrawerPaneSingleton(RightTabBrowser, "Browser")
	a.openBrowserTab(url)
}

func (a *AppUI) closeBrowserPopout() {
	if a == nil {
		return
	}
	if a.BrowserPopoutWebView != nil && !a.BrowserPopoutWebView.IsDestroyed() {
		a.BrowserPopoutWebView.Destroy()
	}
	a.BrowserPopoutWebView = nil
	if a.BrowserPopoutWin != nil && !a.BrowserPopoutWin.IsDestroyed() {
		a.BrowserPopoutWin.Close()
	}
	a.BrowserPopoutWin = nil
}

func (a *AppUI) navigateWebView(wv *mygo.WebView, raw string) {
	if wv == nil || wv.IsDestroyed() {
		return
	}
	norm := normalizeBrowserAddress(raw)
	if norm == "" {
		return
	}
	if err := wv.Page().LoadURL(norm); err == nil {
		a.BrowserURLCurrent = norm
		a.BrowserURLInput = norm
	}
	if a.Window != nil {
		a.Window.Invalidate()
	}
	if a.BrowserPopoutWin != nil && !a.BrowserPopoutWin.IsDestroyed() {
		a.BrowserPopoutWin.Invalidate()
	}
}

// navigateBrowser loads a URL in whichever browser view is currently active.
func (a *AppUI) navigateBrowser(raw string) {
	a.navigateWebView(a.activeBrowserWebView(), raw)
}

func (a *AppUI) syncBrowserPopoutViewportSize() {
	if !a.isBrowserPopoutActive() {
		return
	}
	switch a.BrowserViewportMode {
	case "mobile":
		a.BrowserPopoutWin.SetSize(430, 880)
	case "mobile-landscape":
		a.BrowserPopoutWin.SetSize(884, 490)
	case "desktop", "auto":
		a.BrowserPopoutWin.SetSize(1280, 820)
	}
}

func (a *AppUI) cycleBrowserViewportMode() {
	switch a.BrowserViewportMode {
	case "", "auto":
		a.BrowserViewportMode = "desktop"
	case "desktop":
		a.BrowserViewportMode = "mobile"
	case "mobile":
		a.BrowserViewportMode = "mobile-landscape"
	default:
		a.BrowserViewportMode = "auto"
	}
	a.syncBrowserPopoutViewportSize()
}

func (a *AppUI) rotateBrowserViewport() {
	if a.BrowserViewportMode == "mobile-landscape" {
		a.BrowserViewportMode = "mobile"
	} else {
		a.BrowserViewportMode = "mobile-landscape"
	}
	a.syncBrowserPopoutViewportSize()
}

func (a *AppUI) browserViewportLabel() string {
	switch a.BrowserViewportMode {
	case "desktop":
		return "1280×800"
	case "mobile":
		return "390×844"
	case "mobile-landscape":
		return "844×390"
	default:
		return "Auto"
	}
}

func (a *AppUI) refreshBrowserDiagnostics(wv *mygo.WebView, clear bool) {
	if a.BrowserDiagBusy {
		return
	}
	a.BrowserDiagBusy = true
	go func() {
		var rawDiag map[string]any
		if a.Engine != nil && a.Engine.BrowserUse != nil {
			st := a.Engine.BrowserUse.Status()
			if running, _ := st["running"].(bool); running {
				ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
				rawDiag, _ = a.Engine.BrowserUse.Diagnostics(ctx, clear)
				cancel()
			}
		}
		if rawDiag == nil && wv != nil && !wv.IsDestroyed() {
			ctx, cancel := context.WithTimeout(context.Background(), 2*time.Second)
			val, err := wv.Page().EvalContext(ctx, fmt.Sprintf(`
				const d = window.__forgeDiagnostics || {consoleErrors:[],consoleWarnings:[],pageErrors:[],networkErrors:[]};
				const out = {consoleErrors:d.consoleErrors.slice(),pageErrors:d.pageErrors.slice(),networkErrors:d.networkErrors.slice()};
				if (%t && window.__forgeDiagnostics) { d.consoleErrors.length=0; d.pageErrors.length=0; d.networkErrors.length=0; }
				return out;
			`, clear))
			cancel()
			if err == nil {
				if m, ok := val.(map[string]any); ok {
					rawDiag = m
				}
			}
		}

		var items []browserDiagItem
		collect := func(kind string, key string) {
			if rawDiag == nil {
				return
			}
			arr, _ := rawDiag[key].([]any)
			for _, entry := range arr {
				m, _ := entry.(map[string]any)
				if m == nil {
					continue
				}
				detail, _ := m["msg"].(string)
				if detail == "" {
					method, _ := m["method"].(string)
					u, _ := m["url"].(string)
					if st, ok := m["status"].(float64); ok && st > 0 {
						detail = fmt.Sprintf("%s %s (HTTP %.0f)", method, u, st)
					} else if errMsg, _ := m["error"].(string); errMsg != "" {
						detail = fmt.Sprintf("%s %s (%s)", method, u, errMsg)
					}
				}
				if detail != "" {
					items = append(items, browserDiagItem{Kind: kind, Detail: detail})
				}
			}
		}
		collect("console", "consoleErrors")
		collect("page", "pageErrors")
		collect("network", "networkErrors")

		a.runOnUI(func() {
			a.BrowserDiagBusy = false
			a.BrowserDiagItems = items
			a.BrowserDiagErrorCount = len(items)
			if a.BrowserPopoutWin != nil && !a.BrowserPopoutWin.IsDestroyed() {
				a.BrowserPopoutWin.Invalidate()
			}
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) toggleBrowserRuler(wv *mygo.WebView) {
	if wv == nil || wv.IsDestroyed() {
		return
	}
	a.BrowserRulerActive = !a.BrowserRulerActive
	active := a.BrowserRulerActive
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 3*time.Second)
		defer cancel()
		if !active {
			_, _ = wv.Page().EvalContext(ctx, `(() => {
				const el = document.getElementById('__forgeade_ruler_overlay');
				if (el) el.remove();
				window.__forgeadeRulerSelection = null;
			})()`)
			return
		}
		_, _ = wv.Page().EvalContext(ctx, `(() => {
			if (document.getElementById('__forgeade_ruler_overlay')) return;
			const root = document.createElement('div');
			root.id = '__forgeade_ruler_overlay';
			root.style.cssText = 'position:fixed;inset:0;z-index:2147483647;cursor:crosshair;user-select:none;';
			const hx = document.createElement('div');
			hx.style.cssText = 'position:fixed;left:0;right:0;height:1px;background:rgba(59,158,255,0.75);pointer-events:none;';
			const vy = document.createElement('div');
			vy.style.cssText = 'position:fixed;top:0;bottom:0;width:1px;background:rgba(59,158,255,0.75);pointer-events:none;';
			const box = document.createElement('div');
			box.style.cssText = 'position:fixed;border:1.5px dashed #3b9eff;background:rgba(59,158,255,0.12);pointer-events:none;display:none;';
			const badge = document.createElement('div');
			badge.style.cssText = 'position:fixed;padding:3px 7px;border-radius:5px;background:#0f1011;color:#e5e5e6;border:1px solid #38393a;font:600 11px/1.3 ui-monospace,monospace;pointer-events:none;';
			root.append(hx, vy, box, badge);
			document.documentElement.appendChild(root);
			let start = null;
			const upd = (x, y) => {
				hx.style.top = y + 'px';
				vy.style.left = x + 'px';
				if (start) {
					const rx = Math.min(start.x, x), ry = Math.min(start.y, y);
					const rw = Math.abs(x - start.x), rh = Math.abs(y - start.y);
					box.style.display = 'block';
					box.style.left = rx + 'px'; box.style.top = ry + 'px';
					box.style.width = rw + 'px'; box.style.height = rh + 'px';
					badge.textContent = rw + 'x' + rh + 'px @ (' + rx + ',' + ry + ')';
					window.__forgeadeRulerSelection = { x: rx, y: ry, w: rw, h: rh };
				} else {
					badge.textContent = x + ', ' + y + 'px (drag to measure)';
				}
				badge.style.left = Math.min(x + 12, window.innerWidth - 180) + 'px';
				badge.style.top = Math.min(y + 12, window.innerHeight - 32) + 'px';
			};
			root.addEventListener('mousemove', e => upd(Math.round(e.clientX), Math.round(e.clientY)));
			root.addEventListener('mousedown', e => { start = { x: Math.round(e.clientX), y: Math.round(e.clientY) }; upd(start.x, start.y); });
			root.addEventListener('mouseup', () => { start = null; });
		})()`)
	}()
}

func (a *AppUI) triggerBrowserAnnotate(wv *mygo.WebView) {
	if a.BrowserAnnotateBusy || wv == nil || wv.IsDestroyed() {
		return
	}
	a.BrowserAnnotateBusy = true
	pageURL := wv.Page().URL()
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
		defer cancel()
		rulerNote := ""
		if raw, evalErr := wv.Page().EvalContext(ctx, `return window.__forgeadeRulerSelection ? JSON.stringify(window.__forgeadeRulerSelection) : ''`); evalErr == nil && raw != nil {
			if s := strings.TrimSpace(fmt.Sprintf("%v", raw)); s != "" && s != "<nil>" {
				rulerNote = "\nRuler measurement: " + s
			}
		}
		png, err := (&mygoNativePage{wv: wv}).ScreenshotPNG(ctx)
		a.runOnUI(func() {
			a.BrowserAnnotateBusy = false
			if err != nil || len(png) == 0 {
				a.queueToast(ui.Toast{Title: "Annotate Failed", Description: "Could not capture page screenshot.", Type: "warning"})
				a.invalidateUI()
				return
			}
			if a.Agent != nil {
				if path, saveErr := a.Agent.SavePastedImage(png); saveErr == nil {
					a.Agent.AttachFile(path)
				}
				a.Agent.AddContextSnippet("Browser Page", fmt.Sprintf("URL: %s%s\n(Annotated screenshot attached)", pageURL, rulerNote))
				a.setComposerExpanded(true)
			}
			a.queueToast(ui.Toast{Title: "Page Annotated", Description: "Screenshot & URL attached to agent composer.", Type: "success"})
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) triggerBrowserElementPick() {
	if a.BrowserPickBusy {
		return
	}
	if a.Engine == nil || a.Engine.BrowserUse == nil {
		a.queueToast(ui.Toast{Title: "Picker Unavailable", Description: "Browser engine is not initialized.", Type: "warning"})
		return
	}
	a.BrowserPickBusy = true
	a.queueToast(ui.Toast{Title: "Pick Element", Description: "Click any element in the active agent browser view...", Type: "info"})
	go func() {
		ctx, cancel := context.WithTimeout(context.Background(), 35*time.Second)
		res, err := a.Engine.BrowserUse.PickElement(ctx)
		cancel()
		a.runOnUI(func() {
			a.BrowserPickBusy = false
			if err != nil {
				a.queueToast(ui.Toast{Title: "Element Pick Cancelled", Description: err.Error(), Type: "warning"})
				a.invalidateUI()
				return
			}
			var picked struct {
				Selector  string `json:"selector"`
				Tag       string `json:"tag"`
				Text      string `json:"text"`
				Cancelled bool   `json:"cancelled"`
			}
			if raw, ok := res["picked"].(json.RawMessage); ok {
				_ = json.Unmarshal(raw, &picked)
			}
			if picked.Cancelled || picked.Selector == "" {
				a.invalidateUI()
				return
			}
			snippet := fmt.Sprintf("[Browser Element: `%s`", picked.Selector)
			if picked.Text != "" {
				snippet += fmt.Sprintf(" %q", picked.Text)
			}
			snippet += "]"
			if a.Agent != nil {
				if strings.TrimSpace(a.Agent.InputText) == "" {
					a.Agent.InputText = snippet + " "
				} else {
					a.Agent.InputText += "\n" + snippet + " "
				}
			}
			a.queueToast(ui.Toast{Title: "Element Picked", Description: picked.Selector, Type: "success"})
			a.invalidateUI()
		})
	}()
}

func (a *AppUI) renderBrowserPopoutWindow(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	c.SetTheme(a.ThemeMgr.ActiveTheme())
	c.Root().Background(tc.Canvas)
	ui.Column(c).Fill().Background(tc.Canvas).Children(func() {
		if a.BrowserPopoutWebView == nil || a.BrowserPopoutWebView.IsDestroyed() {
			ui.Column(c).Grow(1).Center().Gap(10).Padding(20).Children(func() {
				ui.Icon(c, icons.TablerWorld).Width(32).Height(32).TextColor(tc.IconMuted)
				ui.Text(c, "Browser window unavailable").FontSize(13).FontWeight(600).TextColor(tc.TextMuted)
				if ContrastCTA(c, tc, "Dock Back to Drawer").Clicked() {
					a.dockBrowserFromPopout()
				}
			})
			return
		}
		a.renderBrowserAutomationView(c, tc, a.BrowserPopoutWebView, true)
	})
}

// renderBrowserPane draws the right-drawer browser tab (docked mode or pop-out status).
func (a *AppUI) renderBrowserPane(c *ui.Context) {
	tc := a.ThemeMgr.Colors()
	if a.isBrowserPopoutActive() {
		ui.Column(c).Grow(1).Center().Gap(12).Padding(20).Children(func() {
			ui.Icon(c, icons.TablerExternalLink).Width(32).Height(32).TextColor(tc.Accent)
			ui.Text(c, "Browser open in separate window").FontSize(13).FontWeight(600).TextColor(tc.Text)
			if a.BrowserURLCurrent != "" {
				ui.Text(c, a.BrowserURLCurrent).FontSize(11).Font(theme.FontMono).TextColor(tc.TextMuted).SingleLine().MaxWidth(280)
			}
			ui.Text(c, "Full-width frontend testing window is active. Dock back anytime to view side-by-side.").FontSize(11.5).TextColor(tc.TextMuted).MaxWidth(260)
			ui.Row(c).Gap(8).Children(func() {
				if ContrastCTA(c, tc, "Dock Back Here").Clicked() {
					a.dockBrowserFromPopout()
				}
				if ui.Button(c, "Focus Window").Clicked() {
					a.BrowserPopoutWin.Show()
					a.BrowserPopoutWin.Focus()
				}
			})
		})
		return
	}

	if a.BrowserWebView == nil || a.BrowserWebView.IsDestroyed() {
		ui.Column(c).Grow(1).Center().Gap(10).Padding(20).Children(func() {
			ui.Icon(c, icons.TablerWorld).Width(32).Height(32).TextColor(tc.IconMuted)
			ui.Text(c, "Browser automation & preview").FontSize(13).FontWeight(600).TextColor(tc.TextMuted)
			ui.Text(c, "Inspect frontend apps side-by-side in this drawer or pop out to a full testing window.").FontSize(12).TextColor(tc.TextMuted).MaxWidth(250)
			ui.Row(c).Gap(8).Children(func() {
				if ContrastCTA(c, tc, "Open in Drawer").Clicked() {
					a.openBrowserTab("")
				}
				if ui.Button(c, "Open in Window").Clicked() {
					a.openBrowserPopout("")
				}
			})
		})
		return
	}

	a.renderBrowserAutomationView(c, tc, a.BrowserWebView, false)
}

func (a *AppUI) renderBrowserAutomationView(c *ui.Context, tc theme.ThemeColors, wv *mygo.WebView, isPopout bool) {
	page := wv.Page()

	if cur := page.URL(); cur != "" && cur != a.BrowserURLCurrent {
		a.BrowserURLCurrent = cur
		if a.BrowserURLInput != cur {
			a.BrowserURLInput = cur
		}
	}
	canGoBack := page.CanGoBack()
	canGoForward := page.CanGoForward()

	// Row 1: Navigation + URL bar + Zoom + Close
	ui.Row(c).Height(36).Padding(0, 8).Gap(5).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
		backBtn := IconButton(c, tc, icons.TablerArrowLeft, 13)
		if canGoBack {
			if backBtn.Clicked() {
				page.GoBack()
			}
		} else {
			backBtn.Tooltip("No previous page")
		}
		fwdBtn := IconButton(c, tc, icons.TablerArrowRight, 13)
		if canGoForward {
			if fwdBtn.Clicked() {
				page.GoForward()
			}
		} else {
			fwdBtn.Tooltip("No next page")
		}
		if IconButton(c, tc, icons.TablerRefresh, 13).Tooltip("Reload").Clicked() {
			page.Reload()
		}
		urlBox := ui.Row(c).Height(26).Radius(6).Padding(0, 8).Gap(6).AlignItems(ui.Center).
			Background(tc.Surface).BorderWidth(1).BorderColor(tc.Border).Grow(1)
		urlBox.Children(func() {
			ui.Icon(c, icons.TablerLock).Width(11).Height(11).TextColor(tc.IconMuted)
			urlIn := ui.TextInputBase(c, &a.BrowserURLInput).Placeholder("localhost:3000 or https://...").Grow(1)
			if urlIn.Submitted() {
				a.navigateWebView(wv, a.BrowserURLInput)
			}
		})
		if IconButton(c, tc, icons.TablerZoomOut, 13).Tooltip("Zoom out").Clicked() {
			a.BrowserZoom = clampZoom(a.BrowserZoom - 0.1)
			page.SetZoomFactor(a.BrowserZoom)
		}
		if IconButton(c, tc, icons.TablerZoomIn, 13).Tooltip("Zoom in").Clicked() {
			a.BrowserZoom = clampZoom(a.BrowserZoom + 0.1)
			page.SetZoomFactor(a.BrowserZoom)
		}
		if !isPopout {
			close := IconButton(c, tc, icons.TablerX, 13)
			close.ContextMenu(func(m *ui.Menu) {
				if m.Item("Close browser tab").Chosen() {
					a.closeBrowserTab()
				}
			})
			if close.Clicked() {
				a.closeBrowserTab()
			}
		}
	})

	// Row 2: Browser Automation Toolbar (Agent sync, Viewport, Diagnostics, Picker, Pop-out/Dock)
	ui.Row(c).Height(30).Padding(0, 8).Gap(6).AlignItems(ui.Center).
		Background(tc.Surface).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
		if a.BrowserAgentActive {
			Badge(c, tc, "AGENT", tc.Accent)
		} else {
			Badge(c, tc, "READY", tc.TextMuted)
		}

		followPill := a.browserMiniPill(c, tc, "br-follow", icons.TablerEye, "Follow", a.BrowserAutoFollow)
		followPill.Tooltip("Automatically sync when the agent opens or navigates pages")
		if followPill.Clicked() {
			a.BrowserAutoFollow = !a.BrowserAutoFollow
		}

		isMobileVP := a.BrowserViewportMode == "mobile" || a.BrowserViewportMode == "mobile-landscape"
		vpPill := a.browserMiniPill(c, tc, "br-vp", icons.TablerColumns, a.browserViewportLabel(), isMobileVP)
		vpPill.Tooltip("Switch viewport preset (Auto / Desktop 1280×800 / Mobile 390×844 / Landscape 844×390)")
		if vpPill.Clicked() {
			a.cycleBrowserViewportMode()
		}

		rotPill := a.browserMiniPill(c, tc, "br-rotate", icons.TablerRotate, "Rotate", a.BrowserViewportMode == "mobile-landscape")
		rotPill.Tooltip("Rotate viewport between Portrait (390×844) and Landscape (844×390)")
		if rotPill.Clicked() {
			a.rotateBrowserViewport()
		}

		diagLabel := fmt.Sprintf("%d err", a.BrowserDiagErrorCount)
		diagPill := a.browserMiniPill(c, tc, "br-diag", icons.TablerBug, diagLabel, a.BrowserDiagOpen || a.BrowserDiagErrorCount > 0)
		diagPill.Tooltip("Toggle console & network diagnostics")
		if diagPill.Clicked() {
			a.BrowserDiagOpen = !a.BrowserDiagOpen
			if a.BrowserDiagOpen {
				a.refreshBrowserDiagnostics(wv, false)
			}
		}

		pickLabel := "Pick"
		if a.BrowserPickBusy {
			pickLabel = "Picking..."
		}
		pickPill := a.browserMiniPill(c, tc, "br-pick", icons.TablerHand, pickLabel, a.BrowserPickBusy)
		pickPill.Tooltip("Pick an element from the active agent browser and insert into chat")
		if pickPill.Clicked() {
			a.triggerBrowserElementPick()
		}

		annLabel := "Annotate"
		if a.BrowserAnnotateBusy {
			annLabel = "Capturing..."
		}
		annPill := a.browserMiniPill(c, tc, "br-annotate", icons.TablerPencil, annLabel, a.BrowserAnnotateBusy)
		annPill.Tooltip("Capture page screenshot & attach annotation context to agent")
		if annPill.Clicked() {
			a.triggerBrowserAnnotate(wv)
		}

		rulerPill := a.browserMiniPill(c, tc, "br-ruler", icons.TablerSquare, "Ruler", a.BrowserRulerActive)
		rulerPill.Tooltip("Toggle interactive pixel ruler & guide overlay")
		if rulerPill.Clicked() {
			a.toggleBrowserRuler(wv)
		}

		ui.Box(c).Grow(1)

		if isPopout {
			dockPill := a.browserMiniPill(c, tc, "br-dock", icons.TablerArrowsMinimize, "Dock", true)
			dockPill.Tooltip("Dock browser back into the right drawer")
			if dockPill.Clicked() {
				a.dockBrowserFromPopout()
			}
		} else {
			popPill := a.browserMiniPill(c, tc, "br-pop", icons.TablerExternalLink, "Window", false)
			popPill.Tooltip("Pop out browser into a dedicated testing window")
			if popPill.Clicked() {
				a.openBrowserPopout("")
			}
		}
	})

	if a.BrowserDiagOpen {
		a.renderBrowserDiagnosticsPanel(c, tc, wv)
	}

	if a.BrowserURLCurrent == "" || a.BrowserURLCurrent == "about:blank" {
		a.renderBrowserStartPage(c, tc, wv)
		return
	}

	// Viewport container
	switch a.BrowserViewportMode {
	case "mobile":
		ui.Row(c).Grow(1).FillWidth().Justify(ui.Center).Background(tc.Canvas).Children(func() {
			ui.Column(c).Width(390).FillHeight().BorderWidth(0, 1, 0, 1).BorderColor(tc.Border).Children(func() {
				ui.WebView(c, wv).Fill()
			})
		})
	case "mobile-landscape":
		ui.ScrollHorizontal(c).Grow(1).Fill().Background(tc.Canvas).Children(func() {
			ui.Row(c).Fill().Justify(ui.Center).AlignItems(ui.Center).Children(func() {
				ui.Column(c).Width(844).Height(390).BorderWidth(1).BorderColor(tc.Border).Children(func() {
					ui.WebView(c, wv).Fill()
				})
			})
		})
	default:
		ui.WebView(c, wv).Fill()
	}
}

func (a *AppUI) browserMiniPill(c *ui.Context, tc theme.ThemeColors, key string, icon *ui.SVG, label string, active bool) ui.Element {
	bg := tc.Canvas
	bdr := tc.Border
	fg := tc.TextMuted
	if active {
		bg = tc.Accent.Alpha(0.14)
		bdr = tc.Accent.Alpha(0.4)
		fg = tc.Accent
	}
	pill := ui.Row(c.Key(key)).Height(20).Radius(5).Padding(0, 6).Gap(4).AlignItems(ui.Center).
		Background(bg).BorderWidth(1).BorderColor(bdr).Cursor(ui.CursorPointer)
	pill.Children(func() {
		if icon != nil {
			ui.Icon(c, icon).Width(11).Height(11).TextColor(fg)
		}
		ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(fg)
	})
	return pill
}

func (a *AppUI) discoverLocalDevServers() []int {
	if a.devPortsCheckedAt.IsZero() || time.Since(a.devPortsCheckedAt) > 3*time.Second {
		a.devPortsCheckedAt = time.Now()
		go func() {
			candidates := []int{3000, 3001, 4173, 5173, 5174, 8000, 8080, 8888, 9000}
			type res struct {
				port int
				open bool
			}
			ch := make(chan res, len(candidates))
			for _, p := range candidates {
				go func(port int) {
					conn, err := net.DialTimeout("tcp", fmt.Sprintf("127.0.0.1:%d", port), 60*time.Millisecond)
					if err == nil {
						_ = conn.Close()
						ch <- res{port: port, open: true}
						return
					}
					ch <- res{port: port, open: false}
				}(p)
			}
			var open []int
			for range candidates {
				r := <-ch
				if r.open {
					open = append(open, r.port)
				}
			}
			sort.Ints(open)
			a.runOnUI(func() {
				a.devPortsCache = open
				a.invalidateUI()
			})
		}()
	}
	return a.devPortsCache
}

func (a *AppUI) renderBrowserStartPage(c *ui.Context, tc theme.ThemeColors, wv *mygo.WebView) {
	ports := a.discoverLocalDevServers()
	ui.Scroll(c.Key("browser-start-page")).Grow(1).Fill().Background(tc.Canvas).Padding(24).Children(func() {
		ui.Column(c).MaxWidth(420).Gap(14).Children(func() {
			ui.Row(c).Gap(8).AlignItems(ui.Center).Children(func() {
				ui.Icon(c, icons.TablerWorld).Width(18).Height(18).TextColor(tc.Accent)
				ui.Text(c, "Browser Start Page").FontSize(14).FontWeight(600).TextColor(tc.Text)
			})
			ui.Text(c, "Enter a URL above or pick a detected local dev server.").FontSize(11.5).TextColor(tc.TextMuted)

			ui.Column(c).Gap(6).Children(func() {
				ui.Text(c, "LOCAL DEV SERVERS").FontSize(10).FontWeight(600).TextColor(tc.TextMuted)
				if len(ports) == 0 {
					ui.Row(c).Padding(10, 12).Radius(8).Background(tc.SurfaceRaised).
						BorderWidth(1).BorderColor(tc.Border).Children(func() {
						ui.Text(c, "No local dev servers detected on ports 3000–9000.").FontSize(11.5).TextColor(tc.TextMuted)
					})
				} else {
					for _, p := range ports {
						port := p
						urlStr := fmt.Sprintf("http://localhost:%d", port)
						row := ui.Row(c.Key(fmt.Sprintf("dev-port-%d", port))).Height(34).Padding(0, 12).Gap(8).
							Radius(8).AlignItems(ui.Center).Cursor(ui.CursorPointer).
							Background(tc.SurfaceRaised).BorderWidth(1).BorderColor(tc.Border)
						if row.Hovered() {
							row.Background(tc.Text.Alpha(0.06))
						}
						row.Children(func() {
							ui.Box(c).Size(7, 7).Radius(4).Background(tc.Success)
							ui.Text(c, urlStr).FontSize(12).Font(theme.FontMono).FontWeight(500).TextColor(tc.Text).Grow(1)
							ui.Text(c, fmt.Sprintf(":%d", port)).FontSize(10.5).TextColor(tc.TextMuted)
						})
						if row.Clicked() {
							a.BrowserURLInput = urlStr
							a.navigateWebView(wv, urlStr)
						}
					}
				}
			})
		})
	})
}

func (a *AppUI) renderBrowserDiagnosticsPanel(c *ui.Context, tc theme.ThemeColors, wv *mygo.WebView) {
	ui.Column(c).FillWidth().MaxHeight(150).Padding(8, 10).Gap(6).
		Background(tc.Canvas).BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, fmt.Sprintf("Runtime Diagnostics (%d)", len(a.BrowserDiagItems))).FontSize(11).FontWeight(600).TextColor(tc.Text)
			ui.Box(c).Grow(1)
			if a.browserMiniPill(c, tc, "br-diag-refresh", icons.TablerRefresh, "Check", false).Clicked() {
				a.refreshBrowserDiagnostics(wv, false)
			}
			if a.browserMiniPill(c, tc, "br-diag-clear", icons.TablerTrash, "Clear", false).Clicked() {
				a.refreshBrowserDiagnostics(wv, true)
			}
		})
		if len(a.BrowserDiagItems) == 0 {
			ui.Text(c, "No console, page, or network errors recorded.").FontSize(11).TextColor(tc.TextMuted)
			return
		}
		ui.Scroll(c).MaxHeight(105).Children(func() {
			ui.Column(c).Gap(4).Children(func() {
				for i, item := range a.BrowserDiagItems {
					ui.Row(c.Key(fmt.Sprintf("bdiag-%d", i))).Gap(6).AlignItems(ui.Center).Children(func() {
						Badge(c, tc, strings.ToUpper(item.Kind), tc.Error)
						ui.Text(c, item.Detail).FontSize(10.5).Font(theme.FontMono).TextColor(tc.Text).SingleLine()
					})
				}
			})
		})
	})
}

func clampZoom(z float64) float64 {
	if z < 0.3 {
		return 0.3
	}
	if z > 3.0 {
		return 3.0
	}
	return z
}

// newNativeBrowserPageFactory returns a cross-platform NativePageFactory backed
// by MyGo's embedded OS webview (WKWebView / WebView2 / WebKitGTK), sharing
// the visible Browser Drawer or Pop-Out WebView so agent actions appear live.
func (a *AppUI) newNativeBrowserPageFactory() browseruse.NativePageFactory {
	return func() (browseruse.NativePage, error) {
		if a == nil || a.Window == nil || !mygo.WebViewAvailable() {
			return nil, fmt.Errorf("native webview is unavailable")
		}
		wv := a.ensureSharedBrowserWebView("")
		if wv == nil {
			return nil, fmt.Errorf("native webview is unavailable")
		}
		return &mygoNativePage{a: a, wv: wv}, nil
	}
}

func (a *AppUI) ensureSharedBrowserWebView(startURL string) *mygo.WebView {
	if a == nil || a.Window == nil || !mygo.WebViewAvailable() {
		return nil
	}
	ch := make(chan *mygo.WebView, 1)
	a.runOnUI(func() {
		if a.isBrowserPopoutActive() && a.BrowserPopoutWebView != nil && !a.BrowserPopoutWebView.IsDestroyed() {
			if startURL != "" {
				a.navigateWebView(a.BrowserPopoutWebView, startURL)
			}
			ch <- a.BrowserPopoutWebView
			return
		}
		if a.BrowserAutoFollow {
			a.pickDrawerPaneSingleton(RightTabBrowser, "Browser")
			a.ShowRightDrawer = true
		}
		if a.BrowserWebView == nil || a.BrowserWebView.IsDestroyed() {
			a.openBrowserTab(startURL)
		} else if startURL != "" {
			norm := normalizeBrowserAddress(startURL)
			if norm != "" && a.BrowserWebView.Page().URL() != norm {
				a.navigateWebView(a.BrowserWebView, norm)
			}
		}
		a.invalidateUI()
		ch <- a.BrowserWebView
	})
	return <-ch
}

type mygoNativePage struct {
	a  *AppUI
	wv *mygo.WebView
}

func (p *mygoNativePage) activeWebView() *mygo.WebView {
	if p.a != nil {
		if p.a.isBrowserPopoutActive() && p.a.BrowserPopoutWebView != nil && !p.a.BrowserPopoutWebView.IsDestroyed() {
			p.wv = p.a.BrowserPopoutWebView
			return p.wv
		}
		if p.a.BrowserWebView != nil && !p.a.BrowserWebView.IsDestroyed() {
			p.wv = p.a.BrowserWebView
			return p.wv
		}
	}
	if p.wv != nil && !p.wv.IsDestroyed() {
		return p.wv
	}
	return nil
}

func (p *mygoNativePage) LoadURL(rawURL string) error {
	wv := p.activeWebView()
	if wv == nil && p.a != nil {
		wv = p.a.ensureSharedBrowserWebView(rawURL)
		p.wv = wv
		if wv == nil {
			return fmt.Errorf("webview is closed")
		}
		return nil
	}
	if wv == nil {
		return fmt.Errorf("webview is closed")
	}
	err := wv.Page().LoadURL(rawURL)
	if err == nil && p.a != nil {
		p.a.runOnUI(func() {
			p.a.BrowserURLCurrent = rawURL
			p.a.BrowserURLInput = rawURL
			if p.a.BrowserAutoFollow && !p.a.isBrowserPopoutActive() && p.a.Window != nil {
				p.a.pickDrawerPaneSingleton(RightTabBrowser, "Browser")
				p.a.ShowRightDrawer = true
			}
			p.a.invalidateUI()
		})
	}
	return err
}

func (p *mygoNativePage) LoadHTML(html string) error {
	wv := p.activeWebView()
	if wv == nil {
		return fmt.Errorf("webview is closed")
	}
	wv.Page().LoadHTML(html, "about:blank")
	return nil
}

func (p *mygoNativePage) Eval(ctx context.Context, code string) (string, error) {
	wv := p.activeWebView()
	if wv == nil {
		return "", fmt.Errorf("webview is closed")
	}
	// Wrap expression or statements so Page.EvalContext handles both cleanly.
	wrapped := fmt.Sprintf("return (%s)", code)
	val, err := wv.Page().EvalContext(ctx, wrapped)
	if err != nil {
		// Retry raw body in case code contains top-level statements.
		val, err = wv.Page().EvalContext(ctx, code)
		if err != nil {
			return "", err
		}
	}
	if val == nil {
		return "", nil
	}
	if s, ok := val.(string); ok {
		return s, nil
	}
	b, err := json.Marshal(val)
	if err != nil {
		return fmt.Sprintf("%v", val), nil
	}
	return string(b), nil
}

func (p *mygoNativePage) URL() string {
	wv := p.activeWebView()
	if wv == nil {
		return ""
	}
	return wv.Page().URL()
}

func (p *mygoNativePage) Title() string {
	wv := p.activeWebView()
	if wv == nil {
		return ""
	}
	ctx, cancel := context.WithTimeout(context.Background(), time.Second)
	defer cancel()
	v, err := wv.Page().EvalContext(ctx, "return document.title || ''")
	if err != nil {
		return ""
	}
	s, _ := v.(string)
	return s
}

func (p *mygoNativePage) IsLoading() bool {
	wv := p.activeWebView()
	if wv == nil {
		return false
	}
	return wv.Page().IsLoading()
}

func (p *mygoNativePage) GoBack() error {
	wv := p.activeWebView()
	if wv == nil {
		return fmt.Errorf("webview is closed")
	}
	wv.Page().GoBack()
	return nil
}

func (p *mygoNativePage) GoForward() error {
	wv := p.activeWebView()
	if wv == nil {
		return fmt.Errorf("webview is closed")
	}
	wv.Page().GoForward()
	return nil
}

func (p *mygoNativePage) Reload() error {
	wv := p.activeWebView()
	if wv == nil {
		return fmt.Errorf("webview is closed")
	}
	wv.Page().Reload()
	return nil
}

func (p *mygoNativePage) SetZoom(zoom float64) error {
	wv := p.activeWebView()
	if wv == nil {
		return fmt.Errorf("webview is closed")
	}
	wv.Page().SetZoomFactor(zoom)
	return nil
}

func (p *mygoNativePage) ScreenshotPNG(ctx context.Context) ([]byte, error) {
	wv := p.activeWebView()
	if wv == nil {
		return nil, fmt.Errorf("webview is closed")
	}
	return wv.CapturePage()
}

func (p *mygoNativePage) Close() {
	// The shared BrowserWebView / BrowserPopoutWebView is owned by the UI
	// drawer/popout window, so stopping the agent engine leaves the UI tab intact.
}

// subagentSnapshot is a render-local copy of the displayed fields of one
// engine subagent session. Agent.Subagents → Manager.GetSubagents releases
// the engine's read lock before returning live *Session pointers, and LLM
// goroutines keep mutating those sessions mid-turn (appending streaming
// message content, updating State and PendingTools), so the render must
// never touch the live sessions: it would race the writers for a whole
// frame and can crash on a torn slice header or a map iterated during a
// concurrent write. snapshotSubagents copies everything the pane displays
// in one tight, bounds-checked pass immediately after the locked accessor
// returns. That copy pass itself still runs just outside the engine's lock
// (no wider lock is reachable from the ui package) — the residual race
// window is one bounded pass per frame, versus unbounded whole-frame
// iteration of live state before; every access below is length-captured,
// bounds-checked and nil-defensive.
type subagentSnapshot struct {
	id             string
	convID         string
	name           string
	roleFilter     string
	state          string
	model          string
	agentHint      string
	workspacePath  string
	branch         string
	latestAt       time.Time
	isHybridWorker bool
	isToolTrace    bool
	messages       []subagentMessageSnapshot
	pendingTools   []subagentPendingToolSnapshot
}

// subagentMessageSnapshot holds the message fields the chat view renders,
// flattened at copy time (text/thinking concatenated, tool-call names
// collected — mirroring AgentMessage.Text/Thinking/ToolCallBlocks without
// re-reading the live slice once per call).
type subagentToolExecSnapshot struct {
	id     string
	name   string
	detail string
	output string
	status string
}

type subagentMessageSnapshot struct {
	role        string
	timestamp   time.Time
	thinking    string
	text        string
	toolCalls   []string
	toolDetails []string
	toolExecs   []subagentToolExecSnapshot
	// lastTool/lastToolDetail feed the parent-side rolling activity line
	// ("Reading src/main.go"): the newest tool_call's name plus a defensive
	// copy of its most useful argument (path / command / query).
	lastTool       string
	lastToolDetail string
}

// subagentPendingToolSnapshot is one pending approval request with its
// arguments JSON-marshaled at copy time from a defensively key-copied map,
// so the render never iterates a live session map.
type subagentPendingToolSnapshot struct {
	name      string
	arguments string
}

// snapshotSubagents copies the displayed state of a session's subagents out
// of the live engine sessions. See subagentSnapshot for the concurrency
// rationale.
func (a *AppUI) snapshotSubagents(sessionID string) []subagentSnapshot {
	if a.Agent == nil {
		return nil
	}
	live := a.Agent.Subagents(sessionID)
	out := make([]subagentSnapshot, 0, len(live))
	for _, sub := range live {
		if sub == nil {
			continue
		}
		snap := subagentSnapshot{
			id:         sub.ID,
			name:       sub.Name,
			roleFilter: string(sub.RoleFilter),
			state:      fmt.Sprintf("%v", sub.State),
			model:      sub.Model,
			agentHint:  "forgeade internal",
		}

		// Messages: capture the length once and bounds-check every element;
		// a mid-turn append can grow the slice while we copy.
		n := len(sub.Messages)
		for i := 0; i < n; i++ {
			if i >= len(sub.Messages) {
				break
			}
			msg := sub.Messages[i]
			sm := subagentMessageSnapshot{role: msg.Role, timestamp: msg.Timestamp}
			blocks := msg.Content
			bn := len(blocks)
			for j := 0; j < bn; j++ {
				if j >= len(blocks) {
					break
				}
				b := blocks[j]
				switch b.Type {
				case "text":
					sm.text += b.Text
				case "thinking":
					sm.thinking += b.Text
				case "tool_call":
					detail := summarizeToolArgsCopy(b.Arguments)
					sm.toolCalls = append(sm.toolCalls, b.Name)
					sm.toolDetails = append(sm.toolDetails, detail)
					sm.toolExecs = append(sm.toolExecs, subagentToolExecSnapshot{
						id:     b.ToolCallID,
						name:   b.Name,
						detail: detail,
						status: "running",
					})
					sm.lastTool = b.Name
					sm.lastToolDetail = detail
				case "tool_result":
					resStatus := "completed"
					if b.IsError {
						resStatus = "failed"
					}
					for mi := len(snap.messages) - 1; mi >= 0; mi-- {
						for ti := range snap.messages[mi].toolExecs {
							if b.ToolCallID != "" && snap.messages[mi].toolExecs[ti].id == b.ToolCallID {
								snap.messages[mi].toolExecs[ti].output = b.Text
								snap.messages[mi].toolExecs[ti].status = resStatus
							}
						}
					}
				}
			}
			snap.messages = append(snap.messages, sm)
		}
		// Mark any unresolved tool_calls as completed if the subagent is no longer running.
		if !subagentRunning(snap.state) {
			for mi := range snap.messages {
				for ti := range snap.messages[mi].toolExecs {
					if snap.messages[mi].toolExecs[ti].status == "running" {
						snap.messages[mi].toolExecs[ti].status = "completed"
					}
				}
			}
		}

		// Pending tool approvals: bounded copy pass; JSON-encode a key-copy
		// of each arguments map so render never marshals a live map.
		pn := len(sub.PendingTools)
		for i := 0; i < pn; i++ {
			if i >= len(sub.PendingTools) {
				break
			}
			pt := sub.PendingTools[i]
			pts := subagentPendingToolSnapshot{name: pt.Name}
			if len(pt.Arguments) > 0 {
				argsCopy := make(map[string]interface{}, len(pt.Arguments))
				for k, v := range pt.Arguments {
					argsCopy[k] = v
				}
				if raw, err := json.Marshal(argsCopy); err == nil {
					pts.arguments = string(raw)
				}
			}
			snap.pendingTools = append(snap.pendingTools, pts)
		}

		out = append(out, snap)
	}

	// 2. Hybrid Swarm Workers (WorkersForParent)
	parentWs := ""
	if parentSess := a.Agent.FindSession(sessionID); parentSess != nil {
		parentWs = parentSess.WorkspacePath
	}
	seenIDs := make(map[string]bool, len(out))
	for _, s := range out {
		seenIDs[s.id] = true
	}
	for _, w := range a.Agent.WorkersForParent(sessionID) {
		if w == nil || seenIDs[w.ID] {
			continue
		}
		seenIDs[w.ID] = true
		wName := w.WorkerName
		if wName == "" {
			wName = w.Title
		}
		var wtPath, wtBranch string
		if w.WorkspacePath != "" && parentWs != "" && w.WorkspacePath != parentWs {
			wtPath = w.WorkspacePath
			if w.WorktreeBranch != "" {
				wtBranch = w.WorktreeBranch
			} else {
				pBase := filepath.Base(parentWs)
				wBase := filepath.Base(w.WorkspacePath)
				if pBase != "" && strings.HasPrefix(wBase, pBase+"-") {
					wtBranch = strings.TrimPrefix(wBase, pBase+"-")
				} else {
					wtBranch = wBase
				}
			}
		}
		snap := subagentSnapshot{
			id:             w.ID,
			name:           wName,
			roleFilter:     w.AgentID,
			state:          w.Status,
			model:          w.Model,
			agentHint:      w.AgentID + " " + w.Model,
			workspacePath:  wtPath,
			branch:         wtBranch,
			latestAt:       w.UpdatedAt,
			isHybridWorker: true,
		}
		for _, m := range w.Messages {
			if m == nil {
				continue
			}
			sm := subagentMessageSnapshot{
				role:      m.Role,
				text:      m.Text,
				thinking:  m.Thinking,
				timestamp: m.Timestamp,
			}
			for _, t := range m.Tools {
				if t == nil {
					continue
				}
				sm.toolCalls = append(sm.toolCalls, t.ToolName)
				sm.lastTool = t.ToolName
				sm.lastToolDetail = clampRunes(strings.TrimSpace(t.Command), 56)
			}
			snap.messages = append(snap.messages, sm)
		}
		out = append(out, snap)
	}

	// 3. ACP / Chat Subagent & Swarm Worker Tool Calls (invoke_subagent, swarm add, etc.)
	if sess := a.Agent.FindSession(sessionID); sess != nil {
		for mi, m := range sess.Messages {
			if m == nil {
				continue
			}
			for ti, t := range m.Tools {
				if t == nil || !isInspectableChildTool(t) {
					continue
				}
				tid := t.ID
				if tid == "" {
					tid = fmt.Sprintf("subtool-%d-%d", m.ID, ti)
				}
				if seenIDs[tid] {
					continue
				}
				seenIDs[tid] = true
				role, prompt := parseSubagentToolCommand(t.Command)
				convID, addedName, addedModel := parseSwarmToolOutput(t.Output)
				name := addedName
				if name == "" {
					name = role
				}
				if name == "" {
					name = t.ToolName
				}
				badge := t.ToolName
				if addedName != "" {
					badge = "swarm"
				}
				st := t.Status
				if st == "" {
					st = "completed"
				}
				ts := m.Timestamp
				if t.CreatedAtMs > 0 {
					ts = time.UnixMilli(t.CreatedAtMs)
				}
				st = resolveAsyncChildState(sess.Messages, mi, convID, t.Output, st, ts)
				snap := subagentSnapshot{
					id:          tid,
					convID:      convID,
					name:        name,
					roleFilter:  badge,
					state:       st,
					model:       addedModel,
					agentHint:   sess.AgentID + " " + addedModel,
					latestAt:    ts,
					isToolTrace: true,
				}
				if convID != "" {
					if msgs := loadAgyTranscriptMessages(convID); len(msgs) > 0 {
						snap.messages = msgs
					}
				}
				if len(snap.messages) == 0 {
					if prompt != "" {
						snap.messages = append(snap.messages, subagentMessageSnapshot{
							role:      "user",
							text:      prompt,
							timestamp: ts,
						})
					}
					if outText := strings.TrimSpace(t.Output); outText != "" {
						snap.messages = append(snap.messages, subagentMessageSnapshot{
							role:      "assistant",
							text:      outText,
							timestamp: ts,
						})
					} else if prompt == "" {
						dur := ""
						if t.DurationMs > 0 {
							dur = fmt.Sprintf(" (%s)", formatStepDuration(t.DurationMs))
						}
						snap.messages = append(snap.messages, subagentMessageSnapshot{
							role:      "assistant",
							text:      fmt.Sprintf("**Tool:** `%s` · **Status:** `%s`%s\n\nSubagent ran inside the external ACP CLI; internal child transcript was not streamed over ACP stdio.", t.ToolName, st, dur),
							timestamp: ts,
						})
					}
				}
				out = append(out, snap)
			}
		}
	}

	for i := range out {
		for j := len(out[i].messages) - 1; j >= 0; j-- {
			if !out[i].messages[j].timestamp.IsZero() && out[i].messages[j].timestamp.After(out[i].latestAt) {
				out[i].latestAt = out[i].messages[j].timestamp
				break
			}
		}
	}
	sort.SliceStable(out, func(i, j int) bool {
		ti, tj := out[i].latestAt, out[j].latestAt
		if !ti.Equal(tj) {
			return ti.After(tj)
		}
		return i > j
	})

	return out
}

func isInspectableChildTool(t *agent.ToolExecution) bool {
	if t == nil {
		return false
	}
	low := strings.ToLower(strings.TrimSpace(t.ToolName))
	if low == "manage_subagents" {
		return false
	}
	if low == "swarm" {
		return strings.Contains(t.Output, `"status":"added"`) || strings.Contains(t.Output, `"conversation_id"`)
	}
	return low == "subagent" || low == "invoke_subagent" || low == "agent" || low == "task" || strings.Contains(low, "subagent")
}

func parseSwarmToolOutput(raw string) (convID, name, model string) {
	extractMap := func(m map[string]any) {
		if v, ok := m["conversation_id"].(string); ok && v != "" {
			convID = v
		}
		if v, ok := m["conversationId"].(string); ok && v != "" {
			convID = v
		}
		if v, ok := m["name"].(string); ok && v != "" {
			name = v
		}
		if v, ok := m["model_display_name"].(string); ok && v != "" {
			model = v
		} else if v, ok := m["model"].(string); ok && v != "" {
			model = v
		}
	}
	if first, last := strings.Index(raw, "{"), strings.LastIndex(raw, "}"); first >= 0 && last > first {
		var m map[string]any
		if err := json.Unmarshal([]byte(raw[first:last+1]), &m); err == nil {
			extractMap(m)
		}
	}
	for _, line := range strings.Split(raw, "\n") {
		line = strings.TrimSpace(line)
		if !strings.HasPrefix(line, "{") {
			continue
		}
		var m map[string]any
		if err := json.Unmarshal([]byte(line), &m); err != nil {
			continue
		}
		extractMap(m)
	}
	return convID, name, model
}

// resolveAsyncChildState determines whether an async-spawned subagent/swarm
// tool call (whose spawn RPC already returned "completed") is still running in
// the background by checking parent session completion notices, manage_subagents
// status snapshots, and recent activity in the child transcript.
func resolveAsyncChildState(msgs []*agent.ChatMessage, msgIdx int, convID, output, currentStatus string, createdAt time.Time) string {
	if currentStatus == "running" || currentStatus == "failed" || convID == "" {
		return currentStatus
	}
	isAsyncSpawn := strings.Contains(output, "Created the following subagent") || strings.Contains(output, `"status":"added"`)
	if !isAsyncSpawn {
		return currentStatus
	}
	for j := msgIdx; j < len(msgs); j++ {
		msg := msgs[j]
		if msg == nil {
			continue
		}
		if j > msgIdx && (strings.Contains(msg.Text, "sender="+convID) || strings.Contains(msg.Text, convID)) {
			return "completed"
		}
		for _, tt := range msg.Tools {
			if tt == nil || !strings.EqualFold(tt.ToolName, "manage_subagents") || !strings.Contains(tt.Output, convID) {
				continue
			}
			if strings.Contains(tt.Output, `"state":"idle"`) || strings.Contains(tt.Output, `"state":"completed"`) {
				return "completed"
			}
			if strings.Contains(tt.Output, `"state":"failed"`) || strings.Contains(tt.Output, `"state":"error"`) {
				return "failed"
			}
			if strings.Contains(tt.Output, `"state":"running"`) {
				return "running"
			}
		}
	}
	if agyTranscriptRecentlyActive(convID, createdAt) {
		return "running"
	}
	return currentStatus
}

type cachedAgyTranscript struct {
	path          string
	modTime       time.Time
	size          int64
	statCheckedAt time.Time
	exists        bool
	messages      []subagentMessageSnapshot
}

var (
	agyTranscriptCacheMu sync.Mutex
	agyTranscriptCache   = make(map[string]cachedAgyTranscript, 16)
)

const agyTranscriptStatTTL = 1500 * time.Millisecond

func resolveAgyTranscriptPath(convID string) string {
	if convID == "" || strings.ContainsAny(convID, `/\`) || strings.Contains(convID, "..") {
		return ""
	}
	root := agyTranscriptRootOverride
	if root == "" {
		home, err := os.UserHomeDir()
		if err != nil || home == "" {
			return ""
		}
		root = filepath.Join(home, ".gemini", "antigravity-cli", "brain")
	}
	return filepath.Join(root, convID, ".system_generated", "logs", "transcript.jsonl")
}

func agyTranscriptRecentlyActive(convID string, createdAt time.Time) bool {
	p := resolveAgyTranscriptPath(convID)
	if p == "" {
		return false
	}
	now := time.Now()
	agyTranscriptCacheMu.Lock()
	if cached, ok := agyTranscriptCache[p]; ok && agyTranscriptRootOverride == "" && now.Sub(cached.statCheckedAt) < agyTranscriptStatTTL {
		exists := cached.exists
		modTime := cached.modTime
		agyTranscriptCacheMu.Unlock()
		if !exists {
			return !createdAt.IsZero() && time.Since(createdAt) < 2*time.Minute
		}
		return time.Since(modTime) < 90*time.Second
	}
	agyTranscriptCacheMu.Unlock()

	info, err := os.Stat(p)
	if err != nil {
		agyTranscriptCacheMu.Lock()
		if len(agyTranscriptCache) > 64 {
			clear(agyTranscriptCache)
		}
		agyTranscriptCache[p] = cachedAgyTranscript{path: p, statCheckedAt: now, exists: false}
		agyTranscriptCacheMu.Unlock()
		return !createdAt.IsZero() && time.Since(createdAt) < 2*time.Minute
	}
	agyTranscriptCacheMu.Lock()
	entry := agyTranscriptCache[p]
	entry.path = p
	entry.statCheckedAt = now
	entry.exists = true
	if !entry.modTime.Equal(info.ModTime()) || entry.size != info.Size() {
		entry.messages = nil
	}
	entry.modTime = info.ModTime()
	entry.size = info.Size()
	agyTranscriptCache[p] = entry
	agyTranscriptCacheMu.Unlock()
	return time.Since(info.ModTime()) < 90*time.Second
}

var agyTranscriptRootOverride string

func loadAgyTranscriptMessages(convID string) []subagentMessageSnapshot {
	p := resolveAgyTranscriptPath(convID)
	if p == "" {
		return nil
	}
	now := time.Now()
	agyTranscriptCacheMu.Lock()
	if cached, ok := agyTranscriptCache[p]; ok && agyTranscriptRootOverride == "" && now.Sub(cached.statCheckedAt) < agyTranscriptStatTTL {
		if !cached.exists {
			agyTranscriptCacheMu.Unlock()
			return nil
		}
		if cached.messages != nil {
			out := cached.messages
			agyTranscriptCacheMu.Unlock()
			return out
		}
	}
	agyTranscriptCacheMu.Unlock()

	info, err := os.Stat(p)
	if err != nil || info.Size() == 0 {
		agyTranscriptCacheMu.Lock()
		if len(agyTranscriptCache) > 64 {
			clear(agyTranscriptCache)
		}
		agyTranscriptCache[p] = cachedAgyTranscript{path: p, statCheckedAt: now, exists: false}
		agyTranscriptCacheMu.Unlock()
		return nil
	}

	agyTranscriptCacheMu.Lock()
	if cached, ok := agyTranscriptCache[p]; ok && cached.exists && cached.modTime.Equal(info.ModTime()) && cached.size == info.Size() && cached.messages != nil {
		cached.statCheckedAt = now
		agyTranscriptCache[p] = cached
		out := cached.messages
		agyTranscriptCacheMu.Unlock()
		return out
	}
	agyTranscriptCacheMu.Unlock()

	data, err := os.ReadFile(p)
	if err != nil || len(data) == 0 {
		return nil
	}
	type agyStep struct {
		Source    string `json:"source"`
		Type      string `json:"type"`
		CreatedAt string `json:"created_at"`
		Thinking  string `json:"thinking"`
		Content   string `json:"content"`
	}
	out := make([]subagentMessageSnapshot, 0, 16)
	for _, line := range strings.Split(string(data), "\n") {
		line = strings.TrimSpace(line)
		if line == "" {
			continue
		}
		var st agyStep
		if err := json.Unmarshal([]byte(line), &st); err != nil {
			continue
		}
		ts, _ := time.Parse(time.RFC3339, st.CreatedAt)
		content := strings.TrimSpace(st.Content)
		thinking := strings.TrimSpace(st.Thinking)
		if st.Type == "USER_INPUT" && content != "" {
			out = append(out, subagentMessageSnapshot{role: "user", text: content, timestamp: ts})
		} else if st.Type == "PLANNER_RESPONSE" && (content != "" || thinking != "") {
			out = append(out, subagentMessageSnapshot{role: "assistant", thinking: thinking, text: content, timestamp: ts})
		} else if st.Type == "GENERIC" && content != "" {
			cleaned := cleanAgyToolOutput(content)
			if cleaned != "" {
				if len(out) > 0 && out[len(out)-1].role == "assistant" && out[len(out)-1].text == "" {
					out[len(out)-1].toolCalls = append(out[len(out)-1].toolCalls, "step")
					out[len(out)-1].lastToolDetail = clampRunes(cleaned, 90)
				} else {
					out = append(out, subagentMessageSnapshot{
						role:           "assistant",
						toolCalls:      []string{"tool"},
						lastToolDetail: clampRunes(cleaned, 90),
						timestamp:      ts,
					})
				}
			}
		}
	}
	if len(out) > 40 {
		out = out[len(out)-40:]
	}
	agyTranscriptCacheMu.Lock()
	if len(agyTranscriptCache) > 64 {
		clear(agyTranscriptCache)
	}
	agyTranscriptCache[p] = cachedAgyTranscript{
		path:          p,
		modTime:       info.ModTime(),
		size:          info.Size(),
		statCheckedAt: now,
		exists:        true,
		messages:      out,
	}
	agyTranscriptCacheMu.Unlock()
	return out
}

func cleanAgyToolOutput(raw string) string {
	var lines []string
	for _, l := range strings.Split(raw, "\n") {
		tr := strings.TrimSpace(l)
		if tr == "" || strings.HasPrefix(tr, "Created At:") || strings.HasPrefix(tr, "Completed At:") {
			continue
		}
		lines = append(lines, tr)
		if len(lines) >= 2 {
			break
		}
	}
	return strings.Join(lines, " · ")
}

func parseSubagentToolCommand(raw string) (role, prompt string) {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return "", ""
	}
	if strings.HasPrefix(raw, "{") {
		var m map[string]any
		if err := json.Unmarshal([]byte(raw), &m); err == nil {
			for _, k := range []string{"Role", "role", "name", "Name", "TypeName", "type", "subagent_type"} {
				if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
					role = strings.TrimSpace(v)
					break
				}
			}
			for _, k := range []string{"Prompt", "prompt", "task", "description", "Description"} {
				if v, ok := m[k].(string); ok && strings.TrimSpace(v) != "" {
					prompt = strings.TrimSpace(v)
					break
				}
			}
		}
	}
	if prompt == "" {
		prompt = raw
	}
	return role, prompt
}

// summarizeToolArgsCopy defensively copies a tool-call arguments map (same
// bounded pass as the PendingTools copy) and returns the most useful single
// value — path, command, or query — for the parent-side activity line.
// Reading values from a live racing map is never done; only the bounded
// key-copy is touched.
func summarizeToolArgsCopy(args map[string]any) string {
	if len(args) == 0 {
		return ""
	}
	copied := make(map[string]string, 16)
	n := 0
	for k, v := range args {
		if n >= 16 {
			break
		}
		n++
		if s, ok := v.(string); ok {
			copied[k] = s
		}
	}
	for _, keys := range [][]string{
		{"path", "file_path", "filePath", "file"},
		{"command", "cmd", "script"},
		{"query", "pattern", "url"},
	} {
		for _, k := range keys {
			if s := copied[k]; s != "" {
				return clampRunes(s, 56)
			}
		}
	}
	return ""
}

// renderSubagentPane lists the child agents of the active session
// (GetSubagents), SubagentChatPane parity.
func (a *AppUI) renderSubagentPane(c *ui.Context) {
	tc := a.ThemeMgr.Colors()

	sessionID := ""
	var subs []subagentSnapshot
	if a.Agent != nil {
		// The nil guard covers every Agent access below; the ID read goes
		// through the locked accessor.
		sessionID = a.Agent.SnapshotActiveSessionID()
		subs = a.snapshotSubagents(sessionID)
	}

	// If a specific subagent is selected, display its chat/steering view
	if a.SelectedSubagentID != "" {
		activeIdx := -1
		for i := range subs {
			if subs[i].id == a.SelectedSubagentID {
				activeIdx = i
				break
			}
		}
		if activeIdx >= 0 {
			a.renderSubagentChatView(c, subs, activeIdx)
			return
		}
		a.SelectedSubagentID = ""
	}

	var activeSubs, endedSubs, trivialSubs []subagentSnapshot
	for _, s := range subs {
		if subagentRunning(s.state) || s.state == "requires_action" {
			activeSubs = append(activeSubs, s)
			continue
		}
		// CR-07: Fold trivial/no-op runs (no activity & greeting title) out of default list.
		sum := strings.TrimSpace(subagentDirectorySummary(&s))
		if (sum == "" || strings.EqualFold(sum, "No activity yet")) && isTrivialGreeting(s.name) {
			trivialSubs = append(trivialSubs, s)
		} else {
			endedSubs = append(endedSubs, s)
		}
	}
	_ = trivialSubs

	ui.Row(c).Height(36).Padding(0, 12).Gap(6).AlignItems(ui.Center).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.BorderSubtle).Children(func() {
		ui.Text(c, "Delegated").FontSize(12).FontWeight(600).TextColor(tc.Text)
		if len(activeSubs)+len(endedSubs) > 0 {
			Badge(c, tc, fmt.Sprintf("%d", len(activeSubs)+len(endedSubs)), tc.TextMuted)
		}
		ui.Box(c).Grow(1)
		if IconButton(c, tc, icons.TablerRefresh, 12).Tooltip("Refresh delegated sessions").Clicked() && a.Window != nil {
			a.Window.Invalidate()
		}
	})

	if len(subs) == 0 {
		ui.Column(c).Grow(1).Center().Gap(8).Padding(20).Children(func() {
			ui.Icon(c, icons.TablerBot).Width(28).Height(28).TextColor(tc.IconMuted)
			ui.Text(c, "No delegated sessions").FontSize(13).FontWeight(600).TextColor(tc.TextMuted)
			ui.Text(c, "Child agents and delegated tasks spawned from this session appear here.").FontSize(11.5).TextColor(tc.TextMuted).MaxWidth(240)
		})
		return
	}

	renderSubGroup := func(label string, list []subagentSnapshot) {
		if len(list) == 0 {
			return
		}
		ui.Row(c).Padding(8, 12, 2, 12).Gap(6).AlignItems(ui.Center).Children(func() {
			ui.Text(c, label).FontSize(10.5).FontWeight(600).TextColor(tc.TextMuted)
			ui.Text(c, fmt.Sprintf("%d", len(list))).FontSize(10.5).TextColor(tc.TextMuted.Alpha(0.7))
		})
		for i := range list {
			sub := list[i]
			row := ui.Row(c.Key("sub-"+sub.id)).Radius(8).Padding(8, 10).Gap(10).
				AlignItems(ui.Center).Cursor(ui.CursorPointer)
			row.Children(func() {
				faceStatus := subagentFaceState(sub.state)
				renderSubagentAvatar(c, tc, sub.name, faceStatus, sub.agentHint, 28)
				colRow := ui.Column(c).Gap(2).Grow(1).MinWidth(0)
				colRow.Children(func() {
					ui.Row(c).Gap(5).AlignItems(ui.Center).Children(func() {
						ui.Text(c, sub.name).FontSize(12).FontWeight(500).TextColor(tc.Text).SingleLine()
						if sub.roleFilter != "" {
							Badge(c, tc, sub.roleFilter, tc.Info)
						}
					})
					statusLbl := "Done"
					if sub.state == "requires_action" {
						statusLbl = "Needs you"
					} else if subagentRunning(sub.state) {
						statusLbl = "Working"
					} else if sub.state == "failed" || sub.state == "error" {
						statusLbl = "Failed"
					}
					meta := statusLbl
					if rel := subagentRelativeTime(&sub); rel != "" {
						meta += " · " + rel
					} else if sum := subagentDirectorySummary(&sub); sum != "" {
						meta += " · " + sum
					}
					ui.Text(c, meta).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()
				})
				// 2x2 status indicator dot
				dotCol := tc.Success
				if sub.state == "requires_action" {
					dotCol = tc.Warning
				} else if subagentRunning(sub.state) {
					dotCol = tc.Accent
				} else if sub.state == "failed" || sub.state == "error" {
					dotCol = tc.Error
				}
				ui.Box(c).Size(7, 7).Radius(3.5).Background(dotCol).Shrink(0)
				openBtn := ui.Row(c.Key("sub-open-main-"+sub.id)).Height(20).Padding(0, 6).Radius(5).
					Background(tc.SurfaceOverlay).BorderWidth(1).BorderColor(tc.Border).
					AlignItems(ui.Center).Cursor(ui.CursorPointer).Tooltip("Inspect in main pane")
				if openBtn.Hovered() {
					openBtn.Background(tc.Text.Alpha(0.06))
				}
				openBtn.Children(func() {
					ui.Text(c, "Open").FontSize(9.5).FontWeight(500).TextColor(tc.Text)
				})
				if openBtn.Clicked() && a.Agent != nil {
					if a.Agent.FindSession(sub.id) != nil {
						a.Agent.SelectSession(sub.id)
						a.ensureAgentTab(sub.id)
					}
				}
			})
			if row.Hovered() {
				row.Background(tc.Text.Alpha(0.05))
			}
			if row.Clicked() {
				a.SelectedSubagentID = sub.id
				if a.Window != nil {
					a.Window.Invalidate()
				}
			}
		}
	}

	scroll := ui.Scroll(c.Key("subagents-scroll")).Grow(1).FillWidth()
	scroll.Children(func() {
		ui.Column(c).FillWidth().Gap(3).Padding(4, 6, 12, 6).Children(func() {
			renderSubGroup("Active", activeSubs)
			renderSubGroup("Ended", endedSubs)
		})
	})
}

// subagentDirectorySummary returns the latest activity line for a directory
// row: newest tool activity or assistant text, falling back to a message
// count.
func subagentDirectorySummary(sub *subagentSnapshot) string {
	if line := subagentLiveSummary(sub); line != "Working…" {
		return line
	}
	if len(sub.messages) > 0 {
		return fmt.Sprintf("%d messages", len(sub.messages))
	}
	return "No activity yet"
}

// subagentRelativeTime renders the newest message timestamp as "3m ago".
func subagentRelativeTime(sub *subagentSnapshot) string {
	for i := len(sub.messages) - 1; i >= 0; i-- {
		ts := sub.messages[i].timestamp
		if ts.IsZero() {
			continue
		}
		d := time.Since(ts)
		switch {
		case d < time.Minute:
			return "just now"
		case d < time.Hour:
			return fmt.Sprintf("%dm ago", int(d.Minutes()))
		case d < 24*time.Hour:
			return fmt.Sprintf("%dh ago", int(d.Hours()))
		default:
			return fmt.Sprintf("%dd ago", int(d.Hours()/24))
		}
	}
	return ""
}

// renderSubagentChatView renders the detailed subagent conversation,
// thoughts, tool calls, and steering input — entirely from the per-frame
// snapshot; no live engine session is touched after the copy pass.
func (a *AppUI) renderSubagentChatView(c *ui.Context, subs []subagentSnapshot, activeIdx int) {
	if activeIdx < 0 || activeIdx >= len(subs) {
		return
	}
	sub := &subs[activeIdx]
	tc := a.ThemeMgr.Colors()

	// Clean 2-row header: Row 1 = navigation & stop; Row 2 = identity, status & metadata
	statusLabel, statusColor := subagentStatus(sub.state, tc)
	ui.Column(c).Padding(8, 10).Gap(6).
		BorderWidth(0, 0, 1, 0).BorderColor(tc.Border).Children(func() {
		ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
			backBtn := ui.Row(c).Height(24).Radius(5).Padding(0, 8).Gap(4).AlignItems(ui.Center).
				Shrink(0).Background(tc.SurfaceRaised.Alpha(0.6)).Cursor(ui.CursorPointer)
			backBtn.Children(func() {
				ui.Icon(c, icons.TablerArrowLeft).Width(12).Height(12).TextColor(tc.TextMuted)
				ui.Text(c, "All agents").FontSize(11).TextColor(tc.TextMuted).SingleLine()
			})
			if backBtn.Hovered() {
				backBtn.Background(tc.SurfaceRaised)
			}
			if backBtn.Clicked() {
				a.SelectedSubagentID = ""
				if a.Window != nil {
					a.Window.Invalidate()
				}
				return
			}

			ui.Box(c).Grow(1)

			if len(subs) > 1 {
				canPrev := activeIdx > 0
				canNext := activeIdx < len(subs)-1
				ui.Row(c).Height(24).Radius(5).Padding(0, 4).Gap(3).AlignItems(ui.Center).Shrink(0).
					Background(tc.SurfaceRaised.Alpha(0.5)).BorderWidth(1).BorderColor(tc.BorderSubtle).Children(func() {
					prevBtn := ui.Row(c.Key("sub-prev")).Size(18, 18).Radius(3).AlignItems(ui.Center).Justify(ui.Center)
					if canPrev {
						prevBtn.Cursor(ui.CursorPointer)
					}
					prevColor := tc.IconMuted.Alpha(0.35)
					if canPrev {
						prevColor = tc.TextMuted
					}
					prevBtn.Children(func() {
						ui.Icon(c, icons.TablerChevronLeft).Width(11).Height(11).TextColor(prevColor)
					})
					if canPrev && prevBtn.Hovered() {
						prevBtn.Background(tc.Text.Alpha(0.08))
					}
					if canPrev && prevBtn.Clicked() {
						a.SelectedSubagentID = subs[activeIdx-1].id
						if a.Window != nil {
							a.Window.Invalidate()
						}
					}

					ui.Text(c, fmt.Sprintf("%d of %d", activeIdx+1, len(subs))).FontSize(10.5).TextColor(tc.TextMuted).SingleLine()

					nextBtn := ui.Row(c.Key("sub-next")).Size(18, 18).Radius(3).AlignItems(ui.Center).Justify(ui.Center)
					if canNext {
						nextBtn.Cursor(ui.CursorPointer)
					}
					nextColor := tc.IconMuted.Alpha(0.35)
					if canNext {
						nextColor = tc.TextMuted
					}
					nextBtn.Children(func() {
						ui.Icon(c, icons.TablerChevronRight).Width(11).Height(11).TextColor(nextColor)
					})
					if canNext && nextBtn.Hovered() {
						nextBtn.Background(tc.Text.Alpha(0.08))
					}
					if canNext && nextBtn.Clicked() {
						a.SelectedSubagentID = subs[activeIdx+1].id
						if a.Window != nil {
							a.Window.Invalidate()
						}
					}
				})
			}

			isWorking := sub.state == "running" || sub.state == "working"
			if isWorking && !sub.isToolTrace {
				stopBtn := ui.Row(c).Height(24).Radius(5).Padding(0, 7).Gap(4).AlignItems(ui.Center).Shrink(0).
					Background(tc.Error.Alpha(0.15)).BorderWidth(1).BorderColor(tc.Error.Alpha(0.3)).Cursor(ui.CursorPointer)
				stopBtn.Children(func() {
					ui.Icon(c, icons.TablerPlayerStop).Width(10).Height(10).TextColor(tc.Error)
					ui.Text(c, "Stop").FontSize(10.5).FontWeight(600).TextColor(tc.Error).SingleLine()
				})
				if stopBtn.Clicked() {
					if sub.isHybridWorker && a.Agent != nil {
						a.Agent.StopWorker(sub.id)
					} else if a.Engine != nil && a.Engine.AgentMgr != nil {
						a.Engine.AgentMgr.StopTurn(sub.id)
					}
					if a.Window != nil {
						a.Window.Invalidate()
					}
				}
			}
		})

		ui.Row(c).Gap(8).AlignItems(ui.Center).Wrap().Children(func() {
			renderSubagentAvatar(c, tc, sub.name, subagentFaceState(sub.state), sub.agentHint, 36)
			nameText := sub.name
			if nameText == "" {
				nameText = "Child Agent"
			}
			ui.Text(c, nameText).FontSize(12.5).FontWeight(600).SingleLine()
			Badge(c, tc, statusLabel, statusColor)
			if sub.roleFilter != "" {
				Badge(c, tc, sub.roleFilter, tc.Info)
			}
			if sub.branch != "" || sub.workspacePath != "" {
				branchLabel := sub.branch
				if branchLabel == "" {
					branchLabel = filepath.Base(sub.workspacePath)
				}
				wtPill := ui.Row(c).Height(18).Radius(4).Padding(0, 5).Gap(3).AlignItems(ui.Center).
					Background(tc.Accent.Alpha(0.1)).BorderWidth(1).BorderColor(tc.Accent.Alpha(0.22))
				if sub.workspacePath != "" {
					wtPill.Tooltip("Worktree: " + sub.workspacePath)
				}
				wtPill.Children(func() {
					ui.Icon(c, icons.TablerGitBranch).Width(10).Height(10).TextColor(tc.Accent)
					ui.Text(c, clampRunes(branchLabel, 18)).FontSize(9.5).TextColor(tc.Accent).SingleLine()
				})
			}
			if sub.model != "" {
				ui.Row(c).Height(18).Radius(4).Padding(0, 5).AlignItems(ui.Center).
					Background(tc.BorderSubtle).Children(func() {
					ui.Text(c, sub.model).FontSize(9.5).TextColor(tc.TextMuted).SingleLine()
				})
			}
		})
	})

	ui.Column(c).Grow(1).Children(func() {
		// Tool approval request if pending
		if len(sub.pendingTools) > 0 {
			ui.Column(c).Padding(8, 10).Gap(6).Background(tc.Warning.Alpha(0.1)).
				BorderWidth(0, 0, 1, 0).BorderColor(tc.Warning.Alpha(0.3)).Children(func() {
				ui.Row(c).Gap(6).AlignItems(ui.Center).Children(func() {
					ui.Icon(c, icons.TablerAlertTriangle).Width(13).Height(13).TextColor(tc.Warning)
					ui.Text(c, "Action requires approval").FontSize(11).FontWeight(600).TextColor(tc.Warning)
				})
				for _, pt := range sub.pendingTools {
					ptName := pt.name
					if ptName == "" {
						ptName = "Tool Action"
					}
					ui.Text(c, ptName).FontSize(11).FontWeight(500)
					if pt.arguments != "" {
						ui.Text(c, pt.arguments).FontSize(10).TextColor(tc.TextMuted).SingleLine()
					}
				}
				ui.Row(c).Gap(8).Children(func() {
					appr := ContrastCTA(c, tc, "Approve")
					if appr.Clicked() && a.Engine != nil && a.Engine.AgentMgr != nil {
						go func() {
							_ = a.Engine.AgentMgr.RespondApproval(context.Background(), sub.id, true, false)
							if a.Window != nil {
								a.Window.Invalidate()
							}
						}()
					}
					deny := ui.Button(c, "Deny")
					if deny.Clicked() && a.Engine != nil && a.Engine.AgentMgr != nil {
						go func() {
							_ = a.Engine.AgentMgr.RespondApproval(context.Background(), sub.id, false, false)
							if a.Window != nil {
								a.Window.Invalidate()
							}
						}()
					}
				})
			})
		}

		// Message history
		scroll := ui.Scroll(c)
		scroll.Children(func() {
			ui.Column(c).Gap(10).Padding(10).Children(func() {
				if len(sub.messages) == 0 {
					ui.Column(c).Center().Padding(20).Gap(6).Children(func() {
						ui.Icon(c, icons.TablerMessage).Width(24).Height(24).TextColor(tc.IconMuted)
						ui.Text(c, "No messages yet").FontSize(12).TextColor(tc.TextMuted)
					})
				}
				for i, msg := range sub.messages {
					msgKey := fmt.Sprintf("submsg-%d", i)
					isUser := msg.role == "user"
					if isUser {
						// User prompts: right-aligned bubble like the main chat.
						ui.Row(c.Key(msgKey)).Justify(ui.End).Children(func() {
							bubble := ui.Column(c).MaxWidth(420).Radius(14).Padding(8, 12).Gap(4).
								Background(tc.MessageSurface).BorderWidth(1).BorderColor(tc.BorderSubtle)
							bubble.Children(func() {
								ui.Text(c, msg.text).FontSize(12).TextColor(tc.MessageForeground)
							})
						})
						continue
					}
					// Assistant: ZCode-style column — reasoning behind a guide
					// rail, tool activity as summary lines, markdown body.
					assist := ui.Column(c.Key(msgKey)).Gap(4).Padding(2, 0)
					assist.Children(func() {
						if msg.thinking != "" {
							ui.Column(c).Padding(0, 0, 0, 10).BorderWidth(0, 0, 0, 1).
								BorderColor(tc.Border).Children(func() {
								ui.Text(c, clampRunes(msg.thinking, 600)).FontSize(10.5).TextColor(tc.TextMuted)
							})
						}
						for ti, toolName := range msg.toolCalls {
							detail := ""
							if ti == len(msg.toolCalls)-1 {
								detail = msg.lastToolDetail
							}
							toolRow := ui.Row(c).Height(20).Padding(0, 2).Gap(6).AlignItems(ui.Center)
							toolRow.Children(func() {
								ui.Text(c, agentActivityLabel(toolName, detail)).FontSize(11).
									TextColor(tc.TextMuted).Grow(1).SingleLine()
							})
						}
						txt := strings.TrimSpace(msg.text)
						if txt != "" {
							a.SideChatMd.Theme = a.ThemeMgr.MarkdownTheme()
							a.SideChatMd.OnLink = a.openMarkdownLink
							markdown.View(c, txt, &a.SideChatMd)
						}
					})
				}
			})
		}).Grow(1)

		// Steering bottom bar (only for live internal subagents & hybrid swarm workers)
		if !sub.isToolTrace {
			ui.Row(c).Height(40).Padding(6, 8).Gap(6).AlignItems(ui.Center).
				BorderWidth(1, 0, 0, 0).BorderColor(tc.Border).Background(tc.Surface).Children(func() {
				input := ui.TextInputBase(c, &a.SubagentChatInput).Placeholder("Steer or message subagent...").Grow(1)
				sendAction := func() {
					text := strings.TrimSpace(a.SubagentChatInput)
					if text == "" {
						return
					}
					a.SubagentChatInput = ""
					if sub.isHybridWorker && a.Agent != nil {
						go func() {
							_ = a.Agent.MessageWorker(sub.id, text)
							if a.Window != nil {
								a.Window.Invalidate()
							}
						}()
						return
					}
					if a.Engine == nil || a.Engine.AgentMgr == nil {
						return
					}
					working := sub.state == "running" || sub.state == "working"
					go func() {
						if working {
							if err := a.Engine.AgentMgr.SteerMessage(sub.id, text); err != nil {
								_ = a.Engine.AgentMgr.SendMessage(context.Background(), sub.id, text, nil)
							}
						} else {
							_ = a.Engine.AgentMgr.SendMessage(context.Background(), sub.id, text, nil)
						}
						if a.Window != nil {
							a.Window.Invalidate()
						}
					}()
				}
				if input.Submitted() {
					sendAction()
				}
				sendBtn := ContrastCTA(c, tc, "Send")
				if sendBtn.Clicked() {
					sendAction()
				}
			})
		}
	})
}

// subagentStatus maps the engine's session state (already stringified into
// the snapshot) to a label + color.
func subagentStatus(state string, tc theme.ThemeColors) (string, ui.Color) {
	switch strings.ToLower(state) {
	case "running", "working", "thinking", "executing":
		return "Running", tc.Accent
	case "awaiting-approval", "requires_action", "waiting_permission":
		return "Needs Input", tc.Warning
	case "error", "failed":
		return "Error", tc.Error
	case "stopped":
		return "Stopped", tc.Warning
	case "completed", "done":
		return "Completed", tc.Success
	default:
		return "Idle", tc.SidebarMutedForeground
	}
}
