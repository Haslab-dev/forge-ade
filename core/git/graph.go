package git

import (
	"bufio"
	"bytes"
	"context"
	"fmt"
	"os"
	"os/exec"
	"path/filepath"
	"strconv"
	"strings"
	"sync"
	"time"
)

type CommitNode struct {
	Hash        string    `json:"hash"`
	ShortHash   string    `json:"short_hash"`
	Parents     []string  `json:"parents"`
	AuthorName  string    `json:"author_name"`
	AuthorEmail string    `json:"author_email"`
	Timestamp   time.Time `json:"timestamp"`
	Message     string    `json:"message"`
	GraphPrefix string    `json:"graph_prefix"`
	Decorations string    `json:"decorations"`
	Status      string    `json:"status"`
}

type CommitGraphResult struct {
	Commits    []CommitNode `json:"commits"`
	TotalCount int          `json:"total_count"`
	HasMore    bool         `json:"has_more"`
	Offset     int          `json:"offset"`
	Limit      int          `json:"limit"`
}

type Engine struct {
	statusMu    sync.Mutex
	statusCache map[string]*statusEntry

	// Commit-count cache: `git rev-list --count --all` walks the entire
	// history and was spawned on every graph refresh; a short-TTL cache
	// keeps the graph panel cheap on large repos.
	countMu    sync.Mutex
	countCache map[string]graphCountEntry
}

// statusTTL caps how often git status is re-run per repo. Repeated reads
// (branch badge, explorer badges, git panel) hit the cached result instead of
// spawning a fresh `git status` every call, which pegged the CPU on large
// repos. Mutations (stage/commit/discard/...) invalidate the entry so the
// next call is always fresh.
const statusTTL = 5 * time.Second

// statusEntry tracks one git status run per repo. While in-flight it acts as
// a singleflight gate: concurrent callers share one `git status` spawn
// instead of N processes (which contended on .git/index.lock and made the
// app hang on large repos). After completion the result is cached until the
// TTL expires or a mutation invalidates it.
type statusEntry struct {
	res      *GitStatusResult
	err      error
	done     chan struct{} // non-nil while in-flight
	cachedAt time.Time
}

// invalidate drops the cached status for a repo so the next GetStatus
// re-runs git status. Call after any mutation (stage, commit, discard...) or
// after file-system changes that may affect the working tree.
func (e *Engine) invalidate(repoPath string) {
	if root, ok := FindRepoRoot(repoPath); ok {
		repoPath = root
	}
	e.statusMu.Lock()
	delete(e.statusCache, repoPath)
	e.statusMu.Unlock()
	// Committing/staging changes history totals; drop cached graph counts too.
	e.invalidateCommitGraphCount(repoPath)
	invalidateMainRepoPathCache()
}

// Invalidate drops the cached status for a repo, forcing the next GetStatus
// to re-run git status. Call when the working tree may have changed outside
// the Engine's own mutation methods (e.g. external file edits).
func (e *Engine) Invalidate(repoPath string) {
	e.invalidate(repoPath)
}

// InvalidateAll drops every cached status. Used by the lazy dirty sweep: file
// events only set a dirty flag, and the next status consumer clears the whole
// cache once so each repo re-runs at most once per TTL window.
func (e *Engine) InvalidateAll() {
	e.statusMu.Lock()
	e.statusCache = make(map[string]*statusEntry)
	e.statusMu.Unlock()
	invalidateMainRepoPathCache()
}

var (
	enrichedPathOnce sync.Once
	cachedPath       string
)

// graphCountTTL caps how long a `git rev-list --count` result stays cached.
const graphCountTTL = 60 * time.Second

type graphCountEntry struct {
	total    int
	cachedAt time.Time
}

func (e *Engine) cachedGraphCount(repoPath, revRange string) (int, bool) {
	e.countMu.Lock()
	defer e.countMu.Unlock()
	if e.countCache == nil {
		return 0, false
	}
	ent, ok := e.countCache[repoPath+"\x00"+revRange]
	if !ok || time.Since(ent.cachedAt) > graphCountTTL {
		return 0, false
	}
	return ent.total, true
}

func (e *Engine) storeGraphCount(repoPath, revRange string, total int) {
	e.countMu.Lock()
	defer e.countMu.Unlock()
	if e.countCache == nil {
		e.countCache = make(map[string]graphCountEntry)
	}
	e.countCache[repoPath+"\x00"+revRange] = graphCountEntry{total: total, cachedAt: time.Now()}
}

