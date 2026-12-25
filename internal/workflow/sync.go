// Package workflow implements branch-aware sync modes (direct, rolling-pr, promotion-aware) and loop protection.
package workflow

import (
	"fmt"
	"os"
	"path/filepath"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
	"github.com/Shashank0701-byte/readme-bot/internal/engine"
	"github.com/Shashank0701-byte/readme-bot/internal/github"
	"github.com/Shashank0701-byte/readme-bot/internal/lint"
	"github.com/Shashank0701-byte/readme-bot/internal/scan"
	"github.com/Shashank0701-byte/readme-bot/internal/summary"
)

// stalenessCommitMsg builds a commit message that reflects how out-of-date the
// README was. On first run (readme never committed), it says so explicitly.
// Otherwise it summarises how many human commits have landed since the last
// README update. The message always contains [skip ci] to prevent loops.
func stalenessCommitMsg(cfg config.Config, commitsSince []scan.CommitInfo, isFirstRun bool) string {
	base := cfg.Bot.CommitMsg
	// Strip any existing [skip ci] so we don't double-append.
	base = strings.TrimSpace(strings.Replace(base, "[skip ci]", "", 1))

	n := len(commitsSince)
	switch {
	case isFirstRun:
		return fmt.Sprintf("docs: initial README catch-up (first run) [skip ci]")
	case n == 0:
		return base + " [skip ci]"
	case n == 1:
		return fmt.Sprintf("docs: update README after 1 commit [skip ci]")
	default:
		return fmt.Sprintf("docs: update README after %d commits [skip ci]", n)
	}
}

// SyncResult describes what sync decided and performed.
type SyncResult struct {
	Status     string // skipped | up-to-date | no-markers | stale | updated | pr-opened | pr-updated | pr-closed | onboard-opened
	Mode       string
	Message    string
	PRURL      string
	Diff       string
	ExitCode   int
	ChangedSec []string
	Findings   []lint.Finding
}

func finalizeSync(cfg config.Config, ev EventContext, res *engine.RunResult, out *SyncResult) *SyncResult {
	if cfg.Lint.Enabled && res != nil && res.Repo != nil {
		text := res.NewContent
		if text == "" {
			text = res.OldContent
		}
		if text != "" {
			out.Findings = lint.Check(res.Repo, text, lint.Options{
				ReadmeRel: cfg.Readme,
				BeforeSHA: ev.BeforeSHA,
				AfterSHA:  ev.AfterSHA,
			})
			if cfg.Lint.FailOnWarnings && len(out.Findings) > 0 && out.ExitCode == 0 {
				out.ExitCode = 1
			}
		}
	}
	_ = summary.WriteGitHubSummary(summary.Data{
		Status:     out.Status,
		Mode:       out.Mode,
		Message:    out.Message,
		PRURL:      out.PRURL,
		Sections:   out.ChangedSec,
		Findings:   out.Findings,
		StrictLint: cfg.Lint.FailOnWarnings,
	})
	return out
}

