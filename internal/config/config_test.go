package config

import (
	"strings"
	"testing"
)

func TestParseAndRoundTrip(t *testing.T) {
	input := `
# Example config
readme: docs/README.md
mode: promotion-aware
branches:
  default: main
  integration: staging
  promotion_chain: [dev, staging, main]
drift_target: integration
pr_branch: chore/docs-sync
auto_commit_pr: true
back_sync: true
sections:
  - badges
  - toc
  - structure
  - scripts
tree:
  depth: 4
  max_entries_per_dir: 15
changelog:
  max_commits: 10
  since_tag: false
ignore:
  - "fixtures/**"
  - "tmp/*"
on_first_run:
  create_readme: true
  create_markers: false
  onboard_pr: true
`
	cfg, err := Parse(input)
	if err != nil {
		t.Fatalf("Parse failed: %v", err)
	}
	if cfg.Readme != "docs/README.md" {
		t.Fatalf("Readme = %q", cfg.Readme)
	}
	if cfg.Mode != "promotion-aware" {
		t.Fatalf("Mode = %q", cfg.Mode)
	}
	if cfg.IntegrationBranch() != "dev" {
		t.Fatalf("IntegrationBranch() = %q, want dev", cfg.IntegrationBranch())
	}
	if len(cfg.EffectivePromotionChain()) != 3 {
		t.Fatalf("chain = %v", cfg.EffectivePromotionChain())
	}
	if !cfg.AutoCommit || !cfg.BackSync || !cfg.OnFirstRun.OnboardPR {
		t.Fatalf("expected bool flags true: %+v", cfg)
	}
	if cfg.Tree.Depth != 4 || cfg.Tree.MaxEntriesPerDir != 15 {
		t.Fatalf("tree = %+v", cfg.Tree)
	}
	if cfg.Changelog.MaxCommits != 10 || cfg.Changelog.SinceTag {
		t.Fatalf("changelog = %+v", cfg.Changelog)
	}
	if len(cfg.Ignore) != 2 || cfg.Ignore[0] != "fixtures/**" {
		t.Fatalf("ignore = %v", cfg.Ignore)
	}

	yamlOut := cfg.RenderYAML()
	reparsed, err := Parse(yamlOut)
	if err != nil {
		t.Fatalf("re-parse RenderYAML failed: %v\n%s", err, yamlOut)
	}
	if reparsed.Mode != cfg.Mode || reparsed.Branches.Integration != cfg.Branches.Integration {
		t.Fatalf("round-trip mismatch: %+v vs %+v", reparsed, cfg)
	}
}

func TestParseValidationError(t *testing.T) {
	_, err := Parse("mode: bogus-mode\n")
	if err == nil || !strings.Contains(err.Error(), "invalid mode") {
		t.Fatalf("expected invalid mode error, got %v", err)
	}
}

func TestParseYAMLWorkflowAndCompose(t *testing.T) {
	compose := `
services:
  api:
    build: .
    ports:
      - "8080:8080"
  db:
    image: postgres:16-alpine
    ports:
      - "5432:5432"
`
	m, err := ParseYAMLMap(compose)
	if err != nil {
		t.Fatalf("ParseYAMLMap failed: %v", err)
	}
	svcs, ok := m["services"].(map[string]any)
	if !ok || len(svcs) != 2 {
		t.Fatalf("unexpected services: %#v", m)
	}
	db := svcs["db"].(map[string]any)
	if db["image"] != "postgres:16-alpine" {
		t.Fatalf("unexpected db image: %#v", db)
	}
}
