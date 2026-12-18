package nextprompt

import (
	"strings"
	"testing"
)

func TestBuildContextAndPrompt(t *testing.T) {
	if got := BuildContext([]Message{{Role: "user", Text: "run tests"}}); got != "" {
		t.Fatalf("expected empty context without assistant reply, got %q", got)
	}
	msgs := []Message{
		{Role: "user", Text: "fix bug 1"},
		{Role: "assistant", Text: "fixed bug 1"},
		{Role: "user", Text: "run tests"},
		{Role: "assistant", Text: "all tests pass; ready to commit?"},
	}
	ctx := BuildContext(msgs)
	if !strings.Contains(ctx, "User: run tests") || !strings.Contains(ctx, "Agent: all tests pass") {
		t.Fatalf("unexpected context: %q", ctx)
	}
	prompt := Prompt(ctx)
	if !strings.Contains(prompt, "<session>\n"+ctx+"\n</session>") {
		t.Fatalf("prompt missing wrapped session context")
	}
}

func TestParse(t *testing.T) {
	cases := []struct {
		name string
		in   string
		want string
	}{
		{"plain", `{"message": "Commit these changes."}`, "Commit these changes."},
		{"with prose", "Sure:\n```json\n{\"message\": \"Run go test ./core/...\"}\n```", "Run go test ./core/..."},
		{"null", `{"message": null}`, ""},
		{"slash rejected", `{"message": "/clear"}`, ""},
		{"label stripped", `{"message": "User: Looks good, push it"}`, "Looks good, push it"},
		{"multiline collapsed", `{"message": "Run   tests\nnow"}`, "Run tests now"},
		{"no json", "nothing here", ""},
		{"max chars", `{"message": "` + strings.Repeat("a", MaxChars+40) + `"}`, strings.Repeat("a", MaxChars)},
	}
	for _, tc := range cases {
		if got := Parse(tc.in); got != tc.want {
			t.Errorf("%s: got %q, want %q", tc.name, got, tc.want)
		}
	}
}
