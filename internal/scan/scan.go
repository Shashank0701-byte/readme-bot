// Package scan walks repositories respecting .gitignore and collects language, license, workflow, and git metadata.
package scan

import (
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
)

// FileInfo describes a single non-ignored file or directory in the repo.
type FileInfo struct {
	Path  string // forward-slash relative path
	Size  int64
	IsDir bool
}

// LangStat holds aggregated metrics for a programming language.
type LangStat struct {
	Name    string
	Bytes   int64
	Files   int
	Percent float64
}

// WorkflowInfo describes a GitHub Actions workflow file.
type WorkflowInfo struct {
	File string
	Name string
}

// Repo is the complete deterministic snapshot used by all plugins.
type Repo struct {
	Root      string
	Name      string
	Files     []FileInfo
	FileSet   map[string]bool
	Languages []LangStat
	License   string
	Workflows []WorkflowInfo
	Git       GitInfo
}

var extToLang = map[string]string{
	".go":     "Go",
	".ts":     "TypeScript",
	".tsx":    "TypeScript",
	".mts":    "TypeScript",
	".cts":    "TypeScript",
	".js":     "JavaScript",
	".jsx":    "JavaScript",
	".mjs":    "JavaScript",
	".cjs":    "JavaScript",
	".py":     "Python",
	".pyi":    "Python",
	".rs":     "Rust",
	".java":   "Java",
	".kt":     "Kotlin",
	".kts":    "Kotlin",
	".rb":     "Ruby",
	".php":    "PHP",
	".c":      "C",
	".h":      "C",
	".cpp":    "C++",
	".cc":     "C++",
	".hpp":    "C++",
	".cs":     "C#",
	".swift":  "Swift",
	".scala":  "Scala",
	".sh":     "Shell",
	".bash":   "Shell",
	".zsh":    "Shell",
	".ps1":    "PowerShell",
	".sql":    "SQL",
	".html":   "HTML",
	".css":    "CSS",
	".scss":   "SCSS",
	".sass":   "Sass",
	".vue":    "Vue",
	".svelte": "Svelte",
	".dart":   "Dart",
	".zig":    "Zig",
	".lua":    "Lua",
	".ex":     "Elixir",
	".exs":    "Elixir",
	".tf":     "Terraform",
	".hcl":    "HCL",
	".proto":  "Protobuf",
	".gql":    "GraphQL",
	".graphql": "GraphQL",
}

var baseToLang = map[string]string{
	"Dockerfile": "Dockerfile",
	"Makefile":   "Makefile",
	"Justfile":   "Just",
}

// Scan walks root respecting .gitignore and cfg.Ignore and collects all
// deterministic repo signals.
func Scan(root string, cfg config.Config) (*Repo, error) {
	absRoot, err := filepath.Abs(root)
	if err != nil {
		return nil, err
	}
	ignorer := NewIgnorer(absRoot, cfg.Ignore)
	repo := &Repo{
		Root:    absRoot,
		Name:    filepath.Base(absRoot),
		FileSet: map[string]bool{},
	}

	langBytes := map[string]int64{}
	langFiles := map[string]int{}
	var totalBytes int64

	err = filepath.WalkDir(absRoot, func(p string, d fs.DirEntry, walkErr error) error {
		if walkErr != nil {
			return nil
		}
		if p == absRoot {
			return nil
		}
		rel, err := filepath.Rel(absRoot, p)
		if err != nil {
			return nil
		}
		rel = filepath.ToSlash(rel)
		if ignorer.Match(rel, d.IsDir()) {
			if d.IsDir() {
				return filepath.SkipDir
			}
			return nil
		}

		var size int64
		if !d.IsDir() {
			if info, err := d.Info(); err == nil {
				size = info.Size()
			}
		}
		repo.Files = append(repo.Files, FileInfo{
			Path:  rel,
			Size:  size,
			IsDir: d.IsDir(),
		})
		if !d.IsDir() {
			repo.FileSet[rel] = true
			if lang := detectLanguage(rel); lang != "" && size > 0 {
				langBytes[lang] += size
				langFiles[lang]++
				totalBytes += size
			}
		}
		return nil
	})
	if err != nil {
		return nil, err
	}

	sort.Slice(repo.Files, func(i, j int) bool {
		return repo.Files[i].Path < repo.Files[j].Path
	})

	if totalBytes > 0 {
		for name, bytes := range langBytes {
			repo.Languages = append(repo.Languages, LangStat{
				Name:    name,
				Bytes:   bytes,
				Files:   langFiles[name],
				Percent: (float64(bytes) / float64(totalBytes)) * 100,
			})
		}
		sort.Slice(repo.Languages, func(i, j int) bool {
			if repo.Languages[i].Bytes == repo.Languages[j].Bytes {
				return repo.Languages[i].Name < repo.Languages[j].Name
			}
			return repo.Languages[i].Bytes > repo.Languages[j].Bytes
		})
	}

	repo.License = detectLicense(absRoot)
	repo.Workflows = detectWorkflows(absRoot, repo.Files)
	repo.Git = InspectGit(absRoot, cfg.Changelog.MaxCommits, cfg.Changelog.SinceTag)
	if repo.Git.RepoSlug != "" {
		if parts := strings.Split(repo.Git.RepoSlug, "/"); len(parts) == 2 {
			repo.Name = parts[1]
		}
	}
	return repo, nil
}

