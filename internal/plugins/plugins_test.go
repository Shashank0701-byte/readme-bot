package plugins

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
	"github.com/Shashank0701-byte/readme-bot/internal/scan"
)

func writeFiles(t *testing.T, root string, files map[string]string) {
	t.Helper()
	for rel, body := range files {
		full := filepath.Join(root, filepath.FromSlash(rel))
		if err := os.MkdirAll(filepath.Dir(full), 0o755); err != nil {
			t.Fatal(err)
		}
		if err := os.WriteFile(full, []byte(body), 0o644); err != nil {
			t.Fatal(err)
		}
	}
}

func TestPolyglotPlugins(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"LICENSE":            "MIT License\nPermission is hereby granted, free of charge",
		"go.mod":             "module example.com/demo\n\ngo 1.26\n",
		"cmd/server/main.go": "package main\nfunc main() {}\n",
		"package.json":       `{"name":"web","scripts":{"dev":"vite","build":"vite build"},"engines":{"node":">=20"}}`,
		"pnpm-lock.yaml":     "lockfileVersion: 9.0\n",
		"pyproject.toml":     "[project]\nname = \"worker\"\nrequires-python = \">=3.12\"\n[project.scripts]\nworker-cli = \"worker:main\"\n",
		"uv.lock":            "version = 1\n",
		"Cargo.toml":         "[package]\nname = \"core\"\nversion = \"0.1.0\"\nedition = \"2021\"\n[workspace]\nmembers = [\"crates/a\"]\n",
		"Dockerfile":         "FROM golang:1.26-alpine\nEXPOSE 8080\n",
		"docker-compose.yml": "services:\n  api:\n    build: .\n    ports:\n      - \"8080:8080\"\n",
		".env.example":       "# HTTP listen port\nPORT=8080\nAPI_KEY= # required secret\n",
		"Makefile":           "test: ## Run tests\n\tgo test ./...\n",
		".github/workflows/ci.yml": "name: CI\non: [push]\n",
	})

	cfg := config.Default()
	repo, err := scan.Scan(root, cfg)
	if err != nil {
		t.Fatal(err)
	}
	repo.Git.RepoSlug = "acme/demo"
	repo.Git.LatestTag = "v1.0.0"
	repo.Git.Commits = []scan.CommitInfo{
		{Hash: "abc1234", Subject: "feat(api): add health endpoint"},
		{Hash: "def5678", Subject: "fix: handle empty config"},
	}

	reg := DefaultRegistry()
	ctx := Context{
		Repo:   repo,
		Config: cfg,
		Readme: "# Demo\n\n## Overview\n\n### Setup\n\n```bash\n# not a heading\n```\n\n## Overview\n",
	}

	checks := map[string][]string{
		"badges":    {"actions/workflows/ci.yml/badge.svg", "license-MIT-green", "release-v1.0.0-blue", "Go-1.26", "Node-%3E=20"},
		"toc":       {"- [Overview](#overview)", "  - [Setup](#setup)", "- [Overview](#overview-1)"},
		"structure": {"cmd/", "Makefile", "package.json"},
		"languages": {"Go", "Makefile"},
		"stack":     {"Go `1.26`", "Node.js (`pnpm`)", "Python (`uv`)", "Rust (edition `2021`)", "Docker / Compose (1 services)"},
		"scripts":   {"make test", "pnpm run dev", "worker-cli", "go run ./cmd/server"},
		"env":       {"`PORT`", "`8080`", "HTTP listen port", "`API_KEY`", "_required_"},
		"docker":    {"golang:1.26-alpine", "8080:8080"},
		"changelog": {"### Features", "**api:** add health endpoint", "### Fixes", "handle empty config"},
	}

	for section, wants := range checks {
		out, ok, err := reg.Render(section, ctx)
		if err != nil {
			t.Fatalf("section %s error: %v", section, err)
		}
		if !ok {
			t.Fatalf("section %s unexpectedly not applicable", section)
		}
		for _, w := range wants {
			if !strings.Contains(out, w) {
				t.Errorf("section %s missing %q in output:\n%s", section, w, out)
			}
		}
	}
}
