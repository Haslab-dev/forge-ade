package agent

import (
	"testing"
)

func TestBotGroupStoreRoundTripAndMembers(t *testing.T) {
	dir := t.TempDir()
	st := NewBotGroupStore(dir)

	g := st.Create(BotGroup{
		Name:         "Engineering",
		LeadBotID:    "bot-lead",
		MemberBotIDs: []string{"bot-lead", "bot-qa"},
		WhoAnswers:   "lead",
		BeforeAct:    "ask",
		MaxHandoffs:  3,
	})
	if g == nil || g.ID == "" {
		t.Fatal("expected created group with ID")
	}

	st.AddMember(g.ID, "bot-rev")
	st.AppendMessage(g.ID, BotGroupMessage{
		SenderKind: "user",
		Text:       "hello <think>hidden</think> team",
		Mentions:   []string{"bot-lead"},
	})
	st.AppendMessage(g.ID, BotGroupMessage{
		SenderKind: "bot",
		BotID:      "bot-lead",
		Text:       "Summary ready.<tool_call>bash ls</tool_call>",
		Approval: &BotGroupApproval{
			ID:      "appr-1",
			Title:   "Run tests",
			Summary: "Execute go test ./...",
		},
	})

	// Reload from disk and verify persistence + summary-only stripping.
	st2 := NewBotGroupStore(dir)
	got := st2.Get(g.ID)
	if got == nil {
		t.Fatal("expected reloaded group")
	}
	if len(got.MemberBotIDs) != 3 {
		t.Fatalf("expected 3 members, got %d", len(got.MemberBotIDs))
	}
	if len(got.Messages) != 2 {
		t.Fatalf("expected 2 messages, got %d", len(got.Messages))
	}
	if got.Messages[0].Text != "hello  team" {
		t.Fatalf("expected think block stripped, got %q", got.Messages[0].Text)
	}
	if got.Messages[1].Text != "Summary ready." {
		t.Fatalf("expected tool_call stripped, got %q", got.Messages[1].Text)
	}

	// Resolve approval.
	appr := st2.ResolveApproval(g.ID, got.Messages[1].ID, "approved")
	if appr == nil || !appr.Resolved || appr.Decision != "approved" {
		t.Fatalf("expected resolved approved card, got %+v", appr)
	}

	// Remove lead shifts lead cleanly.
	st2.RemoveMember(g.ID, "bot-lead")
	if st2.Get(g.ID).LeadBotID == "bot-lead" {
		t.Fatal("expected lead reassigned after removing lead")
	}
}

func TestBotGroupMentionsAndRouting(t *testing.T) {
	bots := []*BotProfile{
		{ID: "nina", Name: "Nina", Role: "Lead"},
		{ID: "raka", Name: "Raka", Role: "Review"},
		{ID: "mia", Name: "Mia", Role: "QA", Paused: true},
	}

	mentions := ParseBotMentions("Hey @Raka and @nina check @Mia", bots)
	if len(mentions) != 3 {
		t.Fatalf("expected 3 mentions, got %v", mentions)
	}

	g := &BotGroup{
		ID:           "g1",
		Name:         "Team",
		LeadBotID:    "nina",
		MemberBotIDs: []string{"nina", "raka", "mia"},
		WhoAnswers:   "lead",
		BeforeAct:    "ask",
		MaxHandoffs:  3,
	}

	// Lead mode without mention picks lead.
	targets := RouteGroupTargets(g, BotGroupMessage{SenderKind: "user", Text: "status?"}, bots, 0)
	if len(targets) != 1 || targets[0] != "nina" {
		t.Fatalf("expected [nina], got %v", targets)
	}

	// Explicit mention skips paused bot and self.
	targets = RouteGroupTargets(g, BotGroupMessage{SenderKind: "bot", BotID: "nina", Mentions: []string{"nina", "raka", "mia"}}, bots, 1)
	if len(targets) != 1 || targets[0] != "raka" {
		t.Fatalf("expected [raka], got %v", targets)
	}

	// Hand-off cap blocks further bot turns.
	targets = RouteGroupTargets(g, BotGroupMessage{SenderKind: "bot", BotID: "nina", Mentions: []string{"raka"}}, bots, 3)
	if len(targets) != 0 {
		t.Fatalf("expected empty targets at handoff cap, got %v", targets)
	}

	// All mode returns all unpaused members.
	g.WhoAnswers = "all"
	targets = RouteGroupTargets(g, BotGroupMessage{SenderKind: "user", Text: "hi"}, bots, 0)
	if len(targets) != 2 {
		t.Fatalf("expected 2 unpaused targets in all mode, got %v", targets)
	}

	// Mention-only returns empty without mentions.
	g.WhoAnswers = "mention_only"
	targets = RouteGroupTargets(g, BotGroupMessage{SenderKind: "user", Text: "hi"}, bots, 0)
	if len(targets) != 0 {
		t.Fatalf("expected 0 targets in mention_only mode, got %v", targets)
	}
}