// ReadFile reads a file relative to repo root.
func (r *Repo) ReadFile(rel string) (string, bool) {
	data, err := os.ReadFile(filepath.Join(r.Root, filepath.FromSlash(rel)))
	if err != nil {
		return "", false
	}
	return string(data), true
}

// HasFile returns true if the exact relative path exists in the scanned repo.
func (r *Repo) HasFile(rel string) bool {
	return r.FileSet[filepath.ToSlash(rel)]
}

func detectLanguage(rel string) string {
	base := path.Base(rel)
	if strings.HasSuffix(base, ".min.js") || strings.HasSuffix(base, ".min.css") ||
		strings.HasSuffix(base, ".d.ts") || strings.HasSuffix(base, ".pb.go") {
		return ""
	}
	if lang, ok := baseToLang[base]; ok {
		return lang
	}
	if strings.HasPrefix(base, "Dockerfile.") {
		return "Dockerfile"
	}
	ext := strings.ToLower(path.Ext(base))
	return extToLang[ext]
}

func detectLicense(root string) string {
	candidates := []string{"LICENSE", "LICENSE.md", "LICENSE.txt", "COPYING"}
	for _, name := range candidates {
		data, err := os.ReadFile(filepath.Join(root, name))
		if err != nil {
			continue
		}
		text := strings.ToLower(string(data))
		switch {
		case strings.Contains(text, "mit license") || strings.Contains(text, "permission is hereby granted, free of charge"):
			return "MIT"
		case strings.Contains(text, "apache license") && strings.Contains(text, "version 2.0"):
			return "Apache-2.0"
		case strings.Contains(text, "gnu general public license") && strings.Contains(text, "version 3"):
			return "GPL-3.0"
		case strings.Contains(text, "gnu general public license") && strings.Contains(text, "version 2"):
			return "GPL-2.0"
		case strings.Contains(text, "mozilla public license") && strings.Contains(text, "2.0"):
			return "MPL-2.0"
		case strings.Contains(text, "isc license"):
			return "ISC"
		case strings.Contains(text, "bsd 3-clause") || strings.Contains(text, "neither the name of"):
			return "BSD-3-Clause"
		case strings.Contains(text, "bsd 2-clause"):
			return "BSD-2-Clause"
		case strings.Contains(text, "unlicense"):
			return "Unlicense"
		default:
			return "Custom"
		}
	}
	return ""
}

func detectWorkflows(root string, files []FileInfo) []WorkflowInfo {
	var out []WorkflowInfo
	for _, f := range files {
		if f.IsDir || !strings.HasPrefix(f.Path, ".github/workflows/") {
			continue
		}
		ext := strings.ToLower(path.Ext(f.Path))
		if ext != ".yml" && ext != ".yaml" {
			continue
		}
		wfFile := path.Base(f.Path)
		name := strings.TrimSuffix(wfFile, ext)
		if data, err := os.ReadFile(filepath.Join(root, filepath.FromSlash(f.Path))); err == nil {
			if m, err := config.ParseYAMLMap(string(data)); err == nil {
				if n, ok := m["name"].(string); ok && strings.TrimSpace(n) != "" {
					name = strings.TrimSpace(n)
				}
			}
		}
		out = append(out, WorkflowInfo{File: wfFile, Name: name})
	}
	return out
}
