package remote

import (
	"path/filepath"
	"strings"
	"testing"
)

func TestEnvironmentStoreCRUD(t *testing.T) {
	storePath := filepath.Join(t.TempDir(), "remote_environments.json")
	store, err := NewEnvironmentStore(storePath)
	if err != nil {
		t.Fatalf("NewEnvironmentStore: %v", err)
	}

	env, err := store.Add(RemoteEnvironment{
		Name: "Prod VPS",
		Kind: EnvKindSSH,
		Host: "ubuntu@10.0.0.5",
	})
	if err != nil {
		t.Fatalf("Add: %v", err)
	}
	if env.ID == "" || env.SSHPort != 22 || env.RemotePort != 42115 {
		t.Fatalf("unexpected defaults: %+v", env)
	}

	store.SetStatus(env.ID, "online", "http://127.0.0.1:51234", 51234, "")
	store.SetAutoReconnect(env.ID, true)
	store.CacheChats(env.ID, []CachedChatSummary{
		{ID: "c1", Title: "Deploy API", Model: "claude-sonnet", Snippet: "/srv/api"},
	})
	got, ok := store.Get(env.ID)
	if !ok || got.Status != "online" || got.LocalPort != 51234 || !got.AutoReconnect || len(got.CachedChats) != 1 {
		t.Fatalf("unexpected stored env: %+v (ok=%v)", got, ok)
	}

	// Reload from disk to verify persistence.
	reloaded, err := NewEnvironmentStore(storePath)
	if err != nil {
		t.Fatalf("reload: %v", err)
	}
	if len(reloaded.List()) != 1 {
		t.Fatalf("expected 1 persisted environment, got %d", len(reloaded.List()))
	}

	if err := reloaded.Remove(env.ID); err != nil {
		t.Fatalf("Remove: %v", err)
	}
	if len(reloaded.List()) != 0 {
		t.Fatalf("expected 0 environments after remove")
	}
}

func TestBuildSSHTunnelArgsAndSystemdUnit(t *testing.T) {
	args, err := BuildSSHTunnelArgs(RemoteEnvironment{
		Host:       "dev@vps.example.com",
		SSHPort:    2222,
		RemotePort: 42115,
	}, 14215)
	if err != nil {
		t.Fatalf("BuildSSHTunnelArgs: %v", err)
	}
	joined := strings.Join(args, " ")
	if !strings.Contains(joined, "-L 127.0.0.1:14215:127.0.0.1:42115") || !strings.Contains(joined, "-p 2222") {
		t.Fatalf("unexpected ssh args: %s", joined)
	}

	unit := BuildSystemdServiceUnit(42115)
	if !strings.Contains(unit, "forge-ade daemon --foreground --listen 127.0.0.1:42115") {
		t.Fatalf("unexpected systemd unit:\n%s", unit)
	}
}
