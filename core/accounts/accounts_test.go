package accounts

import (
	"testing"
	"time"
)

func TestAccountsManagerLifecycle(t *testing.T) {
	dir := t.TempDir()
	m, err := NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}

	// Default accounts are seeded for all 3 providers.
	for _, p := range AllProviders {
		list := m.List(p)
		if len(list) != 1 || !list[0].IsDefault || list[0].Name != "Default" {
			t.Fatalf("expected 1 Default account for %s, got %+v", p, list)
		}
	}

	// Add Work account for Antigravity.
	work, err := m.Add(ProviderAntigravity, "Work", "gemini_enterprise")
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if work.SignedIn || work.HomeDir == "" {
		t.Fatalf("expected new account signed out with isolated HomeDir, got %+v", work)
	}
	if err := m.SetSignedIn(work.ID, true, "Google AI Pro"); err != nil {
		t.Fatalf("SetSignedIn: %v", err)
	}

	// Project & per-chat resolution.
	m.SetProjectAccount("/proj/a", ProviderAntigravity, work.ID)
	resolved := m.ResolveAccountForChat("/proj/a", "", ProviderAntigravity)
	if resolved.ID != work.ID {
		t.Fatalf("expected project account %s, got %s", work.ID, resolved.ID)
	}
	env := m.EnvForAccount(ProviderAntigravity, work.ID)
	if env["GEMINI_HOME"] != work.HomeDir {
		t.Fatalf("expected GEMINI_HOME=%s, got %v", work.HomeDir, env)
	}

	// Limit tracking & NextAvailableAccount.
	def, _ := m.Get("default-antigravity")
	_ = m.SetSignedIn(def.ID, true, "")
	reset := time.Now().Add(time.Hour)
	m.MarkLimited(work.ID, "Usage Limit Reached", &reset)
	next, ok := m.NextAvailableAccount(ProviderAntigravity, work.ID)
	if !ok || next.ID != def.ID {
		t.Fatalf("expected NextAvailableAccount=%s, got %+v (ok=%v)", def.ID, next, ok)
	}

	// Cannot remove Default; removing Work resets project binding.
	if err := m.Remove(def.ID); err == nil {
		t.Fatal("expected error removing Default account")
	}
	if err := m.Remove(work.ID); err != nil {
		t.Fatalf("Remove work: %v", err)
	}
	if got := m.ProjectAccountID("/proj/a", ProviderAntigravity); got != "" {
		t.Fatalf("expected project binding cleared after Remove, got %q", got)
	}
}

func TestAccountsManagerZAIAPIKey(t *testing.T) {
	dir := t.TempDir()
	m, err := NewManager(dir)
	if err != nil {
		t.Fatalf("NewManager: %v", err)
	}
	if len(m.List(ProviderZAI)) != 0 {
		t.Fatalf("expected no default ZAI accounts initially")
	}
	acc, err := m.AddAPIKey(ProviderZAI, "Z.AI Work", "https://api.z.ai/api/coding/paas/v4", "sk-zai-secret", "Z.AI Global")
	if err != nil {
		t.Fatalf("AddAPIKey: %v", err)
	}
	if !acc.SignedIn || acc.AuthMethod != "api_key" || acc.APIKey != "sk-zai-secret" {
		t.Fatalf("unexpected ZAI account: %+v", acc)
	}
	if m.DefaultID(ProviderZAI) != acc.ID {
		t.Fatalf("expected first ZAI account to become default, got %s", m.DefaultID(ProviderZAI))
	}
	env := m.EnvForAccount(ProviderZAI, acc.ID)
	if env["ZAI_API_KEY"] != "sk-zai-secret" || env["ZAI_BASE_URL"] != "https://api.z.ai/api/coding/paas/v4" {
		t.Fatalf("unexpected ZAI env: %+v", env)
	}
	if err := m.UpdateCredentials(acc.ID, "https://open.bigmodel.cn/api/coding/paas/v4", "sk-zai-new", "BigModel CN"); err != nil {
		t.Fatalf("UpdateCredentials: %v", err)
	}
	updated, ok := m.Get(acc.ID)
	if !ok || updated.APIKey != "sk-zai-new" || updated.Plan != "BigModel CN" {
		t.Fatalf("expected updated credentials, got %+v", updated)
	}
	if err := m.Remove(acc.ID); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if len(m.List(ProviderZAI)) != 0 {
		t.Fatalf("expected 0 ZAI accounts after Remove")
	}
}
