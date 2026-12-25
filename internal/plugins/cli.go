package plugins

import (
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/scan"
)

type cliPlugin struct{}

func (cliPlugin) Name() string { return "cli" }

type cliFlag struct {
	Scope   string
	Name    string
	Type    string
	Default string
	Usage   string
	Source  string
}

type cliCommand struct {
	Name   string
	Desc   string
	Source string
}

var (
	// Go stdlib flag / FlagSet
	goFlagSetRe = regexp.MustCompile(`flag\.NewFlagSet\(\s*"([a-zA-Z0-9_.:-]+)"`)
	goFlagRe    = regexp.MustCompile(`\.(String|Bool|Int|Int64|Uint|Float64|Duration)\(\s*"([a-zA-Z0-9_-]+)"\s*,\s*([^,]+?)\s*,\s*"([^"]*)"\s*\)`)
	goFuncCmdRe = regexp.MustCompile(`^func\s+cmd([A-Z][a-zA-Z0-9_]*)\s*\(`)

	// Go Cobra
	cobraUseRe   = regexp.MustCompile(`Use:\s*"([a-zA-Z0-9_.-]+)(?:\s+[^"]*)?"`)
	cobraShortRe = regexp.MustCompile(`Short:\s*"([^"]+)"`)
	cobraFlagRe  = regexp.MustCompile(`\.(StringP|BoolP|IntP|String|Bool|Int)\(\s*"([a-zA-Z0-9_-]+)"\s*,\s*(?:"[a-zA-Z0-9]?"\s*,\s*)?([^,]+?)\s*,\s*"([^"]*)"\s*\)`)

	// Python argparse / click
	pyParserRe = regexp.MustCompile(`add_parser\(\s*["']([a-zA-Z0-9_.-]+)["'](?:[^)]*help\s*=\s*["']([^"']+)["'])?`)
	pyArgRe    = regexp.MustCompile(`add_argument\(\s*["'](--?[a-zA-Z0-9_-]+)["'](?:[^)]*help\s*=\s*["']([^"']+)["'])?`)
	clickCmdRe = regexp.MustCompile(`@[a-zA-Z_][a-zA-Z0-9_.]*\.command\(\s*(?:["']([a-zA-Z0-9_.-]+)["'])?`)
	clickOptRe = regexp.MustCompile(`@click\.option\(\s*["']([^"']+)["'](?:[^)]*help\s*=\s*["']([^"']+)["'])?`)

	// Node Commander.js
	commanderCmdRe = regexp.MustCompile(`\.command\(\s*["']([a-zA-Z0-9_.-]+)(?:\s+[^"']*)?["']\s*\)`)
	commanderOptRe = regexp.MustCompile(`\.option\(\s*["']([^"']+)["']\s*,\s*["']([^"']+)["']`)
)

func (cliPlugin) Render(ctx Context) (string, bool, error) {
	cmds, flags := extractCLI(ctx.Repo)
	if len(cmds) == 0 && len(flags) == 0 {
		return "", false, nil
	}

	var b strings.Builder
	if len(cmds) > 0 {
		hasDesc := false
		for _, c := range cmds {
			if c.Desc != "" {
				hasDesc = true
				break
			}
		}
		if hasDesc {
			b.WriteString("| Command | Description | Source |\n")
			b.WriteString("| :--- | :--- | :--- |\n")
			for _, c := range cmds {
				desc := escapeTableCell(c.Desc)
				if desc == "" {
					desc = "—"
				}
				fmt.Fprintf(&b, "| `%s` | %s | `%s` |\n", c.Name, desc, c.Source)
			}
		}
	}

	if len(flags) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("| Command | Flag | Type | Default | Description |\n")
		b.WriteString("| :--- | :--- | :--- | :--- | :--- |\n")
		for _, f := range flags {
			scope := f.Scope
			if scope == "" {
				scope = "_global_"
			} else {
				scope = "`" + scope + "`"
			}
			def := "—"
			if f.Default != "" {
				def = "`" + escapeTableCell(f.Default) + "`"
			}
			typ := f.Type
			if typ == "" {
				typ = "string"
			}
			flagName := f.Name
			if !strings.HasPrefix(flagName, "-") {
				flagName = "--" + flagName
			}
			desc := escapeTableCell(f.Usage)
			if desc == "" {
				desc = "—"
			}
			fmt.Fprintf(&b, "| %s | `%s` | `%s` | %s | %s |\n",
				scope, escapeTableCell(flagName), strings.ToLower(typ), def, desc)
		}
	}

	if b.Len() == 0 {
		return "", false, nil
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}

func extractCLI(repo *scan.Repo) ([]cliCommand, []cliFlag) {
	var cmds []cliCommand
	var flags []cliFlag
	seenCmd := map[string]bool{}
	seenFlag := map[string]bool{}

	addCmd := func(c cliCommand) {
		if c.Name == "" || seenCmd[c.Name] {
			return
		}
		seenCmd[c.Name] = true
		cmds = append(cmds, c)
	}
	addFlag := func(f cliFlag) {
		key := f.Scope + "::" + f.Name
		if f.Name == "" || seenFlag[key] {
			return
		}
		seenFlag[key] = true
		flags = append(flags, f)
	}

	for _, f := range repo.Files {
		if f.IsDir || isTestFile(f.Path) {
			continue
		}
		ext := strings.ToLower(path.Ext(f.Path))
		src := path.Base(f.Path)

		switch ext {
		case ".go":
			raw, ok := repo.ReadFile(f.Path)
			if !ok {
				continue
			}
			cList, fList := parseGoCLI(raw, src)
			for _, c := range cList {
				addCmd(c)
			}
			for _, fl := range fList {
				addFlag(fl)
			}
		case ".py":
			raw, ok := repo.ReadFile(f.Path)
			if !ok {
				continue
			}
			cList, fList := parsePythonCLI(raw, src)
			for _, c := range cList {
				addCmd(c)
			}
			for _, fl := range fList {
				addFlag(fl)
			}
		case ".ts", ".js", ".mjs", ".cjs":
			raw, ok := repo.ReadFile(f.Path)
			if !ok {
				continue
			}
			cList, fList := parseNodeCLI(raw, src)
			for _, c := range cList {
				addCmd(c)
			}
			for _, fl := range fList {
				addFlag(fl)
			}
		}
	}

	sort.Slice(cmds, func(i, j int) bool {
		return cmds[i].Name < cmds[j].Name
	})
	sort.Slice(flags, func(i, j int) bool {
		if flags[i].Scope == flags[j].Scope {
			return flags[i].Name < flags[j].Name
		}
		return flags[i].Scope < flags[j].Scope
	})
	return cmds, flags
}

