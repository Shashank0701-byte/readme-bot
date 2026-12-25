// Package lint checks human-written README content for broken links,
// deleted repository paths, removed scripts/targets, and dropped env vars.
package lint

import (
	"bytes"
	"encoding/json"
	"fmt"
	"os"
	"os/exec"
	"path"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/markers"
	"github.com/Shashank0701-byte/readme-bot/internal/scan"
)

// Finding describes a single stale or broken reference detected in README prose.
type Finding struct {
	Line    int    `json:"line"`
	Kind    string `json:"kind"` // broken-link | broken-anchor | stale-path | removed-target | removed-script | removed-env
	Ref     string `json:"ref"`
	Message string `json:"message"`
}

// Options configures optional diff-aware lint checks.
type Options struct {
	ReadmeRel string // e.g. "README.md"
	BeforeSHA string // optional git ref to detect removed .env.example vars
	AfterSHA  string
}

var (
	mdLinkRe       = regexp.MustCompile(`!?\[[^\]]*\]\(([^)\s]+)(?:\s+"[^"]*")?\)`)
	inlineCodeRe   = regexp.MustCompile("`([^`\\n]+)`")
	headingRe      = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
	inlineLinkText = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	stripHTMLRe    = regexp.MustCompile(`<[^>]+>`)
	slugKeepRe     = regexp.MustCompile(`[^a-z0-9\s\-_]`)
	makeTargetLine = regexp.MustCompile(`^([a-zA-Z0-9_.-]+)\s*:([^=]|$)`)
	makeCmdRe      = regexp.MustCompile(`^(?:\$\s+)?make\s+([a-zA-Z0-9_.-]+)\b`)
	nodeRunCmdRe   = regexp.MustCompile(`^(?:\$\s+)?(?:npm|pnpm|bun)\s+run\s+([a-zA-Z0-9_:.-]+)\b`)
)

var nonPathPrefixes = []string{
	"feat/", "feature/", "fix/", "chore/", "bugfix/", "hotfix/", "release/",
	"refs/", "origin/", "application/", "text/", "image/", "audio/", "video/",
	"http:", "https:", "mailto:", "tel:", "data:", "javascript:", "ssh:",
}

var buildOutputDirs = map[string]bool{
	"bin":          true,
	"dist":         true,
	"build":        true,
	"target":       true,
	"node_modules": true,
	".venv":        true,
	"venv":         true,
	"__pycache__":  true,
	".next":        true,
	".nuxt":        true,
	"coverage":     true,
}

var knownCodeExts = map[string]bool{
	".go": true, ".ts": true, ".tsx": true, ".js": true, ".jsx": true,
	".mjs": true, ".cjs": true, ".py": true, ".rs": true, ".java": true,
	".kt": true, ".rb": true, ".sh": true, ".ps1": true, ".yml": true,
	".yaml": true, ".toml": true, ".json": true, ".md": true, ".sql": true,
	".tf": true, ".proto": true, ".css": true, ".html": true, ".vue": true,
	".svelte": true,
}

