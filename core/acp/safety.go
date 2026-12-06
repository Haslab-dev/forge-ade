package acp

import (
	"fmt"
	"path/filepath"
	"regexp"
	"strings"
)

var destructiveCmdPatterns = []struct {
	re     *regexp.Regexp
	reason string
}{
	{regexp.MustCompile(`(?i)\brm\s+(-[a-z]*r[a-z]*f|-[a-z]*f[a-z]*r|--recursive\s+--force|--force\s+--recursive)\b`), "recursive force delete (rm -rf)"},
	{regexp.MustCompile(`(?i)\brm\s+-[a-z]*r[a-z]*\s+(/|~|\$HOME)\b`), "recursive delete targeting root or home directory"},
	{regexp.MustCompile(`(?i)\bgit\s+push\b[^\n]*(\s--force\b|\s-f\b|--force-with-lease)`), "force push (git push --force)"},
	{regexp.MustCompile(`(?i)\bgit\s+reset\s+--hard\b`), "hard git reset (git reset --hard)"},
	{regexp.MustCompile(`(?i)\b(drop\s+table|drop\s+database|truncate\s+table)\b`), "destructive SQL statement (DROP/TRUNCATE)"},
	{regexp.MustCompile(`(?i)\b(mkfs(\.[a-z0-9]+)?|dd\s+if=)\b`), "low-level disk/filesystem command"},
}

// CheckDestructiveAction inspects a tool call and its arguments against
// ForgeADE's Full-Access Safety Policy Layer (CR-SEC-01). It returns
// (true, reason) when the action is high-risk (destructive command or
// modification outside workspaceDir) and not matched by whitelist.
func CheckDestructiveAction(workspaceDir, toolName string, args map[string]any, whitelist []string) (bool, string) {
	if len(args) == 0 {
		return false, ""
	}
	isWhitelisted := func(candidate string) bool {
		if candidate == "" || len(whitelist) == 0 {
			return false
		}
		lc := strings.ToLower(candidate)
		for _, entry := range whitelist {
			e := strings.ToLower(strings.TrimSpace(entry))
			if e != "" && strings.Contains(lc, e) {
				return true
			}
		}
		return false
	}

	// 1. Inspect command/script arguments for destructive shell or SQL patterns.
	for _, key := range []string{"command", "cmd", "CommandLine", "script", "input", "sql", "query"} {
		raw, ok := args[key]
		if !ok {
			continue
		}
		cmd, ok := raw.(string)
		if !ok || strings.TrimSpace(cmd) == "" {
			continue
		}
		if isWhitelisted(cmd) {
			continue
		}
		for _, pat := range destructiveCmdPatterns {
			if pat.re.MatchString(cmd) {
				return true, fmt.Sprintf("Safety Guardrail: %s detected in %s", pat.reason, toolName)
			}
		}
	}

	// 2. Inspect file-path arguments on write/edit/delete/move tools for
	// modifications outside the active workspace directory.
	toolLower := strings.ToLower(toolName)
	isWriteLike := strings.Contains(toolLower, "write") ||
		strings.Contains(toolLower, "edit") ||
		strings.Contains(toolLower, "replace") ||
		strings.Contains(toolLower, "delete") ||
		strings.Contains(toolLower, "remove") ||
		strings.Contains(toolLower, "mkdir") ||
		strings.Contains(toolLower, "move") ||
		strings.Contains(toolLower, "rename")
	if isWriteLike && strings.TrimSpace(workspaceDir) != "" {
		absWs, errWs := filepath.Abs(filepath.Clean(workspaceDir))
		if errWs == nil {
			for _, key := range []string{"path", "file_path", "filePath", "TargetFile", "AbsolutePath", "dest", "target"} {
				raw, ok := args[key]
				if !ok {
					continue
				}
				p, ok := raw.(string)
				if !ok || strings.TrimSpace(p) == "" {
					continue
				}
				if isWhitelisted(p) {
					continue
				}
				target := p
				if !filepath.IsAbs(target) {
					target = filepath.Join(absWs, target)
				}
				absTarget, errT := filepath.Abs(filepath.Clean(target))
				if errT != nil {
					continue
				}
				rel, errRel := filepath.Rel(absWs, absTarget)
				if errRel != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) {
					return true, fmt.Sprintf("Safety Guardrail: %s targets path outside active workspace (%s)", toolName, p)
				}
			}
		}
	}

	return false, ""
}
