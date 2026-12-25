package plugins

import (
	"fmt"
	"regexp"
	"strings"
)

type makefilePlugin struct{}

func (makefilePlugin) Name() string { return "makefile" }

type makeTarget struct {
	Name        string
	Description string
}

var makeTargetRe = regexp.MustCompile(`^([a-zA-Z0-9_.-]+):[^#]*##\s*(.+)$`)

func (makefilePlugin) Render(ctx Context) (string, bool, error) {
	targets := parseMakefile(ctx.Repo)
	if len(targets) == 0 {
		return "", false, nil
	}
	var b strings.Builder
	b.WriteString("| Target | Description |\n")
	b.WriteString("| :--- | :--- |\n")
	for _, t := range targets {
		fmt.Fprintf(&b, "| `make %s` | %s |\n", t.Name, escapeTableCell(t.Description))
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}

func parseMakefile(repo interface{ ReadFile(string) (string, bool) }) []makeTarget {
	text, ok := repo.ReadFile("Makefile")
	if !ok {
		return nil
	}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	var out []makeTarget
	for _, line := range strings.Split(text, "\n") {
		m := makeTargetRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := strings.TrimSpace(m[1])
		if strings.HasPrefix(name, ".") {
			continue
		}
		out = append(out, makeTarget{
			Name:        name,
			Description: strings.TrimSpace(m[2]),
		})
	}
	return out
}
