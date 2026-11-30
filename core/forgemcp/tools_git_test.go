package forgemcp

import (
	"context"
	"encoding/json"
	"os"
	"os/exec"
	"path/filepath"
	"testing"
)

func TestGitWorktreeMCPTools(t *testing.T) {
	tmpDir := t.TempDir()
	repoDir := filepath.Join(tmpDir, "demo-app")
	if err := os.MkdirAll(repoDir, 0755); err != nil {
		t.Fatal(err)
	}

	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = repoDir
		cmd.Env = append(os.Environ(),
			"GIT_AUTHOR_NAME=Test",
			"GIT_AUTHOR_EMAIL=test@example.com",
			"GIT_COMMITTER_NAME=Test",
			"GIT_COMMITTER_EMAIL=test@example.com",
		)
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run("init")
	run("config", "user.name", "Test")
	run("config", "user.email", "test@example.com")
	if err := os.WriteFile(filepath.Join(repoDir, "README.md"), []byte("# demo\n"), 0644); err != nil {
		t.Fatal(err)
	}
	run("add", "README.md")
	run("commit", "-m", "init")

	srv := NewServer(repoDir)
	srv.RegisterGitTools(nil)

	ctx := context.Background()

	// 1. Create worktree via MCP tool
	createRes, err := srv.handlers["forge_git_worktree_create"](ctx, map[string]interface{}{
		"branch": "feat/auth",
	})
	if err != nil || createRes.IsError {
		t.Fatalf("forge_git_worktree_create failed: err=%v res=%+v", err, createRes)
	}
	var created struct {
		OK         bool   `json:"ok"`
		TargetPath string `json:"targetPath"`
		Branch     string `json:"branch"`
	}
	if err := json.Unmarshal([]byte(createRes.Content[0].Text), &created); err != nil {
		t.Fatal(err)
	}
	if !created.OK || created.Branch != "feat/auth" {
		t.Fatalf("unexpected create output: %+v", created)
	}

	// 2. List worktrees from inside the new worktree; mainRepo must resolve to repoDir
	listRes, err := srv.handlers["forge_git_worktree_list"](ctx, map[string]interface{}{
		"repo_path": created.TargetPath,
	})
	if err != nil || listRes.IsError {
		t.Fatalf("forge_git_worktree_list failed: err=%v res=%+v", err, listRes)
	}
	var listed struct {
		MainRepo  string        `json:"mainRepo"`
		Worktrees []interface{} `json:"worktrees"`
	}
	if err := json.Unmarshal([]byte(listRes.Content[0].Text), &listed); err != nil {
		t.Fatal(err)
	}
	if len(listed.Worktrees) != 2 {
		t.Fatalf("expected 2 worktrees, got %d", len(listed.Worktrees))
	}

	// 3. Remove worktree
	rmRes, err := srv.handlers["forge_git_worktree_remove"](ctx, map[string]interface{}{
		"target_path": created.TargetPath,
		"force":       true,
	})
	if err != nil || rmRes.IsError {
		t.Fatalf("forge_git_worktree_remove failed: err=%v res=%+v", err, rmRes)
	}
}

func TestSessionContextIsolation(t *testing.T) {
	defaultWs := t.TempDir()
	sessionWs := t.TempDir()

	srv := NewServer(defaultWs)
	srv.RegisterBoardTools(nil)
	srv.RegisterWorkspaceTools(nil)

	ctx := WithSessionContext(context.Background(), "sess-room-3", sessionWs)
	if got := SessionIDFromContext(ctx); got != "sess-room-3" {
		t.Fatalf("SessionIDFromContext = %q, want sess-room-3", got)
	}
	if got := srv.resolveWorkspaceCtx(ctx); got != sessionWs {
		t.Fatalf("resolveWorkspaceCtx = %q, want %q", got, sessionWs)
	}

	res, err := srv.handlers["forge_board_create_task"](ctx, map[string]interface{}{
		"title": "Isolated Task",
	})
	if err != nil || res.IsError {
		t.Fatalf("forge_board_create_task failed: err=%v res=%+v", err, res)
	}

	// Board file must be created in sessionWs, NOT defaultWs.
	if _, err := os.Stat(filepath.Join(sessionWs, ".forge", "board_tasks.json")); err != nil {
		t.Fatalf("expected board_tasks.json in sessionWs: %v", err)
	}
	if _, err := os.Stat(filepath.Join(defaultWs, ".forge", "board_tasks.json")); !os.IsNotExist(err) {
		t.Fatalf("expected no board_tasks.json in defaultWs, got err=%v", err)
	}
}
