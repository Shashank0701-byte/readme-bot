// Package config loads, validates, and serializes .readme-bot.yml configuration.
package config

import (
	"fmt"
	"os"
	"path/filepath"
	"slices"
	"strconv"
	"strings"
)

const (
	// DefaultConfigFile is the standard configuration filename at repo root.
	DefaultConfigFile = ".readme-bot.yml"
	// DefaultReadmeFile is the default README path.
	DefaultReadmeFile = "README.md"
	// DefaultPRBranch is the default branch used for rolling PR updates.
	DefaultPRBranch = "chore/readme-bot"
	// DefaultOnboardBranch is the branch used for one-time onboarding PRs.
	DefaultOnboardBranch = "chore/readme-bot-onboard"
)

// ValidModes enumerates supported delivery modes.
var ValidModes = []string{
	"auto",
	"direct",
	"rolling-pr",
	"promotion-aware",
	"check-only",
}

// DefaultSections is the standard marker set proposed by init/onboarding.
var DefaultSections = []string{
	"badges",
	"toc",
	"stack",
	"modules",
	"routes",
	"cli",
	"structure",
	"scripts",
	"env",
	"changelog",
}

// Config controls how readme-bot scans, renders, and syncs a repository README.
type Config struct {
	Readme      string          `json:"readme"`
	Mode        string          `json:"mode"`
	Branches    BranchesConfig  `json:"branches"`
	Sections    []string        `json:"sections"`
	Tree        TreeConfig      `json:"tree"`
	Changelog   ChangelogConfig `json:"changelog"`
	Lint        LintConfig      `json:"lint"`
	Ignore      []string        `json:"ignore"`
	OnFirstRun  FirstRunConfig  `json:"on_first_run"`
	Bot         BotConfig       `json:"bot"`
	DriftTarget string          `json:"drift_target"`
	PRBranch    string          `json:"pr_branch"`
	BackSync    bool            `json:"back_sync"`
	AutoCommit  bool            `json:"auto_commit_pr"`
}

// BranchesConfig describes repository branch topology.
type BranchesConfig struct {
	Default        string   `json:"default"`
	Integration    string   `json:"integration"`
	PromotionChain []string `json:"promotion_chain"`
}

// TreeConfig tunes directory tree rendering.
type TreeConfig struct {
	Depth            int `json:"depth"`
	MaxEntriesPerDir int `json:"max_entries_per_dir"`
}

// ChangelogConfig tunes conventional commit changelog rendering.
type ChangelogConfig struct {
	MaxCommits int  `json:"max_commits"`
	SinceTag   bool `json:"since_tag"`
}

// LintConfig controls stale-reference linting of human-written README sections.
type LintConfig struct {
	Enabled        bool `json:"enabled"`
	FailOnWarnings bool `json:"fail_on_warnings"`
}

// FirstRunConfig controls behavior when README.md has no markers or does not exist.
type FirstRunConfig struct {
	CreateReadme  bool `json:"create_readme"`
	CreateMarkers bool `json:"create_markers"`
	OnboardPR     bool `json:"onboard_pr"`
}

// BotConfig controls git identity and commit metadata.
type BotConfig struct {
	AuthorName  string `json:"author_name"`
	AuthorEmail string `json:"author_email"`
	CommitMsg   string `json:"commit_message"`
}

// Default returns a safe, opinionated configuration.
func Default() Config {
	return Config{
		Readme: DefaultReadmeFile,
		Mode:   "auto",
		Branches: BranchesConfig{
			Default:        "main",
			Integration:    "",
			PromotionChain: nil,
		},
		Sections: slices.Clone(DefaultSections),
		Tree: TreeConfig{
			Depth:            3,
			MaxEntriesPerDir: 30,
		},
		Changelog: ChangelogConfig{
			MaxCommits: 20,
			SinceTag:   true,
		},
		Lint: LintConfig{
			Enabled:        true,
			FailOnWarnings: false,
		},
		Ignore: nil,
		OnFirstRun: FirstRunConfig{
			CreateReadme:  false,
			CreateMarkers: false,
			OnboardPR:     false,
		},
		Bot: BotConfig{
			AuthorName:  "readme-bot[bot]",
			AuthorEmail: "readme-bot[bot]@users.noreply.github.com",
			CommitMsg:   "docs: update README [skip ci]",
		},
		DriftTarget: "integration",
		PRBranch:    DefaultPRBranch,
		BackSync:    false,
		AutoCommit:  false,
	}
}

