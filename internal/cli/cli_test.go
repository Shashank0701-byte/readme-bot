package cli

import (
	"bytes"
	"os"
	"path/filepath"
	"strings"
	"testing"
)

func TestCLILifecycle(t *testing.T) {
	root := t.TempDir()
	if err := os.WriteFile(filepath.Join(root, "go.mod"), []byte("module example.com/hello\n\ngo 1.26\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	var out, errBuf bytes.Buffer
	code := Run([]string{"init", "--root", root}, &out, &errBuf)
	if code != 0 {
		t.Fatalf("init failed (%d): %s", code, errBuf.String())
	}
	if _, err := os.Stat(filepath.Join(root, ".readme-bot.yml")); err != nil {
		t.Fatalf("expected .readme-bot.yml created: %v", err)
	}
	if _, err := os.Stat(filepath.Join(root, "README.md")); err != nil {
		t.Fatalf("expected README.md created: %v", err)
	}

	out.Reset()
	errBuf.Reset()
	if code := Run([]string{"check", "--root", root}, &out, &errBuf); code != 0 {
		t.Fatalf("check expected 0 after init, got %d: %s %s", code, out.String(), errBuf.String())
	}

	// Add a file so README becomes stale.
	if err := os.WriteFile(filepath.Join(root, "server.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}
	out.Reset()
	errBuf.Reset()
	if code := Run([]string{"check", "--root", root}, &out, &errBuf); code != 1 {
		t.Fatalf("check expected 1 when stale, got %d", code)
	}
	if !strings.Contains(out.String(), "server.go") {
		t.Fatalf("expected diff to mention server.go, got:\n%s", out.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run([]string{"run", "--root", root}, &out, &errBuf); code != 0 {
		t.Fatalf("run failed (%d): %s", code, errBuf.String())
	}

	out.Reset()
	errBuf.Reset()
	if code := Run([]string{"check", "--root", root}, &out, &errBuf); code != 0 {
		t.Fatalf("check expected 0 after run, got %d: %s", code, out.String())
	}
}
