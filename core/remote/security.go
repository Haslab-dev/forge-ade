package remote

import (
	"errors"
	"fmt"
	"net/http"
	"net/url"
	"os"
	"path/filepath"
	"strings"
)

var (
	ErrForbiddenMutation = errors.New("view_only role cannot perform mutating operations")
	ErrPathOutsideRoot   = errors.New("path is outside workspace root")
)

// OriginPolicy enforces strict exact-match Origin validation for CORS and WebSockets.
// Wildcard entries such as "*" or "*.pages.dev" are never permitted.
type OriginPolicy struct {
	allowed      map[string]struct{}
	hostPatterns []string
}

// NewOriginPolicy builds an OriginPolicy from explicit origin strings
// (e.g. "https://forge-remote.pages.dev"). Any wildcard or malformed entry is ignored.
func NewOriginPolicy(origins []string) *OriginPolicy {
	p := &OriginPolicy{
		allowed: make(map[string]struct{}),
	}
	seenHosts := make(map[string]struct{})
	for _, raw := range origins {
		norm, host, ok := normalizeExactOrigin(raw)
		if !ok {
			continue
		}
		p.allowed[norm] = struct{}{}
		if _, exists := seenHosts[host]; !exists {
			seenHosts[host] = struct{}{}
			p.hostPatterns = append(p.hostPatterns, host)
		}
	}
	return p
}

func normalizeExactOrigin(raw string) (origin string, host string, ok bool) {
	trimmed := strings.TrimSpace(raw)
	trimmed = strings.TrimRight(trimmed, "/")
	if trimmed == "" || strings.ContainsAny(trimmed, "*?[]") {
		return "", "", false
	}
	u, err := url.Parse(trimmed)
	if err != nil || u.Scheme == "" || u.Host == "" {
		return "", "", false
	}
	if u.Scheme != "https" && u.Scheme != "http" {
		return "", "", false
	}
	if u.Path != "" || u.RawQuery != "" || u.Fragment != "" {
		return "", "", false
	}
	return u.Scheme + "://" + u.Host, u.Host, true
}

// IsAllowed reports whether origin exactly matches one of the configured origins.
func (p *OriginPolicy) IsAllowed(origin string) bool {
	if p == nil || origin == "" {
		return false
	}
	_, ok := p.allowed[origin]
	return ok
}

// CheckRequest returns true if the request has no Origin header (non-browser client)
// or if its Origin header exactly matches an allowed origin.
func (p *OriginPolicy) CheckRequest(r *http.Request) bool {
	origin := r.Header.Get("Origin")
	if origin == "" {
		return true
	}
	return p.IsAllowed(origin)
}

// HostPatterns returns exact host patterns safe to pass to websocket.AcceptOptions.OriginPatterns.
func (p *OriginPolicy) HostPatterns() []string {
	if p == nil || len(p.hostPatterns) == 0 {
		return nil
	}
	out := make([]string, len(p.hostPatterns))
	copy(out, p.hostPatterns)
	return out
}

// CORSMiddleware enforces strict Origin checking and sets CORS headers only
// for exact-match allowed origins.
func CORSMiddleware(policy *OriginPolicy, next http.Handler) http.Handler {
	return http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		origin := r.Header.Get("Origin")
		if origin != "" {
			if policy == nil || !policy.IsAllowed(origin) {
				http.Error(w, "origin not allowed", http.StatusForbidden)
				return
			}
			w.Header().Set("Access-Control-Allow-Origin", origin)
			w.Header().Add("Vary", "Origin")
			w.Header().Set("Access-Control-Allow-Methods", "GET, POST, OPTIONS")
			w.Header().Set("Access-Control-Allow-Headers", "Authorization, Content-Type")
			w.Header().Set("Access-Control-Max-Age", "3600")
		}

		if r.Method == http.MethodOptions {
			w.WriteHeader(http.StatusNoContent)
			return
		}

		next.ServeHTTP(w, r)
	})
}

// RequireMutation returns ErrForbiddenMutation if role cannot perform mutations.
func RequireMutation(role Role) error {
	if !role.CanMutate() {
		return ErrForbiddenMutation
	}
	return nil
}

// ConfinePath resolves target relative to workspaceRoot (or validates an absolute
// target) and guarantees the resulting path does not escape workspaceRoot.
func ConfinePath(workspaceRoot, target string) (string, error) {
	if strings.TrimSpace(workspaceRoot) == "" {
		return "", errors.New("workspace root is not configured")
	}

	absRoot, err := filepath.Abs(workspaceRoot)
	if err != nil {
		return "", fmt.Errorf("resolve workspace root: %w", err)
	}
	if resolvedRoot, err := filepath.EvalSymlinks(absRoot); err == nil {
		absRoot = resolvedRoot
	}

	cleaned := strings.TrimSpace(target)
	if cleaned == "" || cleaned == "." {
		return absRoot, nil
	}

	var candidate string
	if filepath.IsAbs(cleaned) {
		candidate = filepath.Clean(cleaned)
	} else {
		candidate = filepath.Join(absRoot, cleaned)
	}

	if !isWithinRoot(absRoot, candidate) {
		return "", ErrPathOutsideRoot
	}

	// If the target exists, resolve symlinks and re-check containment.
	if resolvedTarget, err := filepath.EvalSymlinks(candidate); err == nil {
		if !isWithinRoot(absRoot, resolvedTarget) {
			return "", ErrPathOutsideRoot
		}
		return resolvedTarget, nil
	} else if !errors.Is(err, os.ErrNotExist) {
		return "", fmt.Errorf("inspect target path: %w", err)
	}

	// For non-existent targets, check the nearest existing ancestor for symlink escape.
	anc := candidate
	for {
		parent := filepath.Dir(anc)
		if parent == anc {
			break
		}
		anc = parent
		if resolvedAnc, err := filepath.EvalSymlinks(anc); err == nil {
			if !isWithinRoot(absRoot, resolvedAnc) {
				return "", ErrPathOutsideRoot
			}
			break
		}
	}

	return candidate, nil
}

func isWithinRoot(root, candidate string) bool {
	rel, err := filepath.Rel(root, candidate)
	if err != nil {
		return false
	}
	if rel == "." {
		return true
	}
	return rel != ".." && !strings.HasPrefix(rel, ".."+string(filepath.Separator))
}
