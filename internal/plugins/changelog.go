package plugins

import (
	"fmt"
	"regexp"
	"strings"
)

type changelogPlugin struct{}

func (changelogPlugin) Name() string { return "changelog" }

var convCommitRe = regexp.MustCompile(`^([a-zA-Z]+)(?:\(([^)]+)\))?(!)?:\s*(.+)$`)

type convGroup struct {
	key   string
	title string
}

var convGroups = []convGroup{
	{"breaking", "Breaking Changes"},
	{"feat", "Features"},
	{"fix", "Fixes"},
	{"perf", "Performance"},
	{"refactor", "Refactors"},
	{"docs", "Documentation"},
	{"test", "Tests"},
	{"ci", "CI"},
	{"build", "Build"},
	{"chore", "Chores"},
	{"other", "Other"},
}

func (changelogPlugin) Render(ctx Context) (string, bool, error) {
	commits := ctx.Repo.Git.Commits
	if len(commits) == 0 {
		if ctx.Repo.Git.LatestTag != "" {
			return fmt.Sprintf("_No changes since `%s`._", ctx.Repo.Git.LatestTag), true, nil
		}
		return "_No commits recorded yet._", true, nil
	}

	buckets := map[string][]string{}
	for _, c := range commits {
		typ := "other"
		scope := ""
		msg := c.Subject
		breaking := false

		if m := convCommitRe.FindStringSubmatch(c.Subject); m != nil {
			typ = strings.ToLower(m[1])
			scope = m[2]
			breaking = m[3] == "!"
			msg = strings.TrimSpace(m[4])
		}
		entry := msg
		if scope != "" {
			entry = fmt.Sprintf("**%s:** %s", scope, msg)
		}
		line := fmt.Sprintf("- %s (`%s`)", entry, c.Hash)
		if breaking {
			buckets["breaking"] = append(buckets["breaking"], line)
			continue
		}
		known := false
		for _, g := range convGroups {
			if g.key == typ {
				known = true
				break
			}
		}
		if !known {
			typ = "other"
		}
		buckets[typ] = append(buckets[typ], line)
	}

	var b strings.Builder
	if ctx.Repo.Git.LatestTag != "" {
		fmt.Fprintf(&b, "_Changes since `%s`:_\n\n", ctx.Repo.Git.LatestTag)
	}
	for _, g := range convGroups {
		items := buckets[g.key]
		if len(items) == 0 {
			continue
		}
		fmt.Fprintf(&b, "### %s\n\n", g.title)
		for _, item := range items {
			b.WriteString(item + "\n")
		}
		b.WriteString("\n")
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}
