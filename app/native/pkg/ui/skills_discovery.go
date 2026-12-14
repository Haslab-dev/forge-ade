package ui

import (
	"os"
	"path/filepath"
	"regexp"
	"sort"
	"strings"
)

var validSkillNameRe = regexp.MustCompile(`^[a-z0-9]+(-[a-z0-9]+)*$`)

type discoveredSkill struct {
	Name        string
	Description string
	Path        string
	Scope       string // "project" | "global"
	Source      string // ".agents/skills" | "~/.agents/skills" | "~/.claude/skills" | "plugin"
}

func isValidSkillName(name string) bool {
	return validSkillNameRe.MatchString(name)
}

func parseSkillMarkdown(path, folderName string) (name, desc string, ok bool) {
	raw, err := os.ReadFile(path)
	if err != nil {
		return "", "", false
	}
	text := strings.ReplaceAll(string(raw), "\r\n", "\n")
	name = folderName
	if strings.HasPrefix(text, "---\n") {
		if end := strings.Index(text[4:], "\n---"); end >= 0 {
			fm := text[4 : 4+end]
			for _, line := range strings.Split(fm, "\n") {
				trim := strings.TrimSpace(line)
				if strings.HasPrefix(trim, "name:") {
					val := strings.TrimSpace(strings.TrimPrefix(trim, "name:"))
					val = strings.Trim(val, `"'`)
					if val != "" {
						name = val
					}
				} else if strings.HasPrefix(trim, "description:") {
					val := strings.TrimSpace(strings.TrimPrefix(trim, "description:"))
					// Skip multi-line YAML descriptions (>- / |).
					if val == ">-" || val == ">" || val == "|" || val == "|-" {
						desc = ""
					} else {
						desc = strings.Trim(val, `"'`)
					}
				}
			}
		}
	}
	if !isValidSkillName(name) {
		return "", "", false
	}
	return name, desc, true
}

func scanSkillsDir(dir, scope, source string, seen map[string]bool, out *[]discoveredSkill) {
	if dir == "" {
		return
	}
	entries, err := os.ReadDir(dir)
	if err != nil {
		return
	}
	for _, ent := range entries {
		if !ent.IsDir() {
			continue
		}
		skillFile := filepath.Join(dir, ent.Name(), "SKILL.md")
		name, desc, ok := parseSkillMarkdown(skillFile, ent.Name())
		if !ok || seen[name] {
			continue
		}
		seen[name] = true
		*out = append(*out, discoveredSkill{
			Name:        name,
			Description: desc,
			Path:        skillFile,
			Scope:       scope,
			Source:      source,
		})
	}
}

// discoverAllSkills returns skills ordered by precedence:
// 1. Project (.agents/skills/)
// 2. Global (~/.agents/skills/)
// 3. Claude Code (~/.claude/skills/)
// 4. Built-in / RakitKode SkillMgr
func (a *AppUI) discoverAllSkills() []discoveredSkill {
	seen := map[string]bool{}
	var out []discoveredSkill

	if a.Workspace != nil && a.Workspace.RootDir != "" && !strings.HasPrefix(a.Workspace.RootDir, "ssh://") {
		scanSkillsDir(filepath.Join(a.Workspace.RootDir, ".agents", "skills"), "project", ".agents/skills", seen, &out)
	}
	if home, err := os.UserHomeDir(); err == nil && home != "" {
		scanSkillsDir(filepath.Join(home, ".agents", "skills"), "global", "~/.agents/skills", seen, &out)
		scanSkillsDir(filepath.Join(home, ".claude", "skills"), "global", "~/.claude/skills", seen, &out)
	}
	if a.Engine != nil && a.Engine.SkillMgr != nil {
		for _, sk := range a.Engine.SkillMgr.List() {
			if seen[sk.Name] {
				continue
			}
			seen[sk.Name] = true
			sc := "global"
			if string(sk.Scope) == "project" || string(sk.Scope) == "workspace" {
				sc = "project"
			}
			out = append(out, discoveredSkill{
				Name:        sk.Name,
				Description: sk.Description,
				Path:        sk.Path,
				Scope:       sc,
				Source:      string(sk.Scope),
			})
		}
	}
	sort.Slice(out, func(i, j int) bool {
		if out[i].Scope != out[j].Scope {
			return out[i].Scope == "project"
		}
		return strings.ToLower(out[i].Name) < strings.ToLower(out[j].Name)
	})
	return out
}
