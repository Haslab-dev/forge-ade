package ui

import (
	"os/exec"
	"runtime"
	"strings"
	"time"
)

// notifyAttentionIfBackground sends a native OS notification when an important
// agent event (approval needed, turn complete, usage limit) occurs while the
// ForgeADE window is not focused.
func (a *AppUI) notifyAttentionIfBackground(title, body string) {
	if a.WindowFocused {
		return
	}
	if time.Since(a.LastAttentionNotifyAt) < 4*time.Second {
		return
	}
	a.LastAttentionNotifyAt = time.Now()
	t := strings.TrimSpace(title)
	b := strings.TrimSpace(body)
	if t == "" {
		t = "ForgeADE"
	}
	go sendOSNotification(t, b)
}

func sendOSNotification(title, body string) {
	switch runtime.GOOS {
	case "darwin":
		esc := func(s string) string {
			s = strings.ReplaceAll(s, `\`, `\\`)
			return strings.ReplaceAll(s, `"`, `\"`)
		}
		script := `display notification "` + esc(body) + `" with title "` + esc(title) + `"`
		_ = exec.Command("osascript", "-e", script).Run()
	case "linux":
		_ = exec.Command("notify-send", title, body).Run()
	case "windows":
		ps := `[Windows.UI.Notifications.ToastNotificationManager, Windows.UI.Notifications, ContentType = WindowsRuntime] > $null;`
		_ = exec.Command("powershell", "-NoProfile", "-Command", ps).Run()
	}
}