// Load reads .readme-bot.yml (or explicit path) from root. If no default config
// file exists, it returns Default() and found=false.
func Load(root, explicitPath string) (Config, bool, error) {
	cfg := Default()
	path := explicitPath
	if path == "" {
		path = filepath.Join(root, DefaultConfigFile)
		if _, err := os.Stat(path); os.IsNotExist(err) {
			// Also accept .yaml extension.
			alt := filepath.Join(root, ".readme-bot.yaml")
			if _, err2 := os.Stat(alt); err2 == nil {
				path = alt
			} else {
				return cfg, false, nil
			}
		}
	}
	data, err := os.ReadFile(path)
	if err != nil {
		return cfg, false, fmt.Errorf("read config %s: %w", path, err)
	}
	parsed, err := Parse(string(data))
	if err != nil {
		return cfg, true, fmt.Errorf("parse config %s: %w", path, err)
	}
	return parsed, true, nil
}

// Parse parses YAML text onto Default().
func Parse(content string) (Config, error) {
	cfg := Default()
	root, err := parseYAML(content)
	if err != nil {
		return cfg, err
	}
	if root == nil || !root.IsMap {
		return cfg, nil
	}

	if v := root.get("readme"); v != nil && v.Val != "" {
		cfg.Readme = filepath.ToSlash(v.Val)
	}
	if v := root.get("mode"); v != nil && v.Val != "" {
		cfg.Mode = strings.ToLower(strings.TrimSpace(v.Val))
	}
	if v := root.get("drift_target"); v != nil && v.Val != "" {
		cfg.DriftTarget = strings.ToLower(strings.TrimSpace(v.Val))
	}
	if v := root.get("pr_branch"); v != nil && v.Val != "" {
		cfg.PRBranch = strings.TrimSpace(v.Val)
	}
	if v := root.get("back_sync"); v != nil && v.Val != "" {
		if b, ok := parseBool(v.Val); ok {
			cfg.BackSync = b
		}
	}
	if v := root.get("auto_commit_pr"); v != nil && v.Val != "" {
		if b, ok := parseBool(v.Val); ok {
			cfg.AutoCommit = b
		}
	}

	if br := root.get("branches"); br != nil && br.IsMap {
		if v := br.get("default"); v != nil && v.Val != "" {
			cfg.Branches.Default = strings.TrimSpace(v.Val)
		}
		if v := br.get("integration"); v != nil {
			cfg.Branches.Integration = strings.TrimSpace(v.Val)
		}
		if v := br.get("promotion_chain"); v != nil {
			cfg.Branches.PromotionChain = cleanNonEmpty(v.strSlice())
		}
	}

	if s := root.get("sections"); s != nil {
		if secs := cleanNonEmpty(s.strSlice()); len(secs) > 0 {
			cfg.Sections = secs
		}
	}
	if ig := root.get("ignore"); ig != nil {
		cfg.Ignore = cleanNonEmpty(ig.strSlice())
	}

	if tr := root.get("tree"); tr != nil && tr.IsMap {
		if v := tr.get("depth"); v != nil && v.Val != "" {
			if n, err := strconv.Atoi(v.Val); err == nil && n > 0 {
				cfg.Tree.Depth = n
			}
		}
		if v := tr.get("max_entries_per_dir"); v != nil && v.Val != "" {
			if n, err := strconv.Atoi(v.Val); err == nil && n > 0 {
				cfg.Tree.MaxEntriesPerDir = n
			}
		}
	}

	if cl := root.get("changelog"); cl != nil && cl.IsMap {
		if v := cl.get("max_commits"); v != nil && v.Val != "" {
			if n, err := strconv.Atoi(v.Val); err == nil && n > 0 {
				cfg.Changelog.MaxCommits = n
			}
		}
		if v := cl.get("since_tag"); v != nil && v.Val != "" {
			if b, ok := parseBool(v.Val); ok {
				cfg.Changelog.SinceTag = b
			}
		}
	}

	if ln := root.get("lint"); ln != nil && ln.IsMap {
		if v := ln.get("enabled"); v != nil && v.Val != "" {
			if b, ok := parseBool(v.Val); ok {
				cfg.Lint.Enabled = b
			}
		}
		if v := ln.get("fail_on_warnings"); v != nil && v.Val != "" {
			if b, ok := parseBool(v.Val); ok {
				cfg.Lint.FailOnWarnings = b
			}
		}
	}

	if fr := root.get("on_first_run"); fr != nil && fr.IsMap {
		if v := fr.get("create_readme"); v != nil && v.Val != "" {
			if b, ok := parseBool(v.Val); ok {
				cfg.OnFirstRun.CreateReadme = b
			}
		}
		if v := fr.get("create_markers"); v != nil && v.Val != "" {
			if b, ok := parseBool(v.Val); ok {
				cfg.OnFirstRun.CreateMarkers = b
			}
		}
		if v := fr.get("onboard_pr"); v != nil && v.Val != "" {
			if b, ok := parseBool(v.Val); ok {
				cfg.OnFirstRun.OnboardPR = b
			}
		}
	}

	if bt := root.get("bot"); bt != nil && bt.IsMap {
		if v := bt.get("author_name"); v != nil && v.Val != "" {
			cfg.Bot.AuthorName = v.Val
		}
		if v := bt.get("author_email"); v != nil && v.Val != "" {
			cfg.Bot.AuthorEmail = v.Val
		}
		if v := bt.get("commit_message"); v != nil && v.Val != "" {
			cfg.Bot.CommitMsg = v.Val
		}
	}

	if err := cfg.Validate(); err != nil {
		return cfg, err
	}
	return cfg, nil
}

