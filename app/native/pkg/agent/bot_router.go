package agent

import (
	"fmt"
	"strings"
	"unicode/utf8"
)

// BotRouteMode determines whether a Bot DM message should be answered directly
// in the lightweight Home Chat session or delegated to a background Subagent.
type BotRouteMode string

const (
	// BotRouteDirect answers concisely inside the bot's persistent Home Chat
	// thread with full conversational memory and zero spawned subagents.
	BotRouteDirect BotRouteMode = "direct"

	// BotRouteSubagent delegates heavy/tool-based work to a dedicated background
	// subagent session so the Home Chat stays clean and low-context.
	BotRouteSubagent BotRouteMode = "subagent"
)

// BotRouteDecision is the output of RouteBotMessage.
type BotRouteDecision struct {
	Mode      BotRouteMode
	Reason    string
	TaskTitle string
}

// RouteBotMessage is the Meta Muse-style smart router for Bot DMs.
// It keeps casual chats, reactions, memory recall, and quick Q&A in the fast
// Home Chat thread, and delegates file/code/command/research/multi-step work
// to a background subagent task.
func RouteBotMessage(bot *BotProfile, text string) BotRouteDecision {
	raw := strings.TrimSpace(text)
	low := strings.ToLower(raw)
	clean := strings.Trim(low, ".!?,:;\"' ")

	if clean == "" {
		return BotRouteDecision{Mode: BotRouteDirect, Reason: "empty"}
	}

	// 1. Explicit delegation request always spawns a subagent.
	explicitDelegate := []string{
		"spawn subagent", "subagent", "sub-agent", "background task",
		"di background", "di belakang", "jalankan worker", "delegate",
		"delegasikan", "kerjakan paralel", "run in background",
	}
	for _, kw := range explicitDelegate {
		if strings.Contains(low, kw) {
			return BotRouteDecision{
				Mode:      BotRouteSubagent,
				Reason:    "explicit_delegate",
				TaskTitle: buildBotTaskTitle(raw),
			}
		}
	}

	// 2. Greetings, reactions, and short conversational pings stay direct.
	greetings := map[string]bool{
		"hi": true, "hi there": true, "hey": true, "hey there": true,
		"hello": true, "halo": true, "halo ges": true, "hai": true,
		"test": true, "test halo": true, "halo test": true, "ping": true,
		"yo": true, "ok": true, "oke": true, "okay": true, "sip": true,
		"siap": true, "mantap": true, "keren": true, "nice": true, "cool": true,
		"good": true, "thanks": true, "thank you": true, "thx": true, "ty": true,
		"makasih": true, "terima kasih": true, "waduh": true, "wkwk": true,
		"haha": true, "hmm": true, "oh": true, "iya": true, "ya": true,
		"tidak": true, "no": true, "yes": true, "apa kabar": true,
		"how are you": true, "good morning": true, "selamat pagi": true,
		"selamat siang": true, "selamat sore": true, "selamat malam": true,
	}
	if greetings[clean] || utf8.RuneCountInString(clean) <= 5 {
		return BotRouteDecision{Mode: BotRouteDirect, Reason: "greeting_or_reaction"}
	}

	// 3. Conversation memory / identity / meta Q&A stays direct in Home Chat.
	memoryPatterns := []string{
		"what i ask before", "what did i ask", "tadi saya tanya",
		"sebelumnya saya tanya", "tanya apa tadi", "what did we discuss",
		"who are you", "siapa kamu", "what can you do", "bisa apa saja",
		"how are you", "apa kabar", "remember", "ingat tidak", "summarize our chat",
		"ringkas chat", "summary of our chat", "earlier message", "pesan sebelumnya",
	}
	for _, pat := range memoryPatterns {
		if strings.Contains(low, pat) {
			return BotRouteDecision{Mode: BotRouteDirect, Reason: "memory_or_meta_qa"}
		}
	}

	// 4. Strong action/tool/code/system indicators delegate to a Subagent.
	actionKeywords := []string{
		"cek storage", "check storage", "disk usage", "df -h", "hapus ", "delete ",
		"remove ", "uninstall", "simulator", "runtime", "cleanup", "bersihkan",
		"build", "compile", "go test", "go build", "npm ", "bun ", "yarn ",
		"run test", "jalankan test", "fix bug", "perbaiki bug", "refactor",
		"implement", "implementasi", "review pr", "review diff", "code review",
		"audit", "scan repo", "grep", "cari di codebase", "search codebase",
		"git ", "commit", "push ", "pull ", "clone ", "branch", "merge ", "worktree",
		"deploy", "cloudflare", "vercel", "create repo", "bikin repo", "buat repo",
		"pindahkan", "migrate", "edit file", "update file", "tulis file", "write file",
		"benchmark", "scrape", "browse ", "buka url", "ssh ", "docker",
		"investigate", "investigasi", "analyze repo", "analisis repo", "debug ",
		"install ", "upgrade ",
	}
	for _, kw := range actionKeywords {
		if strings.Contains(low, kw) {
			return BotRouteDecision{
				Mode:      BotRouteSubagent,
				Reason:    "action_or_tool_work",
				TaskTitle: buildBotTaskTitle(raw),
			}
		}
	}

	// File paths, URLs, or code blocks strongly imply tool/subagent inspection.
	if strings.Contains(raw, "https://") || strings.Contains(raw, "http://") ||
		strings.Contains(raw, "~/") || strings.Contains(raw, "```") ||
		looksLikeFilePath(raw) {
		return BotRouteDecision{
			Mode:      BotRouteSubagent,
			Reason:    "resource_or_code_ref",
			TaskTitle: buildBotTaskTitle(raw),
		}
	}

	// 5. Orchestrator bots delegate longer multi-step goals by default.
	words := strings.Fields(raw)
	if bot != nil && bot.IsOrchestrator && len(words) >= 8 {
		return BotRouteDecision{
			Mode:      BotRouteSubagent,
			Reason:    "orchestrator_goal",
			TaskTitle: buildBotTaskTitle(raw),
		}
	}

	// 6. Default: direct concise conversational reply in Home Chat!
	return BotRouteDecision{Mode: BotRouteDirect, Reason: "conversational_qa"}
}