// Sync executes the branch-aware README sync workflow.
func Sync(root string, cfg config.Config, ev EventContext, eng *engine.Engine) (*SyncResult, error) {
	if eng == nil {
		eng = engine.New()
	}

	// 1. Loop protection: skip bot actors, bot commits, and README-only pushes.
	if reason := shouldSkip(root, cfg, ev); reason != "" {
		return &SyncResult{
			Status:  "skipped",
			Mode:    cfg.Mode,
			Message: reason,
		}, nil
	}

	// 2. Staleness check: how out-of-date is the README?
	lastReadmeCommit, commitsSince, isFirstRun := scan.ReadmeStaleness(root, cfg.Readme)
	_ = lastReadmeCommit // used for context; commit message uses commitsSince + isFirstRun

	// 3. Evaluate README deterministically without mutating disk yet.
	res, err := eng.Evaluate(root, cfg, cfg.OnFirstRun.CreateReadme, cfg.OnFirstRun.CreateMarkers)
	if err != nil {
		return nil, err
	}

	var gh *github.Client
	if ev.Token != "" && ev.RepoSlug != "" {
		gh = github.New(ev.APIURL, ev.Token, ev.RepoSlug)
	}

	// 4. First-time repo with no markers: stay safe by default, or open a single onboarding PR if opted in.
	if !res.HasMarkers {
		if cfg.OnFirstRun.OnboardPR && gh != nil && !ev.DryRun {
			return handleOnboarding(root, cfg, ev, eng, res, gh)
		}
		return &SyncResult{
			Status:  "no-markers",
			Mode:    cfg.Mode,
			Message: fmt.Sprintf("No readme-bot markers found in %s. Run `readme-bot init` (or enable on_first_run.onboard_pr) to opt in.", cfg.Readme),
		}, nil
	}

	// 5. Resolve delivery mode & branch target.
	var protFn func(string) (bool, error)
	if gh != nil {
		protFn = gh.IsBranchProtected
	}
	resolution := Resolve(cfg, ev, protFn)

	// 6. Up to date: auto-close any stale rolling PR cleanly.
	if !res.Changed {
		if gh != nil && !ev.DryRun && (resolution.Mode == "rolling-pr" || resolution.Mode == "promotion-aware") {
			if closedURL := closeStaleRollingPR(gh, cfg.PRBranch); closedURL != "" {
				return finalizeSync(cfg, ev, res, &SyncResult{
					Status:  "pr-closed",
					Mode:    resolution.Mode,
					PRURL:   closedURL,
					Message: "README is now up to date; closed obsolete rolling PR.",
				}), nil
			}
		}
		return finalizeSync(cfg, ev, res, &SyncResult{
			Status:  "up-to-date",
			Mode:    resolution.Mode,
			Message: fmt.Sprintf("%s is already up to date (%s).", cfg.Readme, resolution.Reason),
		}), nil
	}

	// Build a commit message that reflects how stale the README was.
	commitMsg := stalenessCommitMsg(cfg, commitsSince, isFirstRun)

	// 7. Execute resolved strategy.
	switch resolution.Mode {
	case "check-only":
		return finalizeSync(cfg, ev, res, &SyncResult{
			Status:     "stale",
			Mode:       resolution.Mode,
			Message:    fmt.Sprintf("%s is out of date (sections: %s).", cfg.Readme, strings.Join(res.ChangedSection, ", ")),
			Diff:       res.Diff,
			ExitCode:   1,
			ChangedSec: res.ChangedSection,
		}), nil

	case "direct":
		if ev.DryRun {
			staleSummary := describeStaleness(commitsSince, isFirstRun)
			return finalizeSync(cfg, ev, res, &SyncResult{
				Status:     "stale",
				Mode:       resolution.Mode,
				Message:    fmt.Sprintf("[dry-run] Would commit updated %s directly to %s. %s", cfg.Readme, resolution.TargetBranch, staleSummary),
				Diff:       res.Diff,
				ChangedSec: res.ChangedSection,
			}), nil
		}
		if err := eng.Write(res); err != nil {
			return nil, err
		}
		// Use a custom commit message override so commitAndPushDirect picks it up.
		cfgWithMsg := cfg
		cfgWithMsg.Bot.CommitMsg = commitMsg
		if err := commitAndPushDirect(root, cfgWithMsg, []string{cfg.Readme}, resolution.TargetBranch); err != nil {
			return nil, err
		}
		staleSummary := describeStaleness(commitsSince, isFirstRun)
		return finalizeSync(cfg, ev, res, &SyncResult{
			Status:     "updated",
			Mode:       resolution.Mode,
			Message:    fmt.Sprintf("Updated and pushed %s directly to %s. %s", cfg.Readme, resolution.TargetBranch, staleSummary),
			ChangedSec: res.ChangedSection,
		}), nil

	case "rolling-pr":
		out, err := syncRollingPR(root, cfg, ev, eng, res, gh, resolution.TargetBranch, cfg.PRBranch, false)
		if err != nil {
			return nil, err
		}
		return finalizeSync(cfg, ev, res, out), nil

	case "promotion-aware":
		if ev.EventName == "pull_request" {
			if !ev.IsForkPR && cfg.AutoCommit && !ev.DryRun {
				if err := eng.Write(res); err != nil {
					return nil, err
				}
				head := ev.HeadBranch
				if head == "" {
					head = ev.Branch
				}
				cfgWithMsg := cfg
				cfgWithMsg.Bot.CommitMsg = commitMsg
				if err := commitAndPushDirect(root, cfgWithMsg, []string{cfg.Readme}, head); err != nil {
					return nil, err
				}
				staleSummary := describeStaleness(commitsSince, isFirstRun)
				return finalizeSync(cfg, ev, res, &SyncResult{
					Status:     "updated",
					Mode:       resolution.Mode,
					Message:    fmt.Sprintf("Committed updated %s to PR branch %s so it rides cleanly to %s. %s", cfg.Readme, head, resolution.TargetBranch, staleSummary),
					ChangedSec: res.ChangedSection,
				}), nil
			}
			// Fork PR or auto_commit_pr=false: fail the check with an exact diff so
			// the author knows they need to run `readme-bot run` locally.
			staleSummary := describeStaleness(commitsSince, isFirstRun)
			return finalizeSync(cfg, ev, res, &SyncResult{
				Status:     "stale",
				Mode:       resolution.Mode,
				Message:    fmt.Sprintf("%s is out of date for PR targeting %s. Run `readme-bot run` locally and commit the result. %s", cfg.Readme, resolution.TargetBranch, staleSummary),
				Diff:       res.Diff,
				ExitCode:   1,
				ChangedSec: res.ChangedSection,
			}), nil
		}

		// Push / workflow_dispatch in promotion-aware repo (e.g. hotfix landed on main).
		integration := cfg.IntegrationBranch()
		primaryTarget := cfg.Branches.Default
		if primaryTarget == "" {
			primaryTarget = "main"
		}
		if cfg.DriftTarget == "integration" && integration != "" {
			primaryTarget = integration
		}
		out, err := syncRollingPR(root, cfg, ev, eng, res, gh, primaryTarget, cfg.PRBranch, false)
		if err != nil {
			return nil, err
		}
		if cfg.BackSync && integration != "" && primaryTarget != integration && !ev.DryRun && gh != nil {
			backBranch := cfg.PRBranch + "-backsync"
			_, _ = syncRollingPR(root, cfg, ev, eng, res, gh, integration, backBranch, true)
		}
		return finalizeSync(cfg, ev, res, out), nil

	default:
		return nil, fmt.Errorf("unsupported workflow mode: %s", resolution.Mode)
	}
}

