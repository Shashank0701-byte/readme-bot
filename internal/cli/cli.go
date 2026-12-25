package cli

import (
	"flag"
	"fmt"
	"io"
	"os"
	"path/filepath"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
	"github.com/Shashank0701-byte/readme-bot/internal/engine"
	"github.com/Shashank0701-byte/readme-bot/internal/scan"
	"github.com/Shashank0701-byte/readme-bot/internal/workflow"
)

// Version is injected at build time via -ldflags.
var Version = "0.1.0-dev"

// Run executes the CLI and returns the exit code.
func Run(args []string, stdout, stderr io.Writer) int {
	if len(args) == 0 {
		printUsage(stderr)
		return 2
	}
	cmd := args[0]
	rest := args[1:]

	switch cmd {
	case "init":
		return cmdInit(rest, stdout, stderr)
	case "run":
		return cmdRun(rest, stdout, stderr)
	case "check":
		return cmdCheck(rest, stdout, stderr)
	case "sync":
		return cmdSync(rest, stdout, stderr)
	case "version", "--version", "-v":
		fmt.Fprintf(stdout, "readme-bot %s\n", Version)
		return 0
	case "help", "--help", "-h":
		printUsage(stdout)
		return 0
	default:
		fmt.Fprintf(stderr, "unknown command %q\n\n", cmd)
		printUsage(stderr)
		return 2
	}
}

