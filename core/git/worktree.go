package git

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"path/filepath"
	"strings"
	"sync"
	"time"
)

// GitWorktreeInfo represents a linked or main git worktree.
type GitWorktreeInfo struct {
	Path       string `json:"path"`
	Head       string `json:"head"`
	Branch     string `json:"branch"`
	IsBare     bool   `json:"isBare"`
	IsDetached bool   `json:"isDetached"`
	IsLocked   bool   `json:"isLocked"`
	LockReason string `json:"lockReason"`
	Prunable   string `json:"prunable"`
}

// ListWorktrees returns all linked and main worktrees for the repository.
func ListWorktrees(ctx context.Context, repoPath string) ([]GitWorktreeInfo, error) {
	out, err := gitCmd(ctx, repoPath, "worktree", "list", "--porcelain").Output()
	if err != nil {
		return nil, fmt.Errorf("git worktree list: %w", err)
	}

	var worktrees []GitWorktreeInfo
	var current GitWorktreeInfo

	scanner := bufio.NewScanner(strings.NewReader(string(out)))
	for scanner.Scan() {
		line := strings.TrimSpace(scanner.Text())
		if line == "" {
			if current.Path != "" {
				worktrees = append(worktrees, current)
				current = GitWorktreeInfo{}
			}
			continue
		}

		parts := strings.SplitN(line, " ", 2)
		key := parts[0]
		val := ""
		if len(parts) > 1 {
			val = parts[1]
		}

		switch key {
		case "worktree":
			current.Path = val
		case "HEAD":
			current.Head = val
		case "branch":
			current.Branch = strings.TrimPrefix(val, "refs/heads/")
		case "bare":
			current.IsBare = true
		case "detached":
			current.IsDetached = true
		case "locked":
			current.IsLocked = true
			current.LockReason = val
		case "prunable":
			current.Prunable = val
		}
	}

	if current.Path != "" {
		worktrees = append(worktrees, current)
	}

	return worktrees, nil
}

// CreateWorktree creates a new linked worktree at targetPath.
func CreateWorktree(ctx context.Context, repoPath string, targetPath string, branch string, createBranch bool) error {
	return CreateWorktreeFrom(ctx, repoPath, targetPath, branch, "", createBranch)
}

// CreateWorktreeFrom creates a new linked worktree at targetPath, optionally
// branching from baseBranch when createBranch is true.
func CreateWorktreeFrom(ctx context.Context, repoPath string, targetPath string, branch string, baseBranch string, createBranch bool) error {
	if err := os.MkdirAll(filepath.Dir(targetPath), 0755); err != nil {
		return fmt.Errorf("create worktree parent dir: %w", err)
	}

	args := []string{"worktree", "add"}
	if createBranch && branch != "" {
		args = append(args, "-b", branch, targetPath)
		if strings.TrimSpace(baseBranch) != "" {
			args = append(args, strings.TrimSpace(baseBranch))
		}
	} else if branch != "" {
		args = append(args, targetPath, branch)
	} else {
		args = append(args, targetPath)
	}

	out, err := gitCmd(ctx, repoPath, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git worktree add failed: %s: %w", strings.TrimSpace(string(out)), err)
	}
	invalidateMainRepoPathCache()
	return nil
}

const mainRepoCacheTTL = 30 * time.Second

type mainRepoCacheEntry struct {
	resolved string
	cachedAt time.Time
}

var (
	mainRepoCacheMu sync.RWMutex
	mainRepoCache   = make(map[string]mainRepoCacheEntry)
)

func invalidateMainRepoPathCache() {
	mainRepoCacheMu.Lock()
	clear(mainRepoCache)
	mainRepoCacheMu.Unlock()
}

// ResolveMainRepoPath resolves a linked git worktree path (or a subdirectory
// inside one) back to its canonical main repository root without spawning a
// git subprocess. If path is not inside a linked worktree (or is remote), it
// returns path unchanged.
//
// Results are cached with a short TTL because UI render loops resolve project
// names for every recent workspace and session on each frame.
func ResolveMainRepoPath(path string) string {
	clean := strings.TrimSpace(path)
	if clean == "" || strings.HasPrefix(clean, "ssh://") {
		return path
	}
	now := time.Now()
	mainRepoCacheMu.RLock()
	if ent, ok := mainRepoCache[path]; ok && now.Sub(ent.cachedAt) < mainRepoCacheTTL {
		mainRepoCacheMu.RUnlock()
		return ent.resolved
	}
	mainRepoCacheMu.RUnlock()

	resolved := resolveMainRepoPathUncached(path, clean)
	mainRepoCacheMu.Lock()
	if len(mainRepoCache) >= 1024 {
		clear(mainRepoCache)
	}
	mainRepoCache[path] = mainRepoCacheEntry{resolved: resolved, cachedAt: now}
	mainRepoCacheMu.Unlock()
	return resolved
}

func resolveMainRepoPathUncached(path, clean string) string {
	cur := filepath.Clean(clean)
	for {
		dotGit := filepath.Join(cur, ".git")
		info, err := os.Stat(dotGit)
		if err == nil {
			if info.IsDir() {
				// Already in the main repository root.
				return path
			}
			// Linked worktrees have a .git file containing "gitdir: <path>".
			data, rerr := os.ReadFile(dotGit)
			if rerr != nil {
				return path
			}
			line := strings.TrimSpace(string(data))
			if !strings.HasPrefix(line, "gitdir:") {
				return path
			}
			gitDir := strings.TrimSpace(strings.TrimPrefix(line, "gitdir:"))
			if !filepath.IsAbs(gitDir) {
				gitDir = filepath.Join(cur, gitDir)
			}
			gitDir = filepath.Clean(gitDir)
			if commonBytes, cerr := os.ReadFile(filepath.Join(gitDir, "commondir")); cerr == nil {
				commonRel := strings.TrimSpace(string(commonBytes))
				if commonRel != "" {
					commonDir := commonRel
					if !filepath.IsAbs(commonDir) {
						commonDir = filepath.Join(gitDir, commonDir)
					}
					commonDir = filepath.Clean(commonDir)
					if filepath.Base(commonDir) == ".git" {
						return filepath.Dir(commonDir)
					}
				}
			}
			marker := string(filepath.Separator) + ".git" + string(filepath.Separator) + "worktrees" + string(filepath.Separator)
			if idx := strings.Index(gitDir, marker); idx > 0 {
				return gitDir[:idx]
			}
			return path
		}
		parent := filepath.Dir(cur)
		if parent == cur {
			break
		}
		cur = parent
	}
	return path
}

// RemoveWorktree deletes a linked worktree.
func RemoveWorktree(ctx context.Context, repoPath string, targetPath string, force bool) error {
	args := []string{"worktree", "remove"}
	if force {
		args = append(args, "--force")
	}
	args = append(args, targetPath)

	out, err := gitCmd(ctx, repoPath, args...).CombinedOutput()
	if err != nil {
		return fmt.Errorf("git worktree remove failed: %s: %w", strings.TrimSpace(string(out)), err)
	}
	invalidateMainRepoPathCache()
	return nil
}

// PruneWorktrees cleans up stale worktree administrative data.
func PruneWorktrees(ctx context.Context, repoPath string) error {
	out, err := gitCmd(ctx, repoPath, "worktree", "prune").CombinedOutput()
	if err != nil {
		return fmt.Errorf("git worktree prune failed: %s: %w", strings.TrimSpace(string(out)), err)
	}
	invalidateMainRepoPathCache()
	return nil
}
