package engine

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
)

func TestSafeNoOpWithoutMarkers(t *testing.T) {
	root := t.TempDir()
	orig := "# Handcrafted\n\nDo not touch.\n"
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte(orig), 0o644); err != nil {
		t.Fatal(err)
	}
	res, err := New().Evaluate(root, config.Default(), false, false)
	if err != nil {
		t.Fatal(err)
	}
	if res.HasMarkers || res.Changed {
		t.Fatalf("expected safe no-op, got hasMarkers=%v changed=%v", res.HasMarkers, res.Changed)
	}
}

func TestTwoPassUpdatesTocAndIsIdempotent(t *testing.T) {
	root := t.TempDir()
	readme := "# My App\n\n## Table of Contents\n\n<!-- readme-bot:start:toc -->\n<!-- readme-bot:end:toc -->\n\n## Structure\n\n<!-- readme-bot:start:structure -->\n<!-- readme-bot:end:structure -->\n"
	if err := os.WriteFile(filepath.Join(root, "README.md"), []byte(readme), 0o644); err != nil {
		t.Fatal(err)
	}
	if err := os.WriteFile(filepath.Join(root, "main.go"), []byte("package main\n"), 0o644); err != nil {
		t.Fatal(err)
	}

	eng := New()
	cfg := config.Default()
	res, err := eng.Evaluate(root, cfg, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if !res.Changed {
		t.Fatal("expected initial change")
	}
	if !strings.Contains(res.NewContent, "- [Structure](#structure)") {
		t.Fatalf("expected ToC to include Structure:\n%s", res.NewContent)
	}
	if err := eng.Write(res); err != nil {
		t.Fatal(err)
	}

	res2, err := eng.Evaluate(root, cfg, false, false)
	if err != nil {
		t.Fatal(err)
	}
	if res2.Changed {
		t.Fatalf("expected idempotent second run, diff:\n%s", res2.Diff)
	}
}