func cmdInit(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("init", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "Repository root directory")
	apply := fs.Bool("apply", false, "Insert starter markers into README.md (always creates README.md if missing)")
	force := fs.Bool("force", false, "Overwrite existing .readme-bot.yml")
	mode := fs.String("mode", "auto", "Workflow mode (auto|direct|rolling-pr|promotion-aware|check-only)")
	integration := fs.String("integration", "", "Integration branch name (e.g. staging)")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg := config.Default()
	cfg.Mode = *mode
	if err := cfg.Validate(); err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	repo, err := scan.Scan(*root, cfg)
	if err != nil {
		fmt.Fprintf(stderr, "error scanning repo: %v\n", err)
		return 1
	}
	if repo.Git.DefaultBranch != "" {
		cfg.Branches.Default = repo.Git.DefaultBranch
	}
	if *integration != "" {
		cfg.Branches.Integration = *integration
	} else if detected := scan.DetectIntegrationBranch(repo.Git.Branches, cfg.Branches.Default); detected != "" {
		cfg.Branches.Integration = detected
	}
	if cfg.Mode == "auto" && cfg.Branches.Integration != "" {
		cfg.Mode = "promotion-aware"
	}

	eng := engine.New()
	cfg.Sections = eng.ApplicableSections(repo, cfg)

	cfgPath := filepath.Join(repo.Root, config.DefaultConfigFile)
	if _, err := os.Stat(cfgPath); err == nil && !*force {
		fmt.Fprintf(stdout, "Config already exists: %s (use --force to overwrite)\n", config.DefaultConfigFile)
	} else {
		if err := os.WriteFile(cfgPath, []byte(cfg.RenderYAML()), 0o644); err != nil {
			fmt.Fprintf(stderr, "error writing config: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Wrote %s (mode=%s, default=%s", config.DefaultConfigFile, cfg.Mode, cfg.Branches.Default)
		if cfg.Branches.Integration != "" {
			fmt.Fprintf(stdout, ", integration=%s", cfg.Branches.Integration)
		}
		fmt.Fprintf(stdout, ")\n")
	}

	res, err := eng.Evaluate(repo.Root, cfg, false, false)
	if err != nil {
		fmt.Fprintf(stderr, "error evaluating README: %v\n", err)
		return 1
	}

	if !res.Existed {
		scaffoldRes, err := eng.Evaluate(repo.Root, cfg, true, true)
		if err != nil {
			fmt.Fprintf(stderr, "error scaffolding README: %v\n", err)
			return 1
		}
		if err := eng.Write(scaffoldRes); err != nil {
			fmt.Fprintf(stderr, "error writing README: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Created starter %s with sections: %s\n", cfg.Readme, strings.Join(cfg.Sections, ", "))
		return 0
	}

	if res.HasMarkers {
		fmt.Fprintf(stdout, "%s already contains readme-bot markers. Run `readme-bot run` to update.\n", cfg.Readme)
		return 0
	}

	if *apply {
		applyRes, err := eng.Evaluate(repo.Root, cfg, false, true)
		if err != nil {
			fmt.Fprintf(stderr, "error updating README: %v\n", err)
			return 1
		}
		if err := eng.Write(applyRes); err != nil {
			fmt.Fprintf(stderr, "error writing README: %v\n", err)
			return 1
		}
		fmt.Fprintf(stdout, "Appended starter markers to %s and rendered sections: %s\n", cfg.Readme, strings.Join(cfg.Sections, ", "))
		return 0
	}

	fmt.Fprintf(stdout, "\n%s exists without markers (left untouched).\n", cfg.Readme)
	fmt.Fprintf(stdout, "Run `readme-bot init --apply` to append starter markers, or paste any of:\n")
	for _, s := range cfg.Sections {
		fmt.Fprintf(stdout, "  <!-- readme-bot:start:%s -->\n  <!-- readme-bot:end:%s -->\n", s, s)
	}
	return 0
}

func cmdRun(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("run", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "Repository root directory")
	cfgPath := fs.String("config", "", "Path to .readme-bot.yml")
	dryRun := fs.Bool("dry-run", false, "Print diff without modifying README")
	create := fs.Bool("create", false, "Create starter README if missing")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, _, err := config.Load(*root, *cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	eng := engine.New()
	res, err := eng.Evaluate(*root, cfg, *create || cfg.OnFirstRun.CreateReadme, cfg.OnFirstRun.CreateMarkers)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	if !res.HasMarkers {
		fmt.Fprintf(stdout, "No readme-bot markers found in %s. Run `readme-bot init` to opt in.\n", cfg.Readme)
		return 0
	}
	if !res.Changed {
		fmt.Fprintf(stdout, "%s is already up to date.\n", cfg.Readme)
		return 0
	}
	if *dryRun {
		fmt.Fprintf(stdout, "%s", res.Diff)
		return 0
	}
	if err := eng.Write(res); err != nil {
		fmt.Fprintf(stderr, "error writing %s: %v\n", cfg.Readme, err)
		return 1
	}
	fmt.Fprintf(stdout, "Updated %s (sections: %s)\n", cfg.Readme, strings.Join(res.ChangedSection, ", "))
	return 0
}

func cmdCheck(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("check", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "Repository root directory")
	cfgPath := fs.String("config", "", "Path to .readme-bot.yml")
	strict := fs.Bool("strict", false, "Fail if no markers are found")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, _, err := config.Load(*root, *cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}

	eng := engine.New()
	res, err := eng.Evaluate(*root, cfg, false, false)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	if !res.HasMarkers {
		if *strict {
			fmt.Fprintf(stderr, "No readme-bot markers found in %s.\n", cfg.Readme)
			return 1
		}
		fmt.Fprintf(stdout, "No readme-bot markers found in %s (nothing to check).\n", cfg.Readme)
		return 0
	}
	if !res.Changed {
		fmt.Fprintf(stdout, "%s is up to date.\n", cfg.Readme)
		return 0
	}
	fmt.Fprintf(stderr, "%s is out of date (sections: %s). Run `readme-bot run` to update.\n\n", cfg.Readme, strings.Join(res.ChangedSection, ", "))
	fmt.Fprintf(stdout, "%s", res.Diff)
	return 1
}

func cmdSync(args []string, stdout, stderr io.Writer) int {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	fs.SetOutput(stderr)
	root := fs.String("root", ".", "Repository root directory")
	cfgPath := fs.String("config", "", "Path to .readme-bot.yml")
	modeOverride := fs.String("mode", "", "Override workflow mode")
	dryRun := fs.Bool("dry-run", false, "Plan action without committing, pushing, or opening PRs")
	onboard := fs.Bool("onboard", false, "Open one-time onboarding PR when README has no markers")
	autoCommit := fs.Bool("auto-commit-pr", false, "Commit updated README directly to non-fork PR branches")
	if err := fs.Parse(args); err != nil {
		return 2
	}

	cfg, _, err := config.Load(*root, *cfgPath)
	if err != nil {
		fmt.Fprintf(stderr, "error: %v\n", err)
		return 1
	}
	if *modeOverride != "" {
		cfg.Mode = strings.ToLower(strings.TrimSpace(*modeOverride))
		if err := cfg.Validate(); err != nil {
			fmt.Fprintf(stderr, "error: %v\n", err)
			return 1
		}
	}
	if *onboard {
		cfg.OnFirstRun.OnboardPR = true
	}
	if *autoCommit {
		cfg.AutoCommit = true
	}

	gitInfo := scan.InspectGit(*root, 1, false)
	ev := workflow.FromEnv(gitInfo.RepoSlug, gitInfo.CurrentBranch)
	ev.DryRun = *dryRun

	res, err := workflow.Sync(*root, cfg, ev, engine.New())
	if err != nil {
		fmt.Fprintf(stderr, "sync error: %v\n", err)
		return 1
	}

	fmt.Fprintf(stdout, "[%s] %s\n", res.Status, res.Message)
	if res.PRURL != "" {
		fmt.Fprintf(stdout, "PR: %s\n", res.PRURL)
	}
	if res.Diff != "" {
		fmt.Fprintf(stdout, "\n%s", res.Diff)
	}
	return res.ExitCode
}

func printUsage(w io.Writer) {
	fmt.Fprintln(w, `readme-bot â€” deterministic, zero-LLM README updater

Usage:
  readme-bot <command> [flags]

Commands:
  init      Scan repo and create .readme-bot.yml (and optional starter markers)
  run       Update all marker-delimited sections in README.md
  check     Verify README.md sections are up to date (exits 1 if stale)
  sync      Run branch-aware CI workflow (direct | rolling-pr | promotion-aware)
  version   Print version information

Examples:
  readme-bot init --apply
  readme-bot run --dry-run
  readme-bot check
  readme-bot sync --dry-run --mode promotion-aware`)
}