// invalidateCommitGraphCount drops cached commit counts for a repo so the
// next graph refresh recomputes totals after history-changing mutations.
func (e *Engine) invalidateCommitGraphCount(repoPath string) {
	prefix := repoPath + "\x00"
	e.countMu.Lock()
	for k := range e.countCache {
		if strings.HasPrefix(k, prefix) {
			delete(e.countCache, k)
		}
	}
	e.countMu.Unlock()
}

// EnrichedPath returns a PATH string that includes common installation directories
// (Homebrew, Linuxbrew, Cargo, Go, Bun, ~/.local/bin, Nix, etc.) so that desktop apps
// launched without an inherited terminal shell environment can reliably execute git,
// gh, glab, and other CLI tools.
func EnrichedPath() string {
	enrichedPathOnce.Do(func() {
		home, _ := os.UserHomeDir()
		extra := []string{
			"/opt/homebrew/bin",
			"/opt/homebrew/sbin",
			filepath.Join(home, "homebrew", "bin"),
			filepath.Join(home, "homebrew", "sbin"),
			"/usr/local/bin",
			"/usr/local/sbin",
			"/home/linuxbrew/.linuxbrew/bin",
			filepath.Join(home, ".local", "bin"),
			filepath.Join(home, "go", "bin"),
			filepath.Join(home, ".cargo", "bin"),
			filepath.Join(home, ".bun", "bin"),
			// Agent CLI install dirs. opencode/commandcode/cmd ship self-contained
			// binaries in these dot-dirs, and a Finder-launched GUI process never
			// inherits them from the shell PATH.
			filepath.Join(home, ".opencode", "bin"),
			filepath.Join(home, ".commandcode", "bin"),
			filepath.Join(home, ".cmd", "bin"),
			filepath.Join(home, ".nix-profile", "bin"),
			"/run/current-system/sw/bin",
			"/usr/bin",
			"/bin",
			"/usr/sbin",
			"/sbin",
		}
		currentPath := os.Getenv("PATH")
		for _, p := range extra {
			if p != "" && !strings.Contains(currentPath, p) {
				currentPath = p + string(os.PathListSeparator) + currentPath
			}
		}
		cachedPath = currentPath
	})
	return cachedPath
}

// gitCmd constructs an exec.Cmd configured for non-interactive git execution.
// GIT_TERMINAL_PROMPT=0 prevents git from stalling on interactive credential prompts.
// --no-pager and GIT_PAGER=cat prevent stalling on terminal paging.
func gitCmd(ctx context.Context, dir string, args ...string) *exec.Cmd {
	fullArgs := append([]string{"--no-pager"}, args...)
	cmd := exec.CommandContext(ctx, "git", fullArgs...)
	if dir != "" {
		cmd.Dir = dir
	}
	cmd.Env = append(os.Environ(), "PATH="+EnrichedPath(), "GIT_TERMINAL_PROMPT=0", "GIT_PAGER=cat", "PAGER=cat")
	return cmd
}

func NewEngine() *Engine {
	return &Engine{statusCache: make(map[string]*statusEntry)}
}

// GetCommitGraph fetches lightweight streaming git graph commits with pagination.
// Avoids memory leaks by relying on native C git stdout streaming instead of loading object graphs into RAM.
// GetBranches returns local branch names for the repo.
func (e *Engine) GetBranches(ctx context.Context, repoPath string) ([]string, error) {
	cmd := gitCmd(ctx, repoPath, "for-each-ref", "--format=%(refname:short)", "refs/heads")
	out, err := cmd.Output()
	if err != nil {
		return nil, err
	}
	var branches []string
	for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
		if line = strings.TrimSpace(line); line != "" {
			branches = append(branches, line)
		}
	}
	return branches, nil
}