// Check scans readmeContent (relative to repo.Root) for stale references in
// human-written sections. Content inside marker blocks is owned by generators
// and skipped.
func Check(repo *scan.Repo, readmeContent string, opts Options) []Finding {
	readmeRel := filepath.ToSlash(opts.ReadmeRel)
	if readmeRel == "" {
		readmeRel = "README.md"
	}
	readmeDir := filepath.Dir(filepath.Join(repo.Root, filepath.FromSlash(readmeRel)))

	norm := strings.ReplaceAll(strings.ReplaceAll(readmeContent, "\r\n", "\n"), "\r", "\n")
	lines := strings.Split(norm, "\n")

	slugs := collectHeadingSlugs(lines)
	markerLines := collectMarkerLineMask(norm, len(lines))
	topDirs := collectTopDirs(repo)
	makeTargets, hasMakefile := collectMakeTargets(repo)
	nodeScripts, hasPackageJSON := collectNodeScripts(repo)
	removedEnvVars := detectRemovedEnvVars(repo.Root, opts.BeforeSHA)

	var findings []Finding
	seen := map[string]bool{}
	add := func(f Finding) {
		key := fmt.Sprintf("%d:%s:%s", f.Line, f.Kind, f.Ref)
		if seen[key] {
			return
		}
		seen[key] = true
		findings = append(findings, f)
	}

	inFence := false
	fenceChar := byte(0)
	fenceLen := 0
	fenceLang := ""

	for i, line := range lines {
		lineNum := i + 1
		trimmed := strings.TrimSpace(line)

		if fc, fl := fenceMarker(trimmed); fc != 0 {
			if !inFence {
				inFence, fenceChar, fenceLen = true, fc, fl
				fenceLang = strings.ToLower(strings.TrimSpace(trimmed[fl:]))
				if sp := strings.IndexAny(fenceLang, " \t"); sp >= 0 {
					fenceLang = fenceLang[:sp]
				}
			} else if fc == fenceChar && fl >= fenceLen && strings.Trim(trimmed, string(fc)) == "" {
				inFence, fenceChar, fenceLen = false, 0, 0
				fenceLang = ""
			}
			continue
		}

		// Skip marker-owned generated blocks.
		if i < len(markerLines) && markerLines[i] {
			continue
		}

		if inFence {
			// Still catch removed make/npm/pnpm/bun scripts inside shell blocks.
			if isShellLang(fenceLang) {
				if hasMakefile {
					if m := makeCmdRe.FindStringSubmatch(trimmed); m != nil {
						target := m[1]
						if !strings.HasPrefix(target, "-") && !makeTargets[target] {
							add(Finding{
								Line:    lineNum,
								Kind:    "removed-target",
								Ref:     "make " + target,
								Message: fmt.Sprintf("`make %s` is not defined in Makefile", target),
							})
						}
					}
				}
				if hasPackageJSON {
					if m := nodeRunCmdRe.FindStringSubmatch(trimmed); m != nil {
						script := m[1]
						if !nodeScripts[script] {
							add(Finding{
								Line:    lineNum,
								Kind:    "removed-script",
								Ref:     script,
								Message: fmt.Sprintf("script %q is not defined in package.json", script),
							})
						}
					}
				}
			}
			continue
		}

		// 1. Check local Markdown links & images.
		for _, m := range mdLinkRe.FindAllStringSubmatch(line, -1) {
			rawTarget := strings.TrimSpace(m[1])
			if shouldSkipLink(rawTarget) {
				continue
			}
			if strings.HasPrefix(rawTarget, "#") {
				anchor := strings.ToLower(strings.TrimPrefix(rawTarget, "#"))
				if anchor != "" && !slugs[anchor] {
					add(Finding{
						Line:    lineNum,
						Kind:    "broken-anchor",
						Ref:     rawTarget,
						Message: fmt.Sprintf("heading anchor %q does not exist in %s", rawTarget, readmeRel),
					})
				}
				continue
			}
			pathPart := stripFragmentAndQuery(rawTarget)
			if pathPart == "" || shouldSkipLink(pathPart) {
				continue
			}
			absTarget := filepath.Join(readmeDir, filepath.FromSlash(pathPart))
			if _, err := os.Stat(absTarget); err != nil {
				add(Finding{
					Line:    lineNum,
					Kind:    "broken-link",
					Ref:     rawTarget,
					Message: fmt.Sprintf("local target %q does not exist", pathPart),
				})
			}
		}

		// 2. Check inline code spans for stale paths and removed scripts/targets.
		for _, m := range inlineCodeRe.FindAllStringSubmatch(line, -1) {
			span := strings.TrimSpace(m[1])
			if span == "" {
				continue
			}
			if hasMakefile {
				if mm := makeCmdRe.FindStringSubmatch(span); mm != nil {
					target := mm[1]
					if !strings.HasPrefix(target, "-") && !makeTargets[target] {
						add(Finding{
							Line:    lineNum,
							Kind:    "removed-target",
							Ref:     "make " + target,
							Message: fmt.Sprintf("`make %s` is not defined in Makefile", target),
						})
					}
					continue
				}
			}
			if hasPackageJSON {
				if nm := nodeRunCmdRe.FindStringSubmatch(span); nm != nil {
					script := nm[1]
					if !nodeScripts[script] {
						add(Finding{
							Line:    lineNum,
							Kind:    "removed-script",
							Ref:     script,
							Message: fmt.Sprintf("script %q is not defined in package.json", script),
						})
					}
					continue
				}
			}
			if looksLikeRepoPath(span, topDirs) {
				clean := strings.TrimPrefix(span, "./")
				clean = strings.TrimSuffix(clean, "/")
				abs := filepath.Join(repo.Root, filepath.FromSlash(clean))
				if _, err := os.Stat(abs); err != nil {
					add(Finding{
						Line:    lineNum,
						Kind:    "stale-path",
						Ref:     span,
						Message: fmt.Sprintf("path %q does not exist in repository", span),
					})
				}
			}
		}

		// 3. Check for env vars removed in the current diff.
		for _, envName := range removedEnvVars {
			if containsWord(line, envName) {
				add(Finding{
					Line:    lineNum,
					Kind:    "removed-env",
					Ref:     envName,
					Message: fmt.Sprintf("env var %s was removed from .env.example but is still referenced here", envName),
				})
			}
		}
	}

	return findings
}

