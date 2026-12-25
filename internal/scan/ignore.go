package scan

import (
	"bufio"
	"os"
	"path"
	"path/filepath"
	"strings"
)

// DefaultIgnores lists noisy directories ignored even if absent from .gitignore.
var DefaultIgnores = []string{
	".git/",
	"node_modules/",
	"vendor/",
	"dist/",
	"build/",
	"target/",
	".venv/",
	"venv/",
	"__pycache__/",
	".next/",
	".nuxt/",
	".cache/",
	".pytest_cache/",
	".mypy_cache/",
	".ruff_cache/",
	"coverage/",
	".turbo/",
	".idea/",
	".vscode/",
	".DS_Store",
}

type ignoreRule struct {
	pattern  string
	negated  bool
	dirOnly  bool
	anchored bool
}

// Ignorer matches relative forward-slash paths against default, .gitignore,
// and user-configured ignore rules.
type Ignorer struct {
	rules []ignoreRule
}

// NewIgnorer builds an Ignorer from root/.gitignore plus extra patterns.
func NewIgnorer(root string, extra []string) *Ignorer {
	ig := &Ignorer{}
	for _, p := range DefaultIgnores {
		ig.addPattern(p)
	}
	if f, err := os.Open(filepath.Join(root, ".gitignore")); err == nil {
		defer f.Close()
		sc := bufio.NewScanner(f)
		for sc.Scan() {
			ig.addPattern(sc.Text())
		}
	}
	for _, p := range extra {
		ig.addPattern(p)
	}
	return ig
}

// NewIgnorerFromPatterns builds an Ignorer purely from explicit patterns (useful for tests).
func NewIgnorerFromPatterns(patterns ...string) *Ignorer {
	ig := &Ignorer{}
	for _, p := range patterns {
		ig.addPattern(p)
	}
	return ig
}

func (ig *Ignorer) addPattern(raw string) {
	line := strings.TrimSpace(raw)
	if line == "" || strings.HasPrefix(line, "#") {
		return
	}
	rule := ignoreRule{}
	if strings.HasPrefix(line, "!") {
		rule.negated = true
		line = strings.TrimSpace(line[1:])
	}
	if strings.HasPrefix(line, "/") {
		rule.anchored = true
		line = strings.TrimPrefix(line, "/")
	}
	if strings.HasSuffix(line, "/") {
		rule.dirOnly = true
		line = strings.TrimSuffix(line, "/")
	}
	line = filepath.ToSlash(line)
	if strings.Contains(line, "/") {
		rule.anchored = true
	}
	if line == "" {
		return
	}
	rule.pattern = line
	ig.rules = append(ig.rules, rule)
}

// Match returns true if relPath (slash-separated, relative to repo root) is ignored.
func (ig *Ignorer) Match(relPath string, isDir bool) bool {
	relPath = strings.TrimPrefix(filepath.ToSlash(relPath), "./")
	relPath = strings.Trim(relPath, "/")
	if relPath == "" {
		return false
	}
	base := path.Base(relPath)
	ignored := false
	for _, r := range ig.rules {
		if r.dirOnly && !isDir {
			// Check if any ancestor directory matches dirOnly rule.
			if matchAncestor(relPath, r) {
				ignored = !r.negated
			}
			continue
		}
		matched := false
		if r.anchored {
			matched = matchGlob(r.pattern, relPath)
		} else {
			matched = matchGlob(r.pattern, base) || matchGlob(r.pattern, relPath)
		}
		if matched {
			ignored = !r.negated
		}
	}
	return ignored
}

func matchAncestor(relPath string, r ignoreRule) bool {
	parts := strings.Split(relPath, "/")
	if len(parts) <= 1 {
		return false
	}
	cur := ""
	for _, p := range parts[:len(parts)-1] {
		if cur == "" {
			cur = p
		} else {
			cur += "/" + p
		}
		if r.anchored {
			if matchGlob(r.pattern, cur) {
				return true
			}
		} else if matchGlob(r.pattern, p) || matchGlob(r.pattern, cur) {
			return true
		}
	}
	return false
}

// matchGlob handles '*', '?', and '**' path wildcards.
func matchGlob(pattern, name string) bool {
	if !strings.Contains(pattern, "**") {
		ok, err := path.Match(pattern, name)
		return err == nil && ok
	}
	// Handle common ** forms cleanly.
	if strings.HasSuffix(pattern, "/**") {
		prefix := strings.TrimSuffix(pattern, "/**")
		return name == prefix || strings.HasPrefix(name, prefix+"/")
	}
	if strings.HasPrefix(pattern, "**/") {
		rest := strings.TrimPrefix(pattern, "**/")
		if matchGlob(rest, name) {
			return true
		}
		for i := 0; i < len(name); i++ {
			if name[i] == '/' && matchGlob(rest, name[i+1:]) {
				return true
			}
		}
		return false
	}
	parts := strings.SplitN(pattern, "**", 2)
	prefix := parts[0]
	suffix := parts[1]
	if !strings.HasPrefix(name, prefix) {
		return false
	}
	rem := strings.TrimPrefix(name, prefix)
	if suffix == "" {
		return true
	}
	suffix = strings.TrimPrefix(suffix, "/")
	if matchGlob(suffix, rem) {
		return true
	}
	for i := 0; i < len(rem); i++ {
		if rem[i] == '/' && matchGlob(suffix, rem[i+1:]) {
			return true
		}
	}
	return false
}
