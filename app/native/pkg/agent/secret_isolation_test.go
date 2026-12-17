package agent

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestSaveIsolatedSecretToEnv(t *testing.T) {
	dir := t.TempDir()
	envPath := filepath.Join(dir, ".env")
	if err := os.WriteFile(envPath, []byte("EXISTING=1\nAPI_KEY=old\n"), 0o600); err != nil {
		t.Fatal(err)
	}

	if err := SaveIsolatedSecretToEnv(dir, ".env", "API_KEY", "super-secret-val"); err != nil {
		t.Fatalf("SaveIsolatedSecretToEnv: %v", err)
	}
	if err := SaveIsolatedSecretToEnv(dir, ".env", "NEW_TOKEN", "tok123"); err != nil {
		t.Fatalf("SaveIsolatedSecretToEnv new var: %v", err)
	}

	raw, err := os.ReadFile(envPath)
	if err != nil {
		t.Fatal(err)
	}
	got := string(raw)
	if !strings.Contains(got, "EXISTING=1") || !strings.Contains(got, "API_KEY=super-secret-val") || !strings.Contains(got, "NEW_TOKEN=tok123") {
		t.Fatalf("unexpected .env content:\n%s", got)
	}
	if strings.Contains(got, "API_KEY=old") {
		t.Fatalf("expected old API_KEY to be replaced, got:\n%s", got)
	}
}