func looksLikeRepoPath(span string, topDirs map[string]bool) bool {
	if !strings.Contains(span, "/") {
		return false
	}
	if strings.ContainsAny(span, " \t*<>{}$@|:;") || strings.Contains(span, "->") || strings.Contains(span, "...") || strings.Contains(span, "://") {
		return false
	}
	if strings.HasPrefix(span, "/") || strings.HasPrefix(span, "~") || strings.HasPrefix(span, "-") {
		return false
	}
	lower := strings.ToLower(span)
	for _, p := range nonPathPrefixes {
		if strings.HasPrefix(lower, p) {
			return false
		}
	}
	clean := strings.TrimPrefix(span, "./")
	clean = strings.TrimSuffix(clean, "/")
	if clean == "" {
		return false
	}
	first := clean
	if idx := strings.IndexByte(clean, '/'); idx >= 0 {
		first = clean[:idx]
	}
	if buildOutputDirs[first] {
		return false
	}
	// Trigger if first segment is a real repo top-level dir OR it has a known file extension.
	if topDirs[first] {
		return true
	}
	ext := strings.ToLower(path.Ext(clean))
	return knownCodeExts[ext] && strings.HasPrefix(span, "./")
}

func shouldSkipLink(target string) bool {
	lower := strings.ToLower(target)
	if strings.HasPrefix(lower, "http://") || strings.HasPrefix(lower, "https://") ||
		strings.HasPrefix(lower, "mailto:") || strings.HasPrefix(lower, "tel:") ||
		strings.HasPrefix(lower, "data:") || strings.HasPrefix(lower, "javascript:") {
		return true
	}
	return strings.ContainsAny(target, "<>{}$*")
}

func stripFragmentAndQuery(s string) string {
	if idx := strings.IndexByte(s, '#'); idx >= 0 {
		s = s[:idx]
	}
	if idx := strings.IndexByte(s, '?'); idx >= 0 {
		s = s[:idx]
	}
	return s
}

func collectMarkerLineMask(norm string, totalLines int) []bool {
	mask := make([]bool, totalLines)
	blocks, err := markers.Parse(norm)
	if err != nil {
		return mask
	}
	for _, b := range blocks {
		for i := b.StartLine; i <= b.EndLine && i < totalLines; i++ {
			mask[i] = true
		}
	}
	return mask
}

func collectHeadingSlugs(lines []string) map[string]bool {
	slugs := map[string]bool{}
	counts := map[string]int{}
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if fc, fl := fenceMarker(trimmed); fc != 0 {
			if !inFence {
				inFence, fenceChar, fenceLen = true, fc, fl
			} else if fc == fenceChar && fl >= fenceLen && strings.Trim(trimmed, string(fc)) == "" {
				inFence, fenceChar, fenceLen = false, 0, 0
			}
			continue
		}
		if inFence {
			continue
		}
		m := headingRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		title := inlineLinkText.ReplaceAllString(strings.TrimSpace(m[2]), "$1")
		title = strings.TrimSpace(stripHTMLRe.ReplaceAllString(title, ""))
		s := strings.ToLower(title)
		s = strings.ReplaceAll(s, "`", "")
		s = slugKeepRe.ReplaceAllString(s, "")
		s = strings.ReplaceAll(s, " ", "-")
		s = strings.Trim(s, "-")
		if s == "" {
			continue
		}
		slug := s
		if n := counts[s]; n > 0 {
			slug = fmt.Sprintf("%s-%d", s, n)
		}
		counts[s]++
		slugs[slug] = true
	}
	return slugs
}