// Validate checks config invariants.
func (c Config) Validate() error {
	if !slices.Contains(ValidModes, c.Mode) {
		return fmt.Errorf("invalid mode %q (expected one of: %s)", c.Mode, strings.Join(ValidModes, ", "))
	}
	if c.DriftTarget != "" && c.DriftTarget != "integration" && c.DriftTarget != "default" {
		return fmt.Errorf("invalid drift_target %q (expected integration or default)", c.DriftTarget)
	}
	if c.Tree.Depth < 1 || c.Tree.Depth > 10 {
		return fmt.Errorf("tree.depth must be between 1 and 10 (got %d)", c.Tree.Depth)
	}
	if c.Changelog.MaxCommits < 1 || c.Changelog.MaxCommits > 200 {
		return fmt.Errorf("changelog.max_commits must be between 1 and 200 (got %d)", c.Changelog.MaxCommits)
	}
	return nil
}

// EffectivePromotionChain returns the ordered promotion chain from earliest
// integration branch up to the default branch.
func (c Config) EffectivePromotionChain() []string {
	if len(c.Branches.PromotionChain) > 0 {
		return slices.Clone(c.Branches.PromotionChain)
	}
	def := c.Branches.Default
	if def == "" {
		def = "main"
	}
	if c.Branches.Integration != "" && c.Branches.Integration != def {
		return []string{c.Branches.Integration, def}
	}
	return []string{def}
}