func (e *Engine) GetCommitGraph(ctx context.Context, repoPath string, offset int, limit int, branch string) (*CommitGraphResult, error) {
	if limit <= 0 {
		limit = 50
	}
	if limit > 200 {
		limit = 200
	}

	revRange := "--all"
	if branch != "" {
		revRange = branch
	}

	// 1. Get total commit count. `rev-list --count --all` walks the entire
	// history; serve it from a short-TTL cache (invalidated by repo
	// mutations) so frequent graph refreshes stay cheap on large repos.
	totalCount := 0
	if cnt, ok := e.cachedGraphCount(repoPath, revRange); ok {
		totalCount = cnt
	} else {
		countCmd := gitCmd(ctx, repoPath, "rev-list", "--count", revRange)
		countOut, cerr := countCmd.Output()
		if cerr == nil {
			totalCount, _ = strconv.Atoi(strings.TrimSpace(string(countOut)))
			if totalCount > 0 {
				e.storeGraphCount(repoPath, revRange, totalCount)
			}
		}
	}

	// 2. Fetch paginated graph commits using format string. NUL separators
	// (git %x00) instead of "|": commit subjects may contain pipes, which
	// previously truncated the message. Format: marker, hash, parents,
	// author, email, timestamp, decorations, subject (subject LAST so a
	// pathological NUL inside it cannot displace the decorations).
	skipArg := fmt.Sprintf("--skip=%d", offset)
	maxArg := fmt.Sprintf("-n%d", limit)
	formatArg := "--format=format:GITCOMMIT%x00%H%x00%P%x00%an%x00%ae%x00%at%x00%D%x00%s"

	cmd := gitCmd(ctx, repoPath, "log", "--graph", "--oneline", skipArg, maxArg, formatArg, revRange)

	outBytes, err := cmd.CombinedOutput()
	if err != nil {
		return nil, fmt.Errorf("git log %s: %s", revRange, strings.TrimSpace(string(outBytes)))
	}

	scanner := bufio.NewScanner(bytes.NewReader(outBytes))
	var commits []CommitNode

	pushedSet, stashSet := commitStatusSets(ctx, repoPath, offset+limit+250)

	for scanner.Scan() {
		node, ok := parseGraphLine(scanner.Text())
		if !ok {
			continue
		}

		status := "local"
		if stashSet[node.Hash] {
			status = "stash"
		} else if pushedSet[node.Hash] {
			status = "pushed"
		}
		node.Status = status

		commits = append(commits, node)
	}

	hasMore := offset+len(commits) < totalCount

	return &CommitGraphResult{
		Commits:    commits,
		TotalCount: totalCount,
		HasMore:    hasMore,
		Offset:     offset,
		Limit:      limit,
	}, nil
}

// graphLineMarker starts every log record produced by GetCommitGraph's
// --format; anything before it on the line is --graph artwork.
const graphLineMarker = "GITCOMMIT\x00"

// parseGraphLine parses one `git log` line into a CommitNode. Splitting on
// NUL bytes keeps commit subjects intact even when they contain "|".
func parseGraphLine(line string) (CommitNode, bool) {
	idx := strings.Index(line, graphLineMarker)
	if idx == -1 {
		return CommitNode{}, false
	}

	parts := strings.Split(line[idx+len(graphLineMarker):], "\x00")
	// hash, parents, author, email, timestamp, decorations, subject(…)
	if len(parts) < 7 {
		return CommitNode{}, false
	}

	hash := parts[0]
	parentStr := parts[1]
	tsSec, err := strconv.ParseInt(parts[4], 10, 64)
	if err != nil {
		return CommitNode{}, false
	}

	var parents []string
	if strings.TrimSpace(parentStr) != "" {
		parents = strings.Split(parentStr, " ")
	}

	shortHash := hash
	if len(hash) >= 7 {
		shortHash = hash[:7]
	}

	return CommitNode{
		Hash:        hash,
		ShortHash:   shortHash,
		Parents:     parents,
		AuthorName:  parts[2],
		AuthorEmail: parts[3],
		Timestamp:   time.Unix(tsSec, 0),
		Decorations: parts[5],
		Message:     strings.Join(parts[6:], "\x00"),
		GraphPrefix: line[:idx],
	}, true
}

// commitStatusSets builds sets of commit hashes that are pushed (reachable from
// any remote-tracking branch) or the current stash tip.
func commitStatusSets(ctx context.Context, repoPath string, maxCommits int) (pushed, stash map[string]bool) {
	if maxCommits <= 0 {
		maxCommits = 300
	}
	pushed = make(map[string]bool, maxCommits)
	stash = map[string]bool{}

	// Remote-tracking refs (refs/remotes/*) → pushed commits (bounded to page window).
	refCmd := gitCmd(ctx, repoPath, "for-each-ref", "--format=%(refname)", "refs/remotes/")
	out, err := refCmd.Output()
	if err == nil {
		var refs []string
		for _, line := range strings.Split(strings.TrimSpace(string(out)), "\n") {
			if line != "" {
				refs = append(refs, line)
			}
		}
		if len(refs) > 0 {
			args := append([]string{"rev-list", fmt.Sprintf("--max-count=%d", maxCommits)}, refs...)
			revCmd := gitCmd(ctx, repoPath, args...)
			out, err := revCmd.Output()
			if err == nil {
				for _, h := range strings.Fields(string(out)) {
					pushed[h] = true
				}
			}
		}
	}

	// Stash tip (refs/stash) → stash commit.
	parseCmd := gitCmd(ctx, repoPath, "rev-parse", "--verify", "--quiet", "refs/stash")
	if tip, err := parseCmd.Output(); err == nil {
		if h := strings.TrimSpace(string(tip)); h != "" {
			stash[h] = true
		}
	}

	return pushed, stash
}