func looksLikeFilePath(s string) bool {
	for _, tok := range strings.Fields(s) {
		t := strings.Trim(tok, ".,:;()[]{}\"'`")
		if strings.Contains(t, "/") && len(t) >= 5 {
			return true
		}
		for _, ext := range []string{".go", ".ts", ".tsx", ".js", ".json", ".md", ".yaml", ".yml", ".py", ".sh"} {
			if strings.HasSuffix(strings.ToLower(t), ext) && len(t) > len(ext) {
				return true
			}
		}
	}
	return false
}

func buildBotTaskTitle(prompt string) string {
	s := strings.TrimSpace(strings.ReplaceAll(prompt, "\n", " "))
	r := []rune(s)
	if len(r) > 48 {
		return strings.TrimSpace(string(r[:48])) + "…"
	}
	return s
}

// FormatDirectChatPrompt adds a light Muse-style nudge when routing a turn
// directly in the Home Chat so replies remain crisp and low-context.
func FormatDirectChatPrompt(bot *BotProfile, userText string) string {
	persona := ""
	if bot != nil {
		persona = strings.TrimSpace(bot.FormatPersonaInstructions())
	}
	nudge := "Response mode: DIRECT CHAT. Give a concise, natural, helpful answer using conversation history. Do not run tools or invent background tasks unless explicitly required."
	if persona != "" {
		return fmt.Sprintf("%s\n\n%s\n\n---\n\n%s", persona, nudge, strings.TrimSpace(userText))
	}
	return fmt.Sprintf("%s\n\n---\n\n%s", nudge, strings.TrimSpace(userText))
}