// IntegrationBranch returns the lowest integration branch, or empty string if
// the repo does not use a separate integration branch.
func (c Config) IntegrationBranch() string {
	chain := c.EffectivePromotionChain()
	if len(chain) > 1 {
		return chain[0]
	}
	return ""
}

// RenderYAML serializes Config into a clean, commented .readme-bot.yml file.
func (c Config) RenderYAML() string {
	var b strings.Builder
	b.WriteString("# Configuration for readme-bot (deterministic, zero-LLM README updater)\n")
	fmt.Fprintf(&b, "readme: %s\n", c.Readme)
	fmt.Fprintf(&b, "mode: %s # auto | direct | rolling-pr | promotion-aware | check-only\n", c.Mode)
	b.WriteString("\nbranches:\n")
	fmt.Fprintf(&b, "  default: %s\n", c.Branches.Default)
	if c.Branches.Integration != "" {
		fmt.Fprintf(&b, "  integration: %s\n", c.Branches.Integration)
	} else {
		b.WriteString("  # integration: staging # uncomment for feat -> staging -> main flow\n")
	}
	if len(c.Branches.PromotionChain) > 1 {
		fmt.Fprintf(&b, "  promotion_chain: [%s]\n", strings.Join(c.Branches.PromotionChain, ", "))
	}
	fmt.Fprintf(&b, "\ndrift_target: %s # integration | default (used when hotfix lands on main)\n", c.DriftTarget)
	fmt.Fprintf(&b, "pr_branch: %s\n", c.PRBranch)
	fmt.Fprintf(&b, "auto_commit_pr: %t # true = commit README directly to non-fork PR branches\n", c.AutoCommit)
	fmt.Fprintf(&b, "back_sync: %t # true = also open back-sync PR to integration when targeting default\n", c.BackSync)
	b.WriteString("\nsections:\n")
	for _, s := range c.Sections {
		fmt.Fprintf(&b, "  - %s\n", s)
	}
	b.WriteString("\ntree:\n")
	fmt.Fprintf(&b, "  depth: %d\n", c.Tree.Depth)
	fmt.Fprintf(&b, "  max_entries_per_dir: %d\n", c.Tree.MaxEntriesPerDir)
	b.WriteString("\nchangelog:\n")
	fmt.Fprintf(&b, "  max_commits: %d\n", c.Changelog.MaxCommits)
	fmt.Fprintf(&b, "  since_tag: %t\n", c.Changelog.SinceTag)
	b.WriteString("\nlint:\n")
	fmt.Fprintf(&b, "  enabled: %t # flag broken links, stale paths, and removed scripts/env vars\n", c.Lint.Enabled)
	fmt.Fprintf(&b, "  fail_on_warnings: %t # true = fail CI on stale references in human prose\n", c.Lint.FailOnWarnings)
	if len(c.Ignore) > 0 {
		b.WriteString("\nignore:\n")
		for _, pat := range c.Ignore {
			fmt.Fprintf(&b, "  - %q\n", pat)
		}
	} else {
		b.WriteString("\n# ignore:\n#   - \"fixtures/**\"\n#   - \"docs/internal/**\"\n")
	}
	b.WriteString("\non_first_run:\n")
	fmt.Fprintf(&b, "  create_readme: %t\n", c.OnFirstRun.CreateReadme)
	fmt.Fprintf(&b, "  create_markers: %t\n", c.OnFirstRun.CreateMarkers)
	fmt.Fprintf(&b, "  onboard_pr: %t\n", c.OnFirstRun.OnboardPR)
	return b.String()
}

func parseBool(s string) (bool, bool) {
	switch strings.ToLower(strings.TrimSpace(s)) {
	case "true", "yes", "on", "1":
		return true, true
	case "false", "no", "off", "0":
		return false, true
	default:
		return false, false
	}
}

func cleanNonEmpty(in []string) []string {
	var out []string
	for _, s := range in {
		s = strings.TrimSpace(s)
		if s != "" {
			out = append(out, s)
		}
	}
	return out
}