func collectTopDirs(repo *scan.Repo) map[string]bool {
	dirs := map[string]bool{}
	for _, f := range repo.Files {
		if f.IsDir && !strings.Contains(f.Path, "/") {
			dirs[f.Path] = true
		}
	}
	return dirs
}

func collectMakeTargets(repo *scan.Repo) (map[string]bool, bool) {
	raw, ok := repo.ReadFile("Makefile")
	if !ok {
		return nil, false
	}
	targets := map[string]bool{}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	for _, line := range strings.Split(raw, "\n") {
		if strings.HasPrefix(line, "\t") || strings.HasPrefix(strings.TrimSpace(line), "#") {
			continue
		}
		m := makeTargetLine.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		name := m[1]
		if !strings.HasPrefix(name, ".") {
			targets[name] = true
		}
	}
	return targets, true
}

func collectNodeScripts(repo *scan.Repo) (map[string]bool, bool) {
	raw, ok := repo.ReadFile("package.json")
	if !ok {
		return nil, false
	}
	var pkg struct {
		Scripts map[string]string `json:"scripts"`
	}
	if err := json.Unmarshal([]byte(raw), &pkg); err != nil {
		return nil, false
	}
	scripts := map[string]bool{}
	for k := range pkg.Scripts {
		scripts[k] = true
	}
	return scripts, true
}

func detectRemovedEnvVars(root, beforeSHA string) []string {
	if beforeSHA == "" || strings.HasPrefix(beforeSHA, "0000000") {
		return nil
	}
	for _, name := range []string{".env.example", ".env.sample", ".env.template"} {
		oldText, err := gitShow(root, beforeSHA+":"+name)
		if err != nil {
			continue
		}
		curBytes, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			// Entire example file removed.
			return parseEnvKeys(oldText)
		}
		oldKeys := parseEnvKeys(oldText)
		curSet := map[string]bool{}
		for _, k := range parseEnvKeys(string(curBytes)) {
			curSet[k] = true
		}
		var removed []string
		for _, k := range oldKeys {
			if !curSet[k] {
				removed = append(removed, k)
			}
		}
		return removed
	}
	return nil
}

func parseEnvKeys(text string) []string {
	var keys []string
	seen := map[string]bool{}
	text = strings.ReplaceAll(text, "\r\n", "\n")
	for _, raw := range strings.Split(text, "\n") {
		line := strings.TrimSpace(raw)
		if line == "" || strings.HasPrefix(line, "#") {
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			continue
		}
		k := strings.TrimSpace(line[:eq])
		if k != "" && !seen[k] {
			seen[k] = true
			keys = append(keys, k)
		}
	}
	return keys
}

func gitShow(root, spec string) (string, error) {
	cmd := exec.Command("git", "show", spec)
	cmd.Dir = root
	var stdout, stderr bytes.Buffer
	cmd.Stdout = &stdout
	cmd.Stderr = &stderr
	if err := cmd.Run(); err != nil {
		return "", err
	}
	return stdout.String(), nil
}

func isShellLang(lang string) bool {
	switch lang {
	case "", "sh", "bash", "shell", "zsh", "console":
		return true
	default:
		return false
	}
}

func fenceMarker(trimmed string) (byte, int) {
	if len(trimmed) < 3 {
		return 0, 0
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0
	}
	return ch, n
}

func containsWord(line, word string) bool {
	idx := 0
	for {
		pos := strings.Index(line[idx:], word)
		if pos < 0 {
			return false
		}
		start := idx + pos
		end := start + len(word)
		leftOK := start == 0 || !isIdentChar(line[start-1])
		rightOK := end == len(line) || !isIdentChar(line[end])
		if leftOK && rightOK {
			return true
		}
		idx = start + 1
	}
}

func isIdentChar(ch byte) bool {
	return (ch >= 'a' && ch <= 'z') || (ch >= 'A' && ch <= 'Z') || (ch >= '0' && ch <= '9') || ch == '_'
}