func syncRollingPR(root string, cfg config.Config, ev EventContext, eng *engine.Engine, res *engine.RunResult, gh *github.Client, baseBranch, prBranch string, isBackSync bool) (*SyncResult, error) {
	if ev.DryRun {
		return &SyncResult{
			Status:     "stale",
			Mode:       "rolling-pr",
			Message:    fmt.Sprintf("[dry-run] Would open/update rolling PR %s -> %s for %s.", prBranch, baseBranch, cfg.Readme),
			Diff:       res.Diff,
			ChangedSec: res.ChangedSection,
		}, nil
	}
	if err := eng.Write(res); err != nil {
		return nil, err
	}
	if err := pushRollingBranch(root, cfg, baseBranch, prBranch, []string{cfg.Readme}, cfg.Bot.CommitMsg); err != nil {
		return nil, err
	}

	title := "docs: update README"
	if isBackSync {
		title = fmt.Sprintf("docs: back-sync README to %s", baseBranch)
	}
	body := buildPRBody(cfg.Readme, res.ChangedSection, baseBranch, isBackSync)

	if gh == nil {
		return &SyncResult{
			Status:     "updated",
			Mode:       "rolling-pr",
			Message:    fmt.Sprintf("Pushed rolling branch %s (base %s). Set GITHUB_TOKEN to open/update the PR automatically.", prBranch, baseBranch),
			ChangedSec: res.ChangedSection,
		}, nil
	}

	existing, err := gh.FindPRs(prBranch, baseBranch, "open")
	if err != nil {
		return nil, fmt.Errorf("find existing PR: %w", err)
	}
	if len(existing) > 0 {
		pr, err := gh.UpdatePR(existing[0].Number, title, body)
		if err != nil {
			return nil, fmt.Errorf("update PR #%d: %w", existing[0].Number, err)
		}
		return &SyncResult{
			Status:     "pr-updated",
			Mode:       "rolling-pr",
			PRURL:      pr.HTMLURL,
			Message:    fmt.Sprintf("Updated existing rolling PR #%d (%s -> %s).", pr.Number, prBranch, baseBranch),
			ChangedSec: res.ChangedSection,
		}, nil
	}

	pr, err := gh.CreatePR(prBranch, baseBranch, title, body)
	if err != nil {
		return nil, fmt.Errorf("create PR: %w", err)
	}
	return &SyncResult{
		Status:     "pr-opened",
		Mode:       "rolling-pr",
		PRURL:      pr.HTMLURL,
		Message:    fmt.Sprintf("Opened rolling PR #%d (%s -> %s).", pr.Number, prBranch, baseBranch),
		ChangedSec: res.ChangedSection,
	}, nil
}

