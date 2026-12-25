package workflow

import (
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"os"
	"os/exec"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
	"github.com/Shashank0701-byte/readme-bot/internal/engine"
)

func TestResolveModes(t *testing.T) {
	cfg := config.Default()

	// Unprotected push -> direct
	r := Resolve(cfg, EventContext{EventName: "push", Branch: "main"}, func(string) (bool, error) { return false, nil })
	if r.Mode != "direct" {
		t.Fatalf("got %s, want direct", r.Mode)
	}

	// Protected push -> rolling-pr
	r = Resolve(cfg, EventContext{EventName: "push", Branch: "main", Token: "t", RepoSlug: "a/b"}, func(string) (bool, error) { return true, nil })
	if r.Mode != "rolling-pr" {
		t.Fatalf("got %s, want rolling-pr", r.Mode)
	}

	// Integration branch configured -> promotion-aware
	cfg.Branches.Integration = "staging"
	r = Resolve(cfg, EventContext{EventName: "push", Branch: "main"}, nil)
	if r.Mode != "promotion-aware" {
		t.Fatalf("got %s, want promotion-aware", r.Mode)
	}

	// PR targeting staging -> promotion-aware
	r = Resolve(cfg, EventContext{EventName: "pull_request", BaseBranch: "staging"}, nil)
	if r.Mode != "promotion-aware" || r.TargetBranch != "staging" {
		t.Fatalf("got %+v", r)
	}
}

func TestSyncSkipsBotActorAndPromotionPRCheck(t *testing.T) {
	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "README.md"), []byte("# Demo\n\n<!-- readme-bot:start:structure -->\n<!-- readme-bot:end:structure -->\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644)

	cfg := config.Default()
	cfg.Mode = "promotion-aware"
	cfg.Branches.Integration = "staging"

	// Bot actor skipped.
	skipRes, err := Sync(root, cfg, EventContext{EventName: "push", Actor: "readme-bot[bot]"}, engine.New())
	if err != nil {
		t.Fatal(err)
	}
	if skipRes.Status != "skipped" {
		t.Fatalf("got %s, want skipped", skipRes.Status)
	}

	// PR targeting staging with auto_commit_pr=false -> check fails cleanly with diff.
	prRes, err := Sync(root, cfg, EventContext{EventName: "pull_request", BaseBranch: "staging", HeadBranch: "feat/x"}, engine.New())
	if err != nil {
		t.Fatal(err)
	}
	if prRes.Status != "stale" || prRes.ExitCode != 1 || prRes.Diff == "" {
		t.Fatalf("unexpected PR result: %+v", prRes)
	}
}

func TestSyncAutoClosesRollingPRWhenUpToDate(t *testing.T) {
	closed := false
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		switch {
		case r.Method == http.MethodGet && strings.Contains(r.URL.Path, "/pulls"):
			_ = json.NewEncoder(w).Encode([]map[string]any{
				{"number": 7, "state": "open", "html_url": "https://example.test/pr/7"},
			})
		case r.Method == http.MethodPost && strings.Contains(r.URL.Path, "/comments"):
			w.WriteHeader(http.StatusCreated)
		case r.Method == http.MethodPatch && strings.Contains(r.URL.Path, "/pulls/7"):
			closed = true
			_ = json.NewEncoder(w).Encode(map[string]any{"number": 7, "state": "closed"})
		default:
			w.WriteHeader(http.StatusNotFound)
		}
	}))
	defer srv.Close()

	root := t.TempDir()
	_ = os.WriteFile(filepath.Join(root, "README.md"), []byte("# Demo\n\n<!-- readme-bot:start:structure -->\n<!-- readme-bot:end:structure -->\n"), 0o644)
	_ = os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644)

	eng := engine.New()
	cfg := config.Default()
	cfg.Mode = "rolling-pr"
	eval, err := eng.Evaluate(root, cfg, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if err := eng.Write(eval); err != nil {
		t.Fatal(err)
	}

	res, err := Sync(root, cfg, EventContext{
		EventName: "push",
		Branch:    "main",
		Token:     "test-token",
		RepoSlug:  "acme/demo",
		APIURL:    srv.URL,
	}, eng)
	if err != nil {
		t.Fatal(err)
	}
	if res.Status != "pr-closed" || !closed {
		t.Fatalf("expected rolling PR auto-closed, got status=%s closed=%v", res.Status, closed)
	}
}

func TestShouldSkipBotCommitInRealGitRepo(t *testing.T) {
	root := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				_ = os.Chmod(p, 0o644)
			}
			return nil
		})
	})
	run := func(args ...string) {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		if out, err := cmd.CombinedOutput(); err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
	}
	run("init", "-b", "main")
	run("config", "user.name", "readme-bot[bot]")
	run("config", "user.email", "readme-bot[bot]@users.noreply.github.com")
	run("config", "commit.gpgsign", "false")
	run("config", "core.hooksPath", os.DevNull)
	_ = os.WriteFile(filepath.Join(root, "README.md"), []byte("# hi\n"), 0o644)
	run("add", "README.md")
	run("commit", "--no-verify", "-m", "docs: update README [skip ci]")

	cfg := config.Default()
	reason := shouldSkip(root, cfg, EventContext{EventName: "push", Branch: "main"})
	if reason == "" {
		t.Fatal("expected bot commit to be skipped")
	}
}
