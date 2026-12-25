package scan

import (
	"bytes"
	"os/exec"
	"regexp"
	"strconv"
	"strings"
)

// CommitInfo holds a single commit parsed from git log.
type CommitInfo struct {
	Hash    string
	Subject string
	Author  string
	Email   string
	Date    string
}

// GitInfo summarizes repository git metadata. All fields degrade gracefully
// when the directory is not a git repo or has no commits/remotes/tags.
type GitInfo struct {
	IsRepo        bool
	RepoSlug      string // e.g. "owner/repo"
	DefaultBranch string
	CurrentBranch string
	Branches      []string
	LatestTag     string
	Commits       []CommitInfo
}

var (
	sshRemoteRe   = regexp.MustCompile(`^git@[^:]+:([^/]+/[^/]+?)(?:\.git)?$`)
	httpsRemoteRe = regexp.MustCompile(`^https?://[^/]+/([^/]+/[^/]+?)(?:\.git)?/?$`)
	botAuthors    = []string{"readme-bot[bot]", "github-actions[bot]", "dependabot[bot]", "renovate[bot]"}
)

// InspectGit gathers non-fatal git metadata from root.
func InspectGit(root string, maxCommits int, sinceTag bool) GitInfo {
	info := GitInfo{DefaultBranch: "main"}
	if _, err := runGit(root, "rev-parse", "--is-inside-work-tree"); err != nil {
		return info
	}
	info.IsRepo = true

	if remote, err := runGit(root, "remote", "get-url", "origin"); err == nil {
		info.RepoSlug = ParseRepoSlug(remote)
	}
	if br, err := runGit(root, "rev-parse", "--abbrev-ref", "HEAD"); err == nil && br != "HEAD" {
		info.CurrentBranch = br
	}
	info.DefaultBranch = detectDefaultBranch(root, info.CurrentBranch)
	info.Branches = listBranches(root)

	if tag, err := runGit(root, "describe", "--tags", "--abbrev=0"); err == nil {
		info.LatestTag = tag
	}

	if maxCommits <= 0 {
		maxCommits = 20
	}
	info.Commits = readCommits(root, info.LatestTag, maxCommits, sinceTag)
	return info
}

// ParseRepoSlug extracts "owner/repo" from a GitHub HTTPS or SSH remote URL.
func ParseRepoSlug(remoteURL string) string {
	remoteURL = strings.TrimSpace(remoteURL)
	if m := sshRemoteRe.FindStringSubmatch(remoteURL); m != nil {
		return m[1]
	}
	if m := httpsRemoteRe.FindStringSubmatch(remoteURL); m != nil {
		return m[1]
	}
	return ""
}

func detectDefaultBranch(root, current string) string {
	if ref, err := runGit(root, "symbolic-ref", "--short", "refs/remotes/origin/HEAD"); err == nil {
		return strings.TrimPrefix(ref, "origin/")
	}
	for _, candidate := range []string{"main", "master"} {
		if _, err := runGit(root, "show-ref", "--verify", "--quiet", "refs/heads/"+candidate); err == nil {
			return candidate
		}
		if _, err := runGit(root, "show-ref", "--verify", "--quiet", "refs/remotes/origin/"+candidate); err == nil {
			return candidate
		}
	}
	if current != "" {
		return current
	}
	return "main"
}

func listBranches(root string) []string {
	out, err := runGit(root, "for-each-ref", "--format=%(refname:short)", "refs/heads", "refs/remotes/origin")
	if err != nil || out == "" {
		return nil
	}
	seen := map[string]bool{}
	var branches []string
	for _, line := range strings.Split(out, "\n") {
		name := strings.TrimSpace(line)
		name = strings.TrimPrefix(name, "origin/")
		if name == "" || name == "HEAD" || name == "origin" || seen[name] {
			continue
		}
		seen[name] = true
		branches = append(branches, name)
	}
	return branches
}

func readCommits(root, latestTag string, maxCommits int, sinceTag bool) []CommitInfo {
	revRange := "HEAD"
	if sinceTag && latestTag != "" {
		revRange = latestTag + "..HEAD"
	}
	args := []string{
		"log",
		revRange,
		"--no-merges",
		"-n", strconv.Itoa(maxCommits * 2), // over-fetch so skipping bot commits still fills quota
		"--format=%h%x1f%s%x1f%an%x1f%ae%x1f%cs",
	}
	out, err := runGit(root, args...)
	if err != nil || out == "" {
		// If tag range is empty, fall back cleanly with empty slice.
		return nil
	}
	var commits []CommitInfo
	for _, line := range strings.Split(out, "\n") {
		if line == "" {
			continue
		}
		parts := strings.Split(line, "\x1f")
		if len(parts) < 5 {
			continue
		}
		c := CommitInfo{
			Hash:    parts[0],
			Subject: strings.TrimSpace(parts[1]),
			Author:  parts[2],
			Email:   parts[3],
			Date:    parts[4],
		}
		if IsBotCommit(c) {
			continue
		}
		commits = append(commits, c)
		if len(commits) >= maxCommits {
			break
		}
	}
	return commits
}

