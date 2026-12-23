package studio

import (
	"regexp"
	"strings"
)

// MotionIssue represents a static determinism or motion-craft finding.
type MotionIssue struct {
	Code     string `json:"code"`
	Severity string `json:"severity"` // "error" | "warning"
	Line     int    `json:"line"`
	Message  string `json:"message"`
	Fix      string `json:"fix"`
}

var (
	reInfiniteRepeat = regexp.MustCompile(`repeat\s*:\s*-1`)
	reMathRandom     = regexp.MustCompile(`\b(Math\.random|gsap\.utils\.random)\s*\(`)
	reWallClock      = regexp.MustCompile(`\b(Date\.now|performance\.now)\s*\(|new\s+Date\s*\(`)
	reScaleZero      = regexp.MustCompile(`\bscale[XY]?\s*:\s*0(\.0+)?\b`)
	reLinearEase     = regexp.MustCompile(`ease\s*:\s*["'](none|linear)["']`)
)

// LintMotionHTML scans a Motion / HTML artifact against deterministic
// frame-clock and motion-craft rules.
func LintMotionHTML(html string) []MotionIssue {
	var issues []MotionIssue
	lines := strings.Split(html, "\n")

	for i, line := range lines {
		ln := i + 1
		if reInfiniteRepeat.MatchString(line) {
			issues = append(issues, MotionIssue{
				Code:     "E_MOTION_INFINITE_REPEAT",
				Severity: "error",
				Line:     ln,
				Message:  "Infinite GSAP repeat (-1) breaks deterministic frame seeking.",
				Fix:      "Use a finite repeat count tied to scene duration or a closed-form sine.inOut drift.",
			})
		}
		if reMathRandom.MatchString(line) {
			issues = append(issues, MotionIssue{
				Code:     "E_MOTION_NONDETERMINISTIC_RNG",
				Severity: "error",
				Line:     ln,
				Message:  "Unseeded random call produces different pixels on every render.",
				Fix:      "Replace with window.ForgeMotion.prng(seed) for reproducible frames.",
			})
		}
		if reWallClock.MatchString(line) {
			issues = append(issues, MotionIssue{
				Code:     "E_MOTION_WALL_CLOCK",
				Severity: "error",
				Line:     ln,
				Message:  "Wall-clock read breaks deterministic scrubbing and MP4 capture.",
				Fix:      "Drive every visible value from timeline position / seek(timeSec).",
			})
		}
		if reScaleZero.MatchString(line) {
			issues = append(issues, MotionIssue{
				Code:     "W_MOTION_SCALE_FROM_ZERO",
				Severity: "warning",
				Line:     ln,
				Message:  "Entrances starting at scale 0 feel abrupt.",
				Fix:      "Start entrances at scale 0.85 with opacity 0 and subtle travel (40–120px).",
			})
		}
		if reLinearEase.MatchString(line) {
			issues = append(issues, MotionIssue{
				Code:     "W_MOTION_LINEAR_UI",
				Severity: "warning",
				Line:     ln,
				Message:  "Linear ease looks mechanical on UI/text entrances.",
				Fix:      "Use power3.out (land), power2.in (launch), or power2.inOut (move). Reserve linear for continuous spins/tickers.",
			})
		}
	}

	lower := strings.ToLower(html)
	if !strings.Contains(lower, "onseek") && !strings.Contains(lower, "seekto") && !strings.Contains(lower, "forgemotion") {
		issues = append(issues, MotionIssue{
			Code:     "W_MOTION_NO_SEEK_HOOK",
			Severity: "warning",
			Line:     1,
			Message:  "No deterministic seek hook detected (window.forgeStudio.onSeek or window.seekTo).",
			Fix:      "Register window.forgeStudio.onSeek((t) => tl.seek(t)) so the scrubber and MP4 exporter hit exact frames.",
		})
	}
	return issues
}

// CountMotionIssues returns (errors, warnings) totals.
func CountMotionIssues(issues []MotionIssue) (errors, warnings int) {
	for _, it := range issues {
		if it.Severity == "error" {
			errors++
		} else {
			warnings++
		}
	}
	return errors, warnings
}