func parseGoCLI(raw, src string) ([]cliCommand, []cliFlag) {
	var cmds []cliCommand
	var flags []cliFlag
	lines := strings.Split(strings.ReplaceAll(raw, "\r\n", "\n"), "\n")

	scope := ""
	hasCobra := strings.Contains(raw, "cobra.Command")

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)

		if m := goFuncCmdRe.FindStringSubmatch(trimmed); m != nil {
			scope = strings.ToLower(m[1])
		}
		if m := goFlagSetRe.FindStringSubmatch(trimmed); m != nil {
			scope = m[1]
		}
		if hasCobra && strings.Contains(trimmed, "cobra.Command{") {
			cmdName := ""
			short := ""
			for j := i; j < len(lines) && j < i+12; j++ {
				if cm := cobraUseRe.FindStringSubmatch(lines[j]); cm != nil && cmdName == "" {
					cmdName = cm[1]
				}
				if sm := cobraShortRe.FindStringSubmatch(lines[j]); sm != nil && short == "" {
					short = sm[1]
				}
				if strings.Contains(lines[j], "}") && cmdName != "" {
					break
				}
			}
			if cmdName != "" {
				cmds = append(cmds, cliCommand{Name: cmdName, Desc: short, Source: src})
				scope = cmdName
			}
		}

		// Standard Go flag.FlagSet / flag package / Cobra declarations.
		if strings.Contains(trimmed, ".String(") || strings.Contains(trimmed, ".Bool(") ||
			strings.Contains(trimmed, ".Int(") || strings.Contains(trimmed, ".Int64(") ||
			strings.Contains(trimmed, ".Uint(") || strings.Contains(trimmed, ".Float64(") ||
			strings.Contains(trimmed, ".Duration(") ||
			strings.Contains(trimmed, ".StringP(") || strings.Contains(trimmed, ".BoolP(") ||
			strings.Contains(trimmed, ".IntP(") {
			if strings.Contains(trimmed, "Flags()") {
				if cm := cobraFlagRe.FindStringSubmatch(trimmed); cm != nil {
					flags = append(flags, cliFlag{
						Scope:   scope,
						Name:    "--" + cm[2],
						Type:    strings.TrimSuffix(cm[1], "P"),
						Default: strings.Trim(cm[3], `"`),
						Usage:   cm[4],
						Source:  src,
					})
				}
				continue
			}
			// Guard against unrelated .String() calls; require fs/flag prefix.
			if strings.Contains(trimmed, "fs.") || strings.Contains(trimmed, "flag.") || strings.Contains(trimmed, "flags.") {
				if fm := goFlagRe.FindStringSubmatch(trimmed); fm != nil {
					flags = append(flags, cliFlag{
						Scope:   scope,
						Name:    "--" + fm[2],
						Type:    fm[1],
						Default: strings.Trim(fm[3], `"`),
						Usage:   fm[4],
						Source:  src,
					})
				}
			}
		}
	}
	return cmds, flags
}

func parsePythonCLI(raw, src string) ([]cliCommand, []cliFlag) {
	var cmds []cliCommand
	var flags []cliFlag
	if !strings.Contains(raw, "argparse") && !strings.Contains(raw, "click") {
		return nil, nil
	}
	for _, m := range pyParserRe.FindAllStringSubmatch(raw, -1) {
		cmds = append(cmds, cliCommand{Name: m[1], Desc: m[2], Source: src})
	}
	for _, m := range pyArgRe.FindAllStringSubmatch(raw, -1) {
		flags = append(flags, cliFlag{Name: m[1], Type: "option", Usage: m[2], Source: src})
	}
	for _, m := range clickCmdRe.FindAllStringSubmatch(raw, -1) {
		if m[1] != "" {
			cmds = append(cmds, cliCommand{Name: m[1], Source: src})
		}
	}
	for _, m := range clickOptRe.FindAllStringSubmatch(raw, -1) {
		flags = append(flags, cliFlag{Name: m[1], Type: "option", Usage: m[2], Source: src})
	}
	return cmds, flags
}

func parseNodeCLI(raw, src string) ([]cliCommand, []cliFlag) {
	if !strings.Contains(raw, "commander") && !strings.Contains(raw, "new Command(") {
		return nil, nil
	}
	var cmds []cliCommand
	var flags []cliFlag
	for _, m := range commanderCmdRe.FindAllStringSubmatch(raw, -1) {
		cmds = append(cmds, cliCommand{Name: m[1], Source: src})
	}
	for _, m := range commanderOptRe.FindAllStringSubmatch(raw, -1) {
		flags = append(flags, cliFlag{Name: m[1], Type: "option", Usage: m[2], Source: src})
	}
	return cmds, flags
}
