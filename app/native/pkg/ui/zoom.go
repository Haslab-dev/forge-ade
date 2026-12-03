package ui

import "fmt"

const (
	uiScaleMin  float32 = 0.80
	uiScaleMax  float32 = 1.40
	uiScaleStep float32 = 0.10
)

func clampUIScale(s float32) float32 {
	if s <= 0 {
		return 1.0
	}
	if s < uiScaleMin {
		return uiScaleMin
	}
	if s > uiScaleMax {
		return uiScaleMax
	}
	return s
}

// ZoomIn increases the global UI density scale by 10%.
func (a *AppUI) ZoomIn() {
	if a.UIScale <= 0 {
		a.UIScale = 1.0
	}
	a.UIScale = clampUIScale(a.UIScale + uiScaleStep)
}

// ZoomOut decreases the global UI density scale by 10%.
func (a *AppUI) ZoomOut() {
	if a.UIScale <= 0 {
		a.UIScale = 1.0
	}
	a.UIScale = clampUIScale(a.UIScale - uiScaleStep)
}

// ResetZoom restores the default 100% UI scale.
func (a *AppUI) ResetZoom() {
	a.UIScale = 1.0
}

// UIScaleLabel returns a human-readable zoom percentage (e.g. "110%") when non-default.
func (a *AppUI) UIScaleLabel() string {
	s := a.UIScale
	if s <= 0 {
		s = 1.0
	}
	pct := int(s*100 + 0.5)
	if pct == 100 {
		return ""
	}
	return fmt.Sprintf("%d%%", pct)
}