func cleanCommitHash(hash string) (string, string) {
	hash = strings.TrimSpace(hash)
	hash = strings.TrimPrefix(hash, "commit-")
	if strings.HasPrefix(hash, "commitfile-") {
		rest := strings.TrimPrefix(hash, "commitfile-")
		if idx := strings.Index(rest, "|"); idx != -1 {
			return strings.TrimSpace(rest[:idx]), strings.TrimSpace(rest[idx+1:])
		}
		return strings.TrimSpace(rest), ""
	}
	if idx := strings.Index(hash, "|"); idx != -1 {
		return strings.TrimSpace(hash[:idx]), strings.TrimSpace(hash[idx+1:])
	}
	return hash, ""
}

// GetCommitDiff retrieves diff details on demand for a single commit without keeping full diffs in RAM.
func (e *Engine) GetCommitDiff(ctx context.Context, repoPath string, hash string) (string, error) {
	cHash, _ := cleanCommitHash(hash)
	if cHash == "" {
		return "", fmt.Errorf("commit hash cannot be empty")
	}
	cmd := gitCmd(ctx, repoPath, "show", "--patch", "--stat", "-m", "--first-parent", cHash)
	out, err := cmd.CombinedOutput()
	if err != nil {
		cmdFallback := gitCmd(ctx, repoPath, "show", "--patch", "--stat", cHash)
		outFallback, errFallback := cmdFallback.CombinedOutput()
		if errFallback != nil {
			return "", fmt.Errorf("git show error: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return string(outFallback), nil
	}
	return string(out), nil
}

// GetCommitBody returns the full commit message (subject + body description).
func (e *Engine) GetCommitBody(ctx context.Context, repoPath string, hash string) (string, error) {
	cHash, _ := cleanCommitHash(hash)
	if cHash == "" {
		return "", fmt.Errorf("commit hash cannot be empty")
	}
	cmd := gitCmd(ctx, repoPath, "log", "-1", "--format=%B", cHash)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git log error: %w: %s", err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}

// GetCommitFileDiff returns the unified diff of a single file within a commit.
func (e *Engine) GetCommitFileDiff(ctx context.Context, repoPath string, hash string, path string) (string, error) {
	cHash, subPath := cleanCommitHash(hash)
	if path == "" && subPath != "" {
		path = subPath
	}
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "a/")
	path = strings.TrimPrefix(path, "b/")
	if cHash == "" || path == "" {
		return "", fmt.Errorf("commit hash and file path are required")
	}
	cmd := gitCmd(ctx, repoPath, "show", "--patch", "--stat", "-m", "--first-parent", cHash, "--", path)
	out, err := cmd.CombinedOutput()
	if err != nil {
		cmdFallback := gitCmd(ctx, repoPath, "show", "--patch", "--stat", cHash, "--", path)
		outFallback, errFallback := cmdFallback.CombinedOutput()
		if errFallback != nil {
			return "", fmt.Errorf("git show error: %w: %s", err, strings.TrimSpace(string(out)))
		}
		return string(outFallback), nil
	}
	return string(out), nil
}

// GetFileContentAtCommit returns the raw file content at a given commit.
func (e *Engine) GetFileContentAtCommit(ctx context.Context, repoPath string, hash string, path string) (string, error) {
	cHash, subPath := cleanCommitHash(hash)
	if path == "" && subPath != "" {
		path = subPath
	}
	path = strings.TrimSpace(path)
	path = strings.TrimPrefix(path, "a/")
	path = strings.TrimPrefix(path, "b/")
	if cHash == "" || path == "" {
		return "", fmt.Errorf("commit hash and file path are required")
	}
	ref := cHash + ":" + path
	cmd := gitCmd(ctx, repoPath, "show", ref)
	out, err := cmd.CombinedOutput()
	if err != nil {
		return "", fmt.Errorf("git show %s: %w: %s", ref, err, strings.TrimSpace(string(out)))
	}
	return string(out), nil
}
