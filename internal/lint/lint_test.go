package lint

import (
	"os"
	"os/exec"
	"path/filepath"
	"testing"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
	"github.com/Shashank0701-byte/readme-bot/internal/scan"
)

func TestCheckDetectsStaleReferencesAndSkipsMarkers(t *testing.T) {
	root := t.TempDir()
	files := map[string]string{
		"internal/app/main.go": "package app\n",
		"docs/real.md":         "# Real Doc\n",
		"Makefile":             "build:\n\tgo build ./...\n",
		"package.json":         `{"scripts":{"dev":"vite","build":"vite build"}}`,
		"LICENSE":              "MIT",
	}
	for rel, body := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}

	repo, err := scan.Scan(root, config.Default())
	if err != nil {
		t.Fatal(err)
	}

	readme := `# Demo

## Setup

See [real doc](docs/real.md) and [missing doc](docs/removed.md).
Jump to [Setup](#setup) or [Gone](#does-not-exist).
Code lives in ` + "`internal/app/main.go`" + ` and old code was in ` + "`internal/legacy/old.go`" + `.
Ignore branch names like ` + "`feat/login`" + `, build dirs like ` + "`bin/app`" + `, and placeholders like ` + "`<owner>/repo`" + `.
Run ` + "`make build`" + ` or the old ` + "`make deploy`" + `.

` + "```bash" + `
npm run dev
pnpm run removed-script
` + "```" + `

<!-- readme-bot:start:structure -->
[should be ignored](docs/ignored-in-marker.md)
<!-- readme-bot:end:structure -->
`

	findings := Check(repo, readme, Options{ReadmeRel: "README.md"})
	got := map[string]bool{}
	for _, f := range findings {
		got[f.Kind+":"+f.Ref] = true
	}

	want := []string{
		"broken-link:docs/removed.md",
		"broken-anchor:#does-not-exist",
		"stale-path:internal/legacy/old.go",
		"removed-target:make deploy",
		"removed-script:removed-script",
	}
	for _, w := range want {
		if !got[w] {
			t.Errorf("expected finding %q, got findings: %+v", w, findings)
		}
	}

	// Ensure valid refs and marker-owned sections did NOT trigger findings.
	for _, f := range findings {
		if f.Ref == "docs/real.md" || f.Ref == "#setup" || f.Ref == "internal/app/main.go" ||
			f.Ref == "feat/login" || f.Ref == "bin/app" || f.Ref == "make build" || f.Ref == "dev" ||
			f.Ref == "docs/ignored-in-marker.md" {
			t.Errorf("unexpected false positive: %+v", f)
		}
	}
}

func TestCheckDetectsRemovedEnvVarFromGitHistory(t *testing.T) {
	root := t.TempDir()
	t.Cleanup(func() {
		_ = filepath.WalkDir(root, func(p string, d os.DirEntry, err error) error {
			if err == nil && !d.IsDir() {
				_ = os.Chmod(p, 0o644)
			}
			return nil
		})
	})
	run := func(args ...string) string {
		cmd := exec.Command("git", args...)
		cmd.Dir = root
		out, err := cmd.CombinedOutput()
		if err != nil {
			t.Fatalf("git %v failed: %v\n%s", args, err, out)
		}
		return string(out)
	}
	run("init", "-b", "main")
	run("config", "user.name", "Tester")
	run("config", "user.email", "test@example.com")
	run("config", "commit.gpgsign", "false")
	run("config", "core.hooksPath", os.DevNull)

	_ = os.WriteFile(filepath.Join(root, ".env.example"), []byte("PORT=8080\nLEGACY_TOKEN=abc\n"), 0o644)
	run("add", ".env.example")
	run("commit", "--no-verify", "-m", "init")
	before := run("rev-parse", "HEAD")
	before = before[:len(before)-1]

	_ = os.WriteFile(filepath.Join(root, ".env.example"), []byte("PORT=8080\n"), 0o644)
	run("add", ".env.example")
	run("commit", "--no-verify", "-m", "remove LEGACY_TOKEN")

	repo, err := scan.Scan(root, config.Default())
	if err != nil {
		t.Fatal(err)
	}
	readme := "# Demo\n\nSet `PORT` and `LEGACY_TOKEN` before running.\n"
	findings := Check(repo, readme, Options{ReadmeRel: "README.md", BeforeSHA: before})
	found := false
	for _, f := range findings {
		if f.Kind == "removed-env" && f.Ref == "LEGACY_TOKEN" {
			found = true
		}
		if f.Ref == "PORT" {
			t.Errorf("unexpected finding for kept var PORT: %+v", f)
		}
	}
	if !found {
		t.Fatalf("expected removed-env finding for LEGACY_TOKEN, got %+v", findings)
	}
}