func handleOnboarding(root string, cfg config.Config, ev EventContext, eng *engine.Engine, res *engine.RunResult, gh *github.Client) (*SyncResult, error) {
	// Respect prior onboarding PRs (open OR closed) forever so we never spam.
	prior, err := gh.FindPRs(config.DefaultOnboardBranch, "", "all")
	if err == nil && len(prior) > 0 {
		return &SyncResult{
			Status:  "skipped",
			Mode:    cfg.Mode,
			Message: fmt.Sprintf("Onboarding PR #%d (%s) already exists; skipping.", prior[0].Number, prior[0].State),
		}, nil
	}

	proposedCfg := cfg
	if res.Repo.Git.DefaultBranch != "" {
		proposedCfg.Branches.Default = res.Repo.Git.DefaultBranch
	}
	if integ := scan.DetectIntegrationBranch(res.Repo.Git.Branches, proposedCfg.Branches.Default); integ != "" && proposedCfg.Branches.Integration == "" {
		proposedCfg.Branches.Integration = integ
	}
	sections := eng.ApplicableSections(res.Repo, proposedCfg)
	proposedCfg.Sections = sections

	var filesToCommit []string
	cfgPath := filepath.Join(root, config.DefaultConfigFile)
	if _, err := os.Stat(cfgPath); os.IsNotExist(err) {
		if err := os.WriteFile(cfgPath, []byte(proposedCfg.RenderYAML()), 0o644); err != nil {
			return nil, err
		}
		filesToCommit = append(filesToCommit, config.DefaultConfigFile)
	}

	onboardRes, err := eng.Evaluate(root, proposedCfg, true, true)
	if err != nil {
		return nil, err
	}
	if err := eng.Write(onboardRes); err != nil {
		return nil, err
	}
	filesToCommit = append(filesToCommit, proposedCfg.Readme)

	base := proposedCfg.Branches.Default
	if proposedCfg.IntegrationBranch() != "" {
		base = proposedCfg.IntegrationBranch()
	}
	if err := pushRollingBranch(root, proposedCfg, base, config.DefaultOnboardBranch, filesToCommit, "docs: onboard readme-bot [skip ci]"); err != nil {
		return nil, err
	}

	body := "This one-time PR proposes adding `readme-bot` markers and `.readme-bot.yml`.\n\n" +
		"Only content between `<!-- readme-bot:start:* -->` and `<!-- readme-bot:end:* -->` markers is ever updated â€” all handwritten prose stays untouched.\n\n" +
		"If you don't want this, simply close this PR and `readme-bot` will not open it again."
	pr, err := gh.CreatePR(config.DefaultOnboardBranch, base, "docs: configure readme-bot", body)
	if err != nil {
		return nil, err
	}
	return &SyncResult{
		Status:  "onboard-opened",
		Mode:    cfg.Mode,
		PRURL:   pr.HTMLURL,
		Message: fmt.Sprintf("Opened one-time onboarding PR #%d.", pr.Number),
	}, nil
}

func closeStaleRollingPR(gh *github.Client, prBranch string) string {
	prs, err := gh.FindPRs(prBranch, "", "open")
	if err != nil || len(prs) == 0 {
		return ""
	}
	_ = gh.ClosePR(prs[0].Number, "Closing automatically: README is now up to date.")
	return prs[0].HTMLURL
}

func shouldSkip(root string, cfg config.Config, ev EventContext) string {
	actor := strings.ToLower(strings.TrimSpace(ev.Actor))
	if actor != "" && (actor == strings.ToLower(cfg.Bot.AuthorName) || actor == "readme-bot[bot]") {
		return fmt.Sprintf("Skipping run triggered by bot actor %q.", ev.Actor)
	}
	if ev.EventName == "push" {
		if last, err := scan.LastCommit(root); err == nil && last.Hash != "" {
			if scan.IsBotCommit(last) {
				return fmt.Sprintf("Skipping automated bot commit %s (%s).", last.Hash, last.Subject)
			}
		}
		if ev.BeforeSHA != "" && ev.AfterSHA != "" && !strings.HasPrefix(ev.BeforeSHA, "0000000") {
			if files, err := scan.ChangedFiles(root, ev.BeforeSHA, ev.AfterSHA); err == nil && len(files) == 1 && files[0] == cfg.Readme {
				return fmt.Sprintf("Skipping push that only modified %s.", cfg.Readme)
			}
		}
	}
	return ""
}

// describeStaleness returns a human-readable string about how stale the README was.
func describeStaleness(commitsSince []scan.CommitInfo, isFirstRun bool) string {
	n := len(commitsSince)
	switch {
	case isFirstRun:
		return "README had never been committed before (first run catch-up)."
	case n == 0:
		return ""
	case n == 1:
		return "README was 1 commit behind."
	default:
		return fmt.Sprintf("README was %d commits behind.", n)
	}
}

func buildPRBody(readme string, sections []string, baseBranch string, isBackSync bool) string {
	var b strings.Builder
	if isBackSync {
		fmt.Fprintf(&b, "Back-syncs generated sections of `%s` into `%s` so branches stay aligned.\n\n", readme, baseBranch)
	} else {
		fmt.Fprintf(&b, "Automatically updates deterministic marker-owned sections in `%s` (no LLM used).\n\n", readme)
	}
	if len(sections) > 0 {
		b.WriteString("**Updated sections:**\n")
		for _, s := range sections {
			fmt.Fprintf(&b, "- `%s`\n", s)
		}
		b.WriteString("\n")
	}
	b.WriteString("This is a single rolling PR managed by `readme-bot` â€” it updates in place on new changes and auto-closes once up to date.")
	return b.String()
}
