package forgemcp

import (
	"context"
	"fmt"
	"path/filepath"
	"strings"

	internalgit "github.com/hasdev/forge-ade/core/git"
)

// RegisterGitTools registers git worktree, PR/MR review/merge, and conflict
// resolution tools on the MCP server so coordinator, coder, and reviewer agents
// can collaborate across branches without shelling out ad-hoc.
func (s *Server) RegisterGitTools(engine *internalgit.Engine) {
	if engine == nil {
		engine = internalgit.NewEngine()
	}

	resolveRepo := func(ctx context.Context, args map[string]interface{}) string {
		if rp := getString(args, "repo_path"); rp != "" {
			return rp
		}
		return s.resolveWorkspaceCtx(ctx)
	}

	s.RegisterTool(Tool{
		Name:        "forge_git_worktree_list",
		Description: "List all main and linked git worktrees for the repository.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"repo_path": map[string]interface{}{"type": "string", "description": "Optional repository or worktree path (defaults to active workspace)"},
			},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		repo := internalgit.ResolveMainRepoPath(resolveRepo(ctx, args))
		trees, err := internalgit.ListWorktrees(ctx, repo)
		if err != nil {
			return swarmErrResult(err), nil
		}
		return jsonTextResult(map[string]interface{}{
			"mainRepo":  repo,
			"worktrees": trees,
		})
	})

	s.RegisterTool(Tool{
		Name:        "forge_git_worktree_create",
		Description: "Create an isolated linked git worktree for a branch (optionally branching from base_branch).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"branch":        map[string]interface{}{"type": "string", "description": "Branch name for the worktree (e.g. feat/auth)"},
				"base_branch":   map[string]interface{}{"type": "string", "description": "Optional base branch/ref to branch from when create_branch is true"},
				"target_path":   map[string]interface{}{"type": "string", "description": "Optional directory path (defaults to sibling <repo>-<branch>)"},
				"create_branch": map[string]interface{}{"type": "boolean", "description": "Create a new branch (default true)"},
				"repo_path":     map[string]interface{}{"type": "string", "description": "Optional repository path (defaults to active workspace)"},
			},
			"required": []string{"branch"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		repo := internalgit.ResolveMainRepoPath(resolveRepo(ctx, args))
		branch := getString(args, "branch")
		if branch == "" {
			return swarmErrResult(fmt.Errorf("branch is required")), nil
		}
		targetPath := getString(args, "target_path")
		if targetPath == "" {
			safeBranch := strings.ReplaceAll(strings.Trim(branch, "/"), "/", "-")
			targetPath = filepath.Join(filepath.Dir(repo), filepath.Base(repo)+"-"+safeBranch)
		}
		createBranch := true
		if v, ok := args["create_branch"].(bool); ok {
			createBranch = v
		}
		baseBranch := getString(args, "base_branch")
		if err := internalgit.CreateWorktreeFrom(ctx, repo, targetPath, branch, baseBranch, createBranch); err != nil {
			return swarmErrResult(err), nil
		}
		return jsonTextResult(map[string]interface{}{
			"ok":         true,
			"mainRepo":   repo,
			"targetPath": targetPath,
			"branch":     branch,
			"baseBranch": baseBranch,
		})
	})

	s.RegisterTool(Tool{
		Name:        "forge_git_worktree_remove",
		Description: "Remove a linked git worktree after its branch has been merged or discarded.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"target_path": map[string]interface{}{"type": "string", "description": "Path to the linked worktree directory to remove"},
				"force":       map[string]interface{}{"type": "boolean", "description": "Force removal even if worktree has untracked/modified files"},
				"repo_path":   map[string]interface{}{"type": "string", "description": "Optional main repository path (defaults to active workspace)"},
			},
			"required": []string{"target_path"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		repo := internalgit.ResolveMainRepoPath(resolveRepo(ctx, args))
		targetPath := getString(args, "target_path")
		if targetPath == "" {
			return swarmErrResult(fmt.Errorf("target_path is required")), nil
		}
		force, _ := args["force"].(bool)
		if err := internalgit.RemoveWorktree(ctx, repo, targetPath, force); err != nil {
			return swarmErrResult(err), nil
		}
		return jsonTextResult(map[string]interface{}{"ok": true, "removed": targetPath})
	})

	s.RegisterTool(Tool{
		Name:        "forge_git_pr_list",
		Description: "List GitHub Pull Requests or GitLab Merge Requests for the repository.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"state":     map[string]interface{}{"type": "string", "description": "Filter by state: open | closed | merged | all (default open)"},
				"repo_path": map[string]interface{}{"type": "string", "description": "Optional repository path"},
			},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		repo := internalgit.ResolveMainRepoPath(resolveRepo(ctx, args))
		state := getString(args, "state")
		if state == "" {
			state = "open"
		}
		prs, err := engine.GetPullRequests(ctx, repo, state)
		if err != nil {
			return swarmErrResult(err), nil
		}
		return jsonTextResult(map[string]interface{}{"pullRequests": prs})
	})

	s.RegisterTool(Tool{
		Name:        "forge_git_pr_detail",
		Description: "Get detailed metadata, changed files, comments, and reviews for a Pull Request / Merge Request.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"pr_number": map[string]interface{}{"type": "integer", "description": "PR or MR number"},
				"repo_path": map[string]interface{}{"type": "string", "description": "Optional repository path"},
			},
			"required": []string{"pr_number"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		prNum := intArg(args, "pr_number")
		if prNum <= 0 {
			return swarmErrResult(fmt.Errorf("pr_number must be > 0")), nil
		}
		detail, err := engine.GetPullRequestDetail(ctx, internalgit.ResolveMainRepoPath(resolveRepo(ctx, args)), prNum)
		if err != nil {
			return swarmErrResult(err), nil
		}
		return jsonTextResult(detail)
	})

	s.RegisterTool(Tool{
		Name:        "forge_git_pr_diff",
		Description: "Get the unified diff patch for a Pull Request / Merge Request.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"pr_number": map[string]interface{}{"type": "integer", "description": "PR or MR number"},
				"repo_path": map[string]interface{}{"type": "string", "description": "Optional repository path"},
			},
			"required": []string{"pr_number"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		prNum := intArg(args, "pr_number")
		if prNum <= 0 {
			return swarmErrResult(fmt.Errorf("pr_number must be > 0")), nil
		}
		diff, err := engine.GetPullRequestDiff(ctx, internalgit.ResolveMainRepoPath(resolveRepo(ctx, args)), prNum)
		if err != nil {
			return swarmErrResult(err), nil
		}
		return TextResult(diff), nil
	})

	s.RegisterTool(Tool{
		Name:        "forge_git_pr_create",
		Description: "Create a GitHub Pull Request or GitLab Merge Request from head branch to base branch.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"title":     map[string]interface{}{"type": "string", "description": "PR/MR title"},
				"body":      map[string]interface{}{"type": "string", "description": "PR/MR description"},
				"base":      map[string]interface{}{"type": "string", "description": "Target base branch (e.g. main)"},
				"head":      map[string]interface{}{"type": "string", "description": "Source feature branch (e.g. feat/auth)"},
				"draft":     map[string]interface{}{"type": "boolean", "description": "Create as draft PR/MR"},
				"repo_path": map[string]interface{}{"type": "string", "description": "Optional repository path"},
			},
			"required": []string{"title", "head"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		title := getString(args, "title")
		head := getString(args, "head")
		if title == "" || head == "" {
			return swarmErrResult(fmt.Errorf("title and head are required")), nil
		}
		draft, _ := args["draft"].(bool)
		pr, err := engine.CreatePullRequest(
			ctx,
			internalgit.ResolveMainRepoPath(resolveRepo(ctx, args)),
			title,
			getString(args, "body"),
			getString(args, "base"),
			head,
			draft,
		)
		if err != nil {
			return swarmErrResult(err), nil
		}
		return jsonTextResult(pr)
	})

	s.RegisterTool(Tool{
		Name:        "forge_git_pr_review",
		Description: "Submit a formal review (approve, request_changes, or comment) on a Pull Request / Merge Request.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"pr_number": map[string]interface{}{"type": "integer", "description": "PR or MR number"},
				"action":    map[string]interface{}{"type": "string", "description": "approve | request_changes | comment", "enum": []string{"approve", "request_changes", "comment"}},
				"body":      map[string]interface{}{"type": "string", "description": "Review summary or feedback"},
				"repo_path": map[string]interface{}{"type": "string", "description": "Optional repository path"},
			},
			"required": []string{"pr_number", "action"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		prNum := intArg(args, "pr_number")
		action := getString(args, "action")
		if prNum <= 0 || action == "" {
			return swarmErrResult(fmt.Errorf("pr_number and action are required")), nil
		}
		if err := engine.ReviewPullRequest(ctx, internalgit.ResolveMainRepoPath(resolveRepo(ctx, args)), prNum, action, getString(args, "body")); err != nil {
			return swarmErrResult(err), nil
		}
		return jsonTextResult(map[string]interface{}{"ok": true, "prNumber": prNum, "action": action})
	})

	s.RegisterTool(Tool{
		Name:        "forge_git_pr_merge",
		Description: "Merge an approved Pull Request / Merge Request.",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"pr_number": map[string]interface{}{"type": "integer", "description": "PR or MR number"},
				"method":    map[string]interface{}{"type": "string", "description": "merge | squash | rebase (default merge)", "enum": []string{"merge", "squash", "rebase"}},
				"repo_path": map[string]interface{}{"type": "string", "description": "Optional repository path"},
			},
			"required": []string{"pr_number"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		prNum := intArg(args, "pr_number")
		if prNum <= 0 {
			return swarmErrResult(fmt.Errorf("pr_number must be > 0")), nil
		}
		method := getString(args, "method")
		if method == "" {
			method = "merge"
		}
		out, err := engine.MergePullRequest(ctx, internalgit.ResolveMainRepoPath(resolveRepo(ctx, args)), prNum, method)
		if err != nil {
			return swarmErrResult(err), nil
		}
		return jsonTextResult(map[string]interface{}{"ok": true, "prNumber": prNum, "method": method, "output": out})
	})

	s.RegisterTool(Tool{
		Name:        "forge_git_conflict_resolve",
		Description: "Resolve a merge conflict on a file in a repository or worktree (ours, theirs, or mark after manual edit).",
		InputSchema: map[string]interface{}{
			"type": "object",
			"properties": map[string]interface{}{
				"path":      map[string]interface{}{"type": "string", "description": "Conflicted file path relative to repo/worktree"},
				"action":    map[string]interface{}{"type": "string", "description": "ours | theirs | mark", "enum": []string{"ours", "theirs", "mark"}},
				"repo_path": map[string]interface{}{"type": "string", "description": "Repository or worktree path (defaults to active workspace)"},
			},
			"required": []string{"path", "action"},
		},
	}, func(ctx context.Context, args map[string]interface{}) (*ToolCallResult, error) {
		p := getString(args, "path")
		action := getString(args, "action")
		if p == "" || action == "" {
			return swarmErrResult(fmt.Errorf("path and action are required")), nil
		}
		repo := resolveRepo(ctx, args)
		if err := engine.ResolveConflict(ctx, repo, p, action); err != nil {
			return swarmErrResult(err), nil
		}
		return jsonTextResult(map[string]interface{}{"ok": true, "path": p, "action": action})
	})
}

func intArg(args map[string]interface{}, key string) int {
	if args == nil {
		return 0
	}
	switch v := args[key].(type) {
	case int:
		return v
	case int64:
		return int(v)
	case float64:
		return int(v)
	default:
		return 0
	}
}
