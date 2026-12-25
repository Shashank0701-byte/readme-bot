package workflow

import (
	"bytes"
	"fmt"
	"os/exec"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
)

func configureGitIdentity(root string, bot config.BotConfig) error {
	if _, err := gitCmd(root, "config", "user.name", bot.AuthorName); err != nil {
		return err
	}
	if _, err := gitCmd(root, "config", "user.email", bot.AuthorEmail); err != nil {
		return err
	}
	return nil
}

func commitAndPushDirect(root string, cfg config.Config, files []string, branch string) error {
	if err := configureGitIdentity(root, cfg.Bot); err != nil {
		return fmt.Errorf("configure git identity: %w", err)
	}
	addArgs := append([]string{"add", "--"}, files...)
	if _, err := gitCmd(root, addArgs...); err != nil {
		return fmt.Errorf("git add: %w", err)
	}
	if _, err := gitCmd(root, "commit", "-m", cfg.Bot.CommitMsg); err != nil {
		return fmt.Errorf("git commit: %w", err)
	}
	if branch == "" {
		_, err := gitCmd(root, "push")
		return err
	}
	if _, err := gitCmd(root, "push", "origin", "HEAD:"+branch); err != nil {
		return fmt.Errorf("git push %s: %w", branch, err)
	}
	return nil
}

// pushRollingBranch switches to branch (based on baseBranch), commits files,
// and force-pushes with lease so there is only ever one rolling PR branch.
func pushRollingBranch(root string, cfg config.Config, baseBranch, prBranch string, files []string, commitMsg string) error {
	if err := configureGitIdentity(root, cfg.Bot); err != nil {
		return fmt.Errorf("configure git identity: %w", err)
	}
	origHead, _ := gitCmd(root, "rev-parse", "--abbrev-ref", "HEAD")

	// Try fetching baseBranch when a remote exists; ignore cleanly if offline/local-only.
	if _, err := gitCmd(root, "fetch", "origin", baseBranch); err == nil {
		if _, err := gitCmd(root, "checkout", "-B", prBranch, "origin/"+baseBranch); err != nil {
			return fmt.Errorf("checkout rolling branch from origin/%s: %w", baseBranch, err)
		}
	} else {
		if _, err := gitCmd(root, "checkout", "-B", prBranch); err != nil {
			return fmt.Errorf("checkout rolling branch: %w", err)
		}
	}

	defer func() {
		if origHead != "" && origHead != "HEAD" && origHead != prBranch {
			_, _ = gitCmd(root, "checkout", origHead)
		}
	}()

	addArgs := append([]string{"add", "--"}, files...)
	if _, err := gitCmd(root, addArgs...); err != nil {
		return fmt.Errorf("git add: %w", err)
	}
	// Only commit if staged diff is non-empty.
	if _, err := gitCmd(root, "diff", "--cached", "--quiet"); err == nil {
		return nil
	}
	if commitMsg == "" {
		commitMsg = cfg.Bot.CommitMsg
	}
	if _, err := gitCmd(root, "commit", "-m", commitMsg); err != nil {
		return fmt.Errorf("git commit: %w", err)
	}
	if _, err := gitCmd(root, "push", "--force-with-lease", "origin", prBranch+":"+prBranch); err != nil {
		return fmt.Errorf("git push %s: %w", prBranch, err)
	}
	return nil
}

func gitCmd(root string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", fmt.Errorf("git %s: %w (%s)", strings.Join(args, " "), err, strings.TrimSpace(stderr.String()))
	}
	return strings.TrimSpace(stdout.String()), nil
}
