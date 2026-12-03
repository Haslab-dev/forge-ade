package ui

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"time"

	"github.com/egoist/mygo"
	"github.com/egoist/mygo/ui"
	"github.com/hasdev/forge-ade/app/native/pkg/agent"
)

// FormatSessionMarkdown renders an AgentSession into a clean Markdown document.
func FormatSessionMarkdown(sess *agent.AgentSession) string {
	if sess == nil {
		return ""
	}
	var b strings.Builder
	b.WriteString("# " + sess.Title + "\n\n")
	b.WriteString(fmt.Sprintf("- **Session ID:** `%s`\n", sess.ID))
	if sess.Model != "" {
		b.WriteString(fmt.Sprintf("- **Model:** `%s`\n", sess.Model))
	}
	if sess.WorkspacePath != "" {
		b.WriteString(fmt.Sprintf("- **Workspace:** `%s`\n", sess.WorkspacePath))
	}
	b.WriteString(fmt.Sprintf("- **Exported:** %s\n\n---\n\n", time.Now().Format(time.RFC3339)))

	for _, m := range sess.Messages {
		if m == nil {
			continue
		}
		role := strings.ToUpper(m.Role[:1]) + m.Role[1:]
		b.WriteString("## " + role + "\n\n")
		if strings.TrimSpace(m.Text) != "" {
			b.WriteString(strings.TrimSpace(m.Text) + "\n\n")
		}
		if len(m.Tools) > 0 {
			b.WriteString("### Tools\n")
			for _, t := range m.Tools {
				if t == nil {
					continue
				}
				b.WriteString(fmt.Sprintf("- `%s` (%s)", t.ToolName, t.Status))
				if t.Command != "" {
					b.WriteString(" — `" + t.Command + "`")
				}
				b.WriteString("\n")
			}
			b.WriteString("\n")
		}
	}
	return b.String()
}

// exportActiveSessionMarkdown copies the formatted session Markdown to clipboard
// and writes a backup copy under .forge/exports/.
func (a *AppUI) exportActiveSessionMarkdown(c *ui.Context) {
	if a.Agent == nil {
		return
	}
	sess := a.Agent.ActiveSession()
	if sess == nil {
		return
	}
	md := FormatSessionMarkdown(sess)
	mygo.Clipboard.WriteText(md)

	root := a.activeWorkspaceRoot()
	if root != "" {
		expDir := filepath.Join(root, ".forge", "exports")
		if os.MkdirAll(expDir, 0o755) == nil {
			outPath := filepath.Join(expDir, sess.ID+".md")
			_ = os.WriteFile(outPath, []byte(md), 0o644)
			if c != nil {
				c.AddToast(ui.Toast{Title: "Session Exported", Description: "Copied to clipboard & saved to .forge/exports/" + sess.ID + ".md", Type: "success"})
			}
			return
		}
	}
	if c != nil {
		c.AddToast(ui.Toast{Title: "Session Exported", Description: "Copied Markdown transcript to clipboard", Type: "success"})
	}
}
