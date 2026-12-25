package plugins

import (
	"fmt"
	"strings"
)

type stackPlugin struct{}

func (stackPlugin) Name() string { return "stack" }

func (stackPlugin) Render(ctx Context) (string, bool, error) {
	var items []string
	if info := parseGoMod(ctx.Repo); info != nil {
		label := "Go"
		if info.GoVersion != "" {
			label += " `" + info.GoVersion + "`"
		}
		items = append(items, label)
	}
	if info := parseNode(ctx.Repo); info != nil {
		label := fmt.Sprintf("Node.js (`%s`)", info.PackageManager)
		if info.Workspaces {
			label += " · workspaces"
		}
		items = append(items, label)
	}
	if info := parsePython(ctx.Repo); info != nil {
		label := fmt.Sprintf("Python (`%s`)", info.Manager)
		if info.RequiresPython != "" {
			label += " " + info.RequiresPython
		}
		items = append(items, label)
	}
	if info := parseRust(ctx.Repo); info != nil {
		label := "Rust"
		if info.Edition != "" {
			label += fmt.Sprintf(" (edition `%s`)", info.Edition)
		}
		if len(info.WorkspaceMembers) > 0 {
			label += fmt.Sprintf(" · %d workspace crates", len(info.WorkspaceMembers))
		}
		items = append(items, label)
	}
	if info := parseDocker(ctx.Repo); info != nil {
		if info.HasCompose {
			items = append(items, fmt.Sprintf("Docker / Compose (%d services)", len(info.Services)))
		} else {
			items = append(items, "Docker")
		}
	}
	if ctx.Repo.HasFile("Makefile") {
		items = append(items, "Makefile")
	}
	if len(ctx.Repo.Workflows) > 0 {
		items = append(items, fmt.Sprintf("GitHub Actions (%d workflows)", len(ctx.Repo.Workflows)))
	}
	if ctx.Repo.License != "" {
		items = append(items, fmt.Sprintf("License: `%s`", ctx.Repo.License))
	}

	if len(items) == 0 {
		return "", false, nil
	}
	var b strings.Builder
	for _, it := range items {
		fmt.Fprintf(&b, "- %s\n", it)
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}

type scriptsPlugin struct{}

func (scriptsPlugin) Name() string { return "scripts" }

func (scriptsPlugin) Render(ctx Context) (string, bool, error) {
	type cmdRow struct {
		cmd    string
		detail string
		source string
	}
	var rows []cmdRow

	if targets := parseMakefile(ctx.Repo); len(targets) > 0 {
		for _, t := range targets {
			rows = append(rows, cmdRow{
				cmd:    "make " + t.Name,
				detail: t.Description,
				source: "Makefile",
			})
		}
	}
	if nodeInfo := parseNode(ctx.Repo); nodeInfo != nil && len(nodeInfo.Scripts) > 0 {
		runPrefix := nodeInfo.PackageManager + " run "
		if nodeInfo.PackageManager == "yarn" {
			runPrefix = "yarn "
		}
		for _, k := range sortedMapKeys(nodeInfo.Scripts) {
			rows = append(rows, cmdRow{
				cmd:    runPrefix + k,
				detail: nodeInfo.Scripts[k],
				source: "package.json",
			})
		}
	}
	if pyInfo := parsePython(ctx.Repo); pyInfo != nil && len(pyInfo.Scripts) > 0 {
		for _, k := range sortedMapKeys(pyInfo.Scripts) {
			rows = append(rows, cmdRow{
				cmd:    k,
				detail: pyInfo.Scripts[k],
				source: "pyproject.toml",
			})
		}
	}
	if goInfo := parseGoMod(ctx.Repo); goInfo != nil && len(goInfo.Binaries) > 0 {
		for _, bin := range goInfo.Binaries {
			rows = append(rows, cmdRow{
				cmd:    "go run ./cmd/" + bin,
				detail: "Run " + bin + " binary",
				source: "go.mod",
			})
		}
	}
	if rsInfo := parseRust(ctx.Repo); rsInfo != nil && len(rsInfo.Binaries) > 0 {
		for _, bin := range rsInfo.Binaries {
			rows = append(rows, cmdRow{
				cmd:    "cargo run --bin " + bin,
				detail: "Run " + bin + " binary",
				source: "Cargo.toml",
			})
		}
	}

	if len(rows) == 0 {
		return "", false, nil
	}

	var b strings.Builder
	b.WriteString("| Command | Description | Source |\n")
	b.WriteString("| :--- | :--- | :--- |\n")
	for _, r := range rows {
		fmt.Fprintf(&b, "| `%s` | %s | `%s` |\n",
			escapeTableCell(r.cmd), escapeTableCell(r.detail), r.source)
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}
