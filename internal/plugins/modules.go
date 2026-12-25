package plugins

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/scan"
	"github.com/Shashank0701-byte/readme-bot/internal/toml"
)

type modulesPlugin struct{}

func (modulesPlugin) Name() string { return "modules" }

type moduleEntry struct {
	Path   string
	Desc   string
	Source string
}

var moduleRoots = map[string]bool{
	"cmd":      true,
	"internal": true,
	"pkg":      true,
	"packages": true,
	"apps":     true,
	"services": true,
	"libs":     true,
	"modules":  true,
	"crates":   true,
	"src":      true,
}

var goPkgDocRe = regexp.MustCompile(`(?i)^package\s+[a-zA-Z0-9_]+\s+(.+)$`)

func (modulesPlugin) Render(ctx Context) (string, bool, error) {
	entries := extractModules(ctx.Repo)
	if len(entries) == 0 {
		return "", false, nil
	}
	var b strings.Builder
	b.WriteString("| Module | Description | Source |\n")
	b.WriteString("| :--- | :--- | :--- |\n")
	for _, e := range entries {
		fmt.Fprintf(&b, "| `%s` | %s | `%s` |\n",
			e.Path, escapeTableCell(e.Desc), e.Source)
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}

func extractModules(repo *scan.Repo) []moduleEntry {
	dirFiles := map[string][]string{}
	for _, f := range repo.Files {
		if f.IsDir {
			continue
		}
		dir := path.Dir(f.Path)
		if dir == "." {
			continue
		}
		parts := strings.Split(dir, "/")
		if len(parts) < 2 || len(parts) > 2 {
			continue
		}
		if !moduleRoots[parts[0]] {
			continue
		}
		dirFiles[dir] = append(dirFiles[dir], f.Path)
	}

	dirs := make([]string, 0, len(dirFiles))
	for d := range dirFiles {
		dirs = append(dirs, d)
	}
	sort.Strings(dirs)

	var entries []moduleEntry
	for _, d := range dirs {
		files := dirFiles[d]
		sort.Strings(files)
		if desc, src := describeModuleDir(repo, d, files); desc != "" {
			entries = append(entries, moduleEntry{
				Path:   d,
				Desc:   truncateSentence(desc, 140),
				Source: src,
			})
		}
	}
	return entries
}

func describeModuleDir(repo *scan.Repo, dir string, files []string) (string, string) {
	// 1. Sub-package README.md
	for _, f := range files {
		if strings.EqualFold(path.Base(f), "README.md") {
			if raw, ok := repo.ReadFile(f); ok {
				if s := firstMarkdownSummary(raw); s != "" {
					return s, "README"
				}
			}
		}
	}
	// 2. Node package.json description
	if repo.HasFile(dir + "/package.json") {
		if raw, ok := repo.ReadFile(dir + "/package.json"); ok {
			var pkg struct {
				Description string `json:"description"`
			}
			if json.Unmarshal([]byte(raw), &pkg) == nil && strings.TrimSpace(pkg.Description) != "" {
				return strings.TrimSpace(pkg.Description), "package.json"
			}
		}
	}
	// 3. Rust Cargo.toml description
	if repo.HasFile(dir + "/Cargo.toml") {
		if raw, ok := repo.ReadFile(dir + "/Cargo.toml"); ok {
			doc := toml.Parse(raw)
			if desc := strings.TrimSpace(doc.String("package", "description")); desc != "" {
				return desc, "Cargo.toml"
			}
		}
	}
	// 4. Go doc.go or any *.go package comment
	if desc := extractGoDirDoc(repo, files); desc != "" {
		return desc, "Go"
	}
	// 5. Python __init__.py docstring
	for _, f := range files {
		if path.Base(f) == "__init__.py" {
			if raw, ok := repo.ReadFile(f); ok {
				if s := extractPythonDocstring(raw); s != "" {
					return s, "Python"
				}
			}
		}
	}
	// 6. JS/TS index file JSDoc or leading comment
	for _, f := range files {
		base := path.Base(f)
		if base == "index.ts" || base == "index.js" || base == "index.tsx" || base == "index.jsx" {
			if raw, ok := repo.ReadFile(f); ok {
				if s := extractLeadingJSComment(raw); s != "" {
					return s, "JS/TS"
				}
			}
		}
	}
	return "", ""
}

func extractGoDirDoc(repo *scan.Repo, files []string) string {
	// Prefer doc.go first.
	ordered := make([]string, 0, len(files))
	for _, f := range files {
		if strings.HasSuffix(f, ".go") && !strings.HasSuffix(f, "_test.go") && path.Base(f) == "doc.go" {
			ordered = append(ordered, f)
		}
	}
	for _, f := range files {
		if strings.HasSuffix(f, ".go") && !strings.HasSuffix(f, "_test.go") && path.Base(f) != "doc.go" {
			ordered = append(ordered, f)
		}
	}

	for _, f := range ordered {
		raw, ok := repo.ReadFile(f)
		if !ok {
			continue
		}
		raw = strings.ReplaceAll(raw, "\r\n", "\n")
		lines := strings.Split(raw, "\n")
		var commentLines []string
		for _, line := range lines {
			trimmed := strings.TrimSpace(line)
			if trimmed == "" {
				if len(commentLines) > 0 {
					commentLines = nil
				}
				continue
			}
			if strings.HasPrefix(trimmed, "//") {
				commentLines = append(commentLines, strings.TrimSpace(strings.TrimPrefix(trimmed, "//")))
				continue
			}
			if strings.HasPrefix(trimmed, "/*") {
				block := strings.TrimPrefix(trimmed, "/*")
				if end := strings.Index(block, "*/"); end >= 0 {
					block = block[:end]
				}
				commentLines = append(commentLines, strings.TrimSpace(strings.TrimPrefix(block, "*")))
				continue
			}
			if strings.HasPrefix(trimmed, "package ") && len(commentLines) > 0 {
				joined := strings.Join(commentLines, " ")
				joined = strings.TrimSpace(joined)
				if m := goPkgDocRe.FindStringSubmatch(joined); m != nil {
					return capitalizeFirst(m[1])
				}
				return joined
			}
			break
		}
	}
	return ""
}

func extractPythonDocstring(raw string) string {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	for _, delim := range []string{`"""`, `'''`} {
		if strings.HasPrefix(raw, delim) {
			rest := raw[len(delim):]
			if end := strings.Index(rest, delim); end >= 0 {
				doc := strings.TrimSpace(rest[:end])
				return firstLineOrSentence(doc)
			}
		}
	}
	return ""
}

func extractLeadingJSComment(raw string) string {
	raw = strings.TrimSpace(strings.ReplaceAll(raw, "\r\n", "\n"))
	if strings.HasPrefix(raw, "/**") || strings.HasPrefix(raw, "/*") {
		rest := strings.TrimPrefix(strings.TrimPrefix(raw, "/**"), "/*")
		if end := strings.Index(rest, "*/"); end >= 0 {
			var parts []string
			for _, line := range strings.Split(rest[:end], "\n") {
				l := strings.TrimSpace(strings.TrimPrefix(strings.TrimSpace(line), "*"))
				if l == "" || strings.HasPrefix(l, "@") {
					if len(parts) > 0 {
						break
					}
					continue
				}
				parts = append(parts, l)
			}
			if len(parts) > 0 {
				return firstLineOrSentence(strings.Join(parts, " "))
			}
		}
	}
	var lines []string
	for _, line := range strings.Split(raw, "\n") {
		t := strings.TrimSpace(line)
		if strings.HasPrefix(t, "//") {
			lines = append(lines, strings.TrimSpace(strings.TrimPrefix(t, "//")))
			continue
		}
		break
	}
	if len(lines) > 0 {
		return firstLineOrSentence(strings.Join(lines, " "))
	}
	return ""
}

func firstMarkdownSummary(raw string) string {
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	for _, line := range strings.Split(raw, "\n") {
		t := strings.TrimSpace(line)
		if t == "" || strings.HasPrefix(t, "#") || strings.HasPrefix(t, "<!--") || strings.HasPrefix(t, "[![") || strings.HasPrefix(t, "![") {
			continue
		}
		return firstLineOrSentence(t)
	}
	return ""
}

func firstLineOrSentence(s string) string {
	s = strings.Join(strings.Fields(s), " ")
	if idx := strings.Index(s, ". "); idx > 0 {
		return s[:idx+1]
	}
	return s
}

func truncateSentence(s string, maxLen int) string {
	if len(s) <= maxLen {
		return s
	}
	return strings.TrimSpace(s[:maxLen-3]) + "..."
}

func capitalizeFirst(s string) string {
	s = strings.TrimSpace(s)
	if s == "" {
		return s
	}
	return strings.ToUpper(s[:1]) + s[1:]
}
