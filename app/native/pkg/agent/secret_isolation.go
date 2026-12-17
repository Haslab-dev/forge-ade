package agent

import (
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
)

// SecretRequest represents a pending secret/API-key prompt from an agent
// that writes directly to a git-ignored .env file without leaking into chat.
type SecretRequest struct {
	ID      string `json:"id"`
	VarName string `json:"varName"`
	Label   string `json:"label"`
	Reason  string `json:"reason,omitempty"`
	EnvFile string `json:"envFile,omitempty"`
}

// IsGitIgnored reports whether relPath is ignored by git in workspacePath.
// If workspacePath is not a git repository, it returns true so local non-git
// projects can still store .env secrets.
func IsGitIgnored(workspacePath, relPath string) bool {
	if strings.TrimSpace(workspacePath) == "" {
		return false
	}
	if _, err := os.Stat(filepath.Join(workspacePath, ".git")); err != nil {
		return true
	}
	cmd := exec.Command("git", "-C", workspacePath, "check-ignore", "-q", relPath)
	return cmd.Run() == nil
}

// SaveIsolatedSecretToEnv writes varName=value into <workspacePath>/<envRelPath>
// (defaulting to ".env"), replacing any existing line for varName while
// preserving all other lines. In git repositories, it refuses to write if the
// target file is not git-ignored.
func SaveIsolatedSecretToEnv(workspacePath, envRelPath, varName, value string) error {
	ws := strings.TrimSpace(workspacePath)
	if ws == "" {
		return fmt.Errorf("workspace path is required")
	}
	rel := strings.TrimSpace(envRelPath)
	if rel == "" {
		rel = ".env"
	}
	rel = filepath.Clean(rel)
	if filepath.IsAbs(rel) || strings.HasPrefix(rel, "..") {
		return fmt.Errorf("invalid env file path %q", envRelPath)
	}
	key := strings.TrimSpace(varName)
	if key == "" || strings.ContainsAny(key, "=\r\n ") {
		return fmt.Errorf("invalid environment variable name %q", varName)
	}
	if !IsGitIgnored(ws, rel) {
		return fmt.Errorf("%s is not git-ignored; add it to .gitignore first", rel)
	}

	target := filepath.Join(ws, rel)
	var lines []string
	if data, err := os.ReadFile(target); err == nil {
		lines = strings.Split(strings.ReplaceAll(string(data), "\r\n", "\n"), "\n")
	}

	prefix := key + "="
	replaced := false
	cleanVal := strings.ReplaceAll(strings.ReplaceAll(value, "\r", ""), "\n", "")
	newLine := prefix + cleanVal
	for i, l := range lines {
		trimmed := strings.TrimSpace(l)
		if strings.HasPrefix(trimmed, prefix) {
			lines[i] = newLine
			replaced = true
			break
		}
	}
	if !replaced {
		if len(lines) > 0 && lines[len(lines)-1] == "" {
			lines[len(lines)-1] = newLine
			lines = append(lines, "")
		} else {
			lines = append(lines, newLine)
		}
	}

	content := strings.Join(lines, "\n")
	if !strings.HasSuffix(content, "\n") {
		content += "\n"
	}
	return os.WriteFile(target, []byte(content), 0o600)
}