// ReadmeStaleness inspects git history to find out how long the README has been untouched.
// It returns:
//   - lastReadmeCommit: the most recent commit that modified the readme file (may be zero-value if never committed)
//   - commitsSince: all human commits to the repo since that README commit (capped at 200)
//   - isFirstRun: true when the README has never been committed (brand new repo or file)
func ReadmeStaleness(root, readmeRel string) (lastReadmeCommit CommitInfo, commitsSince []CommitInfo, isFirstRun bool) {
	// Find the last commit that touched the readme file.
	logArgs := []string{
		"log", "--no-merges", "-1",
		"--format=%h%x1f%s%x1f%an%x1f%ae%x1f%cs",
		"--", readmeRel,
	}
	out, err := runGit(root, logArgs...)
	if err == nil && out != "" {
		parts := strings.Split(out, "\x1f")
		if len(parts) >= 5 {
			lastReadmeCommit = CommitInfo{
				Hash:    parts[0],
				Subject: strings.TrimSpace(parts[1]),
				Author:  parts[2],
				Email:   parts[3],
				Date:    parts[4],
			}
		}
	}

	isFirstRun = lastReadmeCommit.Hash == ""

	// Collect all human commits since the last README commit (or all commits if first run).
	revRange := "HEAD"
	if lastReadmeCommit.Hash != "" {
		revRange = lastReadmeCommit.Hash + "..HEAD"
	}
	logAll := []string{
		"log", revRange, "--no-merges", "-n", "200",
		"--format=%h%x1f%s%x1f%an%x1f%ae%x1f%cs",
	}
	out2, err := runGit(root, logAll...)
	if err == nil && out2 != "" {
		for _, line := range strings.Split(out2, "\n") {
			if line == "" {
				continue
			}
			parts := strings.Split(line, "\x1f")
			if len(parts) < 5 {
				continue
			}
			c := CommitInfo{
				Hash:    parts[0],
				Subject: strings.TrimSpace(parts[1]),
				Author:  parts[2],
				Email:   parts[3],
				Date:    parts[4],
			}
			if !IsBotCommit(c) {
				commitsSince = append(commitsSince, c)
			}
		}
	}
	return lastReadmeCommit, commitsSince, isFirstRun
}

// IsBotCommit returns true if the commit looks like an automated readme-bot/CI commit.
func IsBotCommit(c CommitInfo) bool {
	lowerAuthor := strings.ToLower(c.Author)
	lowerEmail := strings.ToLower(c.Email)
	lowerSubj := strings.ToLower(c.Subject)
	for _, b := range botAuthors {
		if lowerAuthor == b || strings.Contains(lowerEmail, b) {
			return true
		}
	}
	return strings.Contains(lowerSubj, "[skip readme-bot]")
}

// ChangedFiles returns files modified between before and after git refs.
func ChangedFiles(root, before, after string) ([]string, error) {
	out, err := runGit(root, "diff", "--name-only", before, after)
	if err != nil {
		return nil, err
	}
	if out == "" {
		return nil, nil
	}
	var files []string
	for _, line := range strings.Split(out, "\n") {
		line = strings.TrimSpace(line)
		if line != "" {
			files = append(files, strings.ReplaceAll(line, "\\", "/"))
		}
	}
	return files, nil
}

// LastCommit returns the HEAD commit metadata.
func LastCommit(root string) (CommitInfo, error) {
	out, err := runGit(root, "log", "-1", "--format=%h%x1f%s%x1f%an%x1f%ae%x1f%cs")
	if err != nil {
		return CommitInfo{}, err
	}
	parts := strings.Split(out, "\x1f")
	if len(parts) < 5 {
		return CommitInfo{}, nil
	}
	return CommitInfo{
		Hash:    parts[0],
		Subject: parts[1],
		Author:  parts[2],
		Email:   parts[3],
		Date:    parts[4],
	}, nil
}

// DetectIntegrationBranch checks repo branches for common integration branch names.
func DetectIntegrationBranch(branches []string, defaultBranch string) string {
	candidates := []string{"staging", "develop", "dev", "next"}
	present := map[string]bool{}
	for _, b := range branches {
		present[strings.ToLower(b)] = true
	}
	for _, c := range candidates {
		if c != strings.ToLower(defaultBranch) && present[c] {
			return c
		}
	}
	return ""
}

func runGit(root string, args ...string) (string, error) {
	cmd := exec.Command("git", args...)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return strings.TrimSpace(stdout.String()), nil
}
