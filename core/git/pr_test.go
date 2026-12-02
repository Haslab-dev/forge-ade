package git

import (
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestParseGitRemoteGitHubHTTPS(t *testing.T) {
	src := ParseGitRemote("origin", "https://github.com/Haslab-dev/forge-ade.git")
	if src.Provider != "github" || !src.IsGitHub || src.IsGitLab {
		t.Fatalf("provider = %q", src.Provider)
	}
	if src.Host != "github.com" || src.Owner != "Haslab-dev" || src.Repo != "forge-ade" {
		t.Fatalf("host=%q owner=%q repo=%q", src.Host, src.Owner, src.Repo)
	}
	if src.WebURL != "https://github.com/Haslab-dev/forge-ade" {
		t.Fatalf("webURL = %q", src.WebURL)
	}
	if !strings.HasSuffix(src.PullsURL, "/pulls") {
		t.Fatalf("pullsURL = %q", src.PullsURL)
	}
}

func TestParseGitRemoteGitLabSSH(t *testing.T) {
	src := ParseGitRemote("origin", "git@gitlab.com:mygroup/myproject.git")
	if src.Provider != "gitlab" || !src.IsGitLab {
		t.Fatalf("provider = %q", src.Provider)
	}
	if src.Owner != "mygroup" || src.Repo != "myproject" {
		t.Fatalf("owner=%q repo=%q", src.Owner, src.Repo)
	}
	if !strings.HasSuffix(src.PullsURL, "/-/merge_requests") {
		t.Fatalf("pullsURL = %q", src.PullsURL)
	}
}

func TestParseGitRemoteSelfHostedGitLab(t *testing.T) {
	src := ParseGitRemote("origin", "ssh://git@gitlab.mycompany.com:2222/team/sub/repo.git")
	if !src.IsGitLab || src.Host != "gitlab.mycompany.com" {
		t.Fatalf("host=%q provider=%q", src.Host, src.Provider)
	}
	if src.Owner != "team/sub" || src.Repo != "repo" {
		t.Fatalf("owner=%q repo=%q", src.Owner, src.Repo)
	}
}

func TestParseGitRemoteGeneric(t *testing.T) {
	src := ParseGitRemote("upstream", "https://git.example.com/org/repo")
	if src.Provider != "generic" || src.IsGitHub || src.IsGitLab {
		t.Fatalf("provider = %q", src.Provider)
	}
	if src.Repo != "repo" || src.Owner != "org" {
		t.Fatalf("owner=%q repo=%q", src.Owner, src.Repo)
	}
}

func TestParseGitRemoteConfiguredGlabHost(t *testing.T) {
	dir := t.TempDir()
	cfg := "git_protocol: https\nhosts:\n    gitlab.com:\n        api_protocol: https\n    git.custom.co.id:\n        api_protocol: https\n"
	if err := os.WriteFile(filepath.Join(dir, "config.yml"), []byte(cfg), 0o600); err != nil {
		t.Fatal(err)
	}
	t.Setenv("GLAB_CONFIG_DIR", dir)

	src := ParseGitRemote("origin", "https://git.custom.co.id/team/app.git")
	if src.Provider != "gitlab" || !src.IsGitLab || src.IsGitHub {
		t.Fatalf("expected gitlab provider for configured glab host, got provider=%q isGitLab=%v", src.Provider, src.IsGitLab)
	}
	if !strings.HasSuffix(src.PullsURL, "/-/merge_requests") {
		t.Fatalf("pullsURL = %q", src.PullsURL)
	}
}

func TestParseGitRemoteGlabHostEnv(t *testing.T) {
	t.Setenv("GITLAB_HOST", "git.env-custom.org")
	src := ParseGitRemote("origin", "git@git.env-custom.org:org/repo.git")
	if src.Provider != "gitlab" || !src.IsGitLab {
		t.Fatalf("expected gitlab provider from GITLAB_HOST, got provider=%q isGitLab=%v", src.Provider, src.IsGitLab)
	}
}

func TestEnrichedPathIncludesUserHomebrew(t *testing.T) {
	home, err := os.UserHomeDir()
	if err != nil || home == "" {
		t.Skip("no user home dir")
	}
	want := filepath.Join(home, "homebrew", "bin")
	if !strings.Contains(EnrichedPath(), want) {
		t.Fatalf("EnrichedPath() missing %q", want)
	}
}

func TestGlabMRListArgs(t *testing.T) {
	cases := []struct {
		state    string
		wantFlag string
	}{
		{"open", ""},
		{"opened", ""},
		{"all", "--all"},
		{"closed", "--closed"},
		{"merged", "--merged"},
	}
	for _, tc := range cases {
		args := strings.Join(glabMRListArgs(tc.state), " ")
		if strings.Contains(args, "--state") {
			t.Fatalf("state=%q produced invalid --state flag: %q", tc.state, args)
		}
		if tc.wantFlag != "" && !strings.Contains(args, tc.wantFlag) {
			t.Fatalf("state=%q expected %q in %q", tc.state, tc.wantFlag, args)
		}
	}
}
