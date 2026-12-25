package workflow

import (
	"os"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
)

// EventContext captures the runtime event metadata from GitHub Actions or local CLI.
type EventContext struct {
	EventName  string // push | pull_request | workflow_dispatch | local
	Actor      string
	RepoSlug   string // owner/repo
	Branch     string // current branch (for push / local)
	BaseBranch string // target branch (for pull_request)
	HeadBranch string // source branch (for pull_request)
	IsForkPR   bool
	BeforeSHA  string
	AfterSHA   string
	Token      string
	APIURL     string
	DryRun     bool
}

// FromEnv populates EventContext from standard GitHub Actions environment variables.
func FromEnv(repoSlug, currentBranch string) EventContext {
	ev := EventContext{
		EventName:  strings.ToLower(os.Getenv("GITHUB_EVENT_NAME")),
		Actor:      os.Getenv("GITHUB_ACTOR"),
		RepoSlug:   os.Getenv("GITHUB_REPOSITORY"),
		BaseBranch: os.Getenv("GITHUB_BASE_REF"),
		HeadBranch: os.Getenv("GITHUB_HEAD_REF"),
		Token:      os.Getenv("GITHUB_TOKEN"),
		APIURL:     os.Getenv("GITHUB_API_URL"),
		Branch:     currentBranch,
	}
	if ev.EventName == "" {
		ev.EventName = "local"
	}
	if ev.RepoSlug == "" {
		ev.RepoSlug = repoSlug
	}
	if ev.Branch == "" {
		if ref := os.Getenv("GITHUB_REF_NAME"); ref != "" {
			ev.Branch = ref
		}
	}
	if ev.BeforeSHA == "" {
		ev.BeforeSHA = os.Getenv("README_BOT_BEFORE_SHA")
	}
	if ev.AfterSHA == "" {
		ev.AfterSHA = os.Getenv("GITHUB_SHA")
	}
	if os.Getenv("README_BOT_IS_FORK") == "true" {
		ev.IsForkPR = true
	}
	return ev
}

// Resolution describes the selected delivery strategy and why it was chosen.
type Resolution struct {
	Mode         string
	TargetBranch string
	Reason       string
}

// Resolve selects the concrete delivery mode given config, event context, and
// an optional branch-protection checker.
func Resolve(cfg config.Config, ev EventContext, isProtected func(branch string) (bool, error)) Resolution {
	defaultBranch := cfg.Branches.Default
	if defaultBranch == "" {
		defaultBranch = "main"
	}
	integration := cfg.IntegrationBranch()

	if cfg.Mode != "" && cfg.Mode != "auto" {
		target := defaultBranch
		if ev.EventName == "pull_request" && ev.BaseBranch != "" {
			target = ev.BaseBranch
		} else if ev.EventName == "push" && ev.Branch != "" {
			target = ev.Branch
		}
		return Resolution{
			Mode:         cfg.Mode,
			TargetBranch: target,
			Reason:       "explicitly configured in .readme-bot.yml",
		}
	}

	// Auto mode: adapt to event type and branch topology.
	if ev.EventName == "pull_request" {
		target := ev.BaseBranch
		if target == "" {
			target = defaultBranch
		}
		// Always use promotion-aware for PRs: it either commits back to the feature
		// branch (auto_commit_pr=true) or fails the check with a diff so the author
		// knows to run `readme-bot run` locally before merging.
		return Resolution{
			Mode:         "promotion-aware",
			TargetBranch: target,
			Reason:       "auto-selected promotion-aware for pull_request event",
		}
	}

	if ev.EventName == "push" {
		branch := ev.Branch
		if branch == "" {
			branch = defaultBranch
		}
		if integration != "" {
			return Resolution{
				Mode:         "promotion-aware",
				TargetBranch: branch,
				Reason:       "auto-selected promotion-aware mode because an integration branch is configured",
			}
		}
		if isProtected != nil && ev.Token != "" && ev.RepoSlug != "" {
			if prot, err := isProtected(branch); err == nil && prot {
				return Resolution{
					Mode:         "rolling-pr",
					TargetBranch: branch,
					Reason:       "auto-selected rolling-pr because branch protection is enabled",
				}
			}
		}
		return Resolution{
			Mode:         "direct",
			TargetBranch: branch,
			Reason:       "auto-selected direct mode for unprotected push",
		}
	}

	return Resolution{
		Mode:         "check-only",
		TargetBranch: defaultBranch,
		Reason:       "auto-selected check-only outside push/pull_request events",
	}
}
