// Package engine orchestrates repository scanning, plugin rendering, and idempotent README updates.
package engine

import (
	"fmt"
	"os"
	"path/filepath"
	"sort"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
	"github.com/Shashank0701-byte/readme-bot/internal/markers"
	"github.com/Shashank0701-byte/readme-bot/internal/plugins"
	"github.com/Shashank0701-byte/readme-bot/internal/scan"
)

// RunResult describes the outcome of rendering or checking a README file.
type RunResult struct {
	ReadmePath     string
	Existed        bool
	HasMarkers     bool
	Changed        bool
	ChangedSection []string
	OldContent     string
	NewContent     string
	Diff           string
	Repo           *scan.Repo
}

// Engine coordinates scanning, plugin rendering, and README updates.
type Engine struct {
	Registry *plugins.Registry
}

// New creates an Engine wired with all default deterministic plugins.
func New() *Engine {
	return &Engine{Registry: plugins.DefaultRegistry()}
}

// Evaluate scans root and computes the updated README without writing to disk.
func (e *Engine) Evaluate(root string, cfg config.Config, createIfMissing, createMarkers bool) (*RunResult, error) {
	repo, err := scan.Scan(root, cfg)
	if err != nil {
		return nil, fmt.Errorf("scan repo: %w", err)
	}
	readmePath := filepath.Join(repo.Root, filepath.FromSlash(cfg.Readme))
	res := &RunResult{
		ReadmePath: readmePath,
		Repo:       repo,
	}

	rawBytes, err := os.ReadFile(readmePath)
	if err != nil {
		if !os.IsNotExist(err) {
			return nil, fmt.Errorf("read %s: %w", cfg.Readme, err)
		}
		if !createIfMissing {
			return res, nil
		}
		// Ensure the newly scaffolded README appears in the generated tree so
		// running `readme-bot check` right after `readme-bot init` passes cleanly.
		readmeRel := filepath.ToSlash(cfg.Readme)
		if !repo.FileSet[readmeRel] {
			repo.FileSet[readmeRel] = true
			repo.Files = append(repo.Files, scan.FileInfo{Path: readmeRel})
			sort.Slice(repo.Files, func(i, j int) bool {
				return repo.Files[i].Path < repo.Files[j].Path
			})
		}
		scaffold := e.ScaffoldReadme(repo, cfg)
		updated, changed, err := e.renderMarkers(scaffold, repo, cfg)
		if err != nil {
			return nil, err
		}
		res.HasMarkers = true
		res.NewContent = updated
		res.Changed = true
		res.ChangedSection = changed
		res.Diff = markers.UnifiedDiff(cfg.Readme, "", updated)
		return res, nil
	}

	res.Existed = true
	res.OldContent = string(rawBytes)
	blocks, err := markers.Parse(res.OldContent)
	if err != nil {
		return nil, fmt.Errorf("parse markers in %s: %w", cfg.Readme, err)
	}

	working := res.OldContent
	if len(blocks) == 0 {
		if !createMarkers {
			res.NewContent = res.OldContent
			return res, nil
		}
		working = AppendStarterMarkers(working, e.ApplicableSections(repo, cfg))
		res.HasMarkers = true
	} else {
		res.HasMarkers = true
	}

	updated, changed, err := e.renderMarkers(working, repo, cfg)
	if err != nil {
		return nil, err
	}
	res.NewContent = updated
	res.Changed = updated != res.OldContent
	res.ChangedSection = changed
	if res.Changed {
		res.Diff = markers.UnifiedDiff(cfg.Readme, res.OldContent, updated)
	}
	return res, nil
}

// Write persists res.NewContent to disk when res.Changed is true.
func (e *Engine) Write(res *RunResult) error {
	if !res.Changed {
		return nil
	}
	if err := os.MkdirAll(filepath.Dir(res.ReadmePath), 0o755); err != nil {
		return err
	}
	return os.WriteFile(res.ReadmePath, []byte(res.NewContent), 0o644)
}

// ApplicableSections filters cfg.Sections to sections that produce meaningful
// content for the given repo (always keeping toc and structure).
func (e *Engine) ApplicableSections(repo *scan.Repo, cfg config.Config) []string {
	var out []string
	for _, sec := range cfg.Sections {
		if sec == "toc" {
			out = append(out, sec)
			continue
		}
		content, ok, err := e.Registry.Render(sec, plugins.Context{
			Repo:   repo,
			Config: cfg,
			Readme: "",
		})
		if err != nil || !ok {
			continue
		}
		if sec == "structure" || strings.TrimSpace(content) != "" {
			out = append(out, sec)
		}
	}
	return out
}

// ScaffoldReadme generates a clean starter README with markers for a repo that
// does not yet have one.
func (e *Engine) ScaffoldReadme(repo *scan.Repo, cfg config.Config) string {
	sections := e.ApplicableSections(repo, cfg)
	var b strings.Builder
	fmt.Fprintf(&b, "# %s\n\n", repo.Name)
	if hasSection(sections, "badges") {
		b.WriteString(markers.Wrap("badges", "") + "\n\n")
	}
	b.WriteString("_Add a short description of what this project does and why it exists._\n")
	b.WriteString(formatSectionBlocks(sections, true))
	return b.String()
}

// AppendStarterMarkers appends marker sections to the end of an existing README
// without altering any human-written content above.
func AppendStarterMarkers(existing string, sections []string) string {
	var b strings.Builder
	b.WriteString(strings.TrimRight(existing, "\r\n"))
	b.WriteString("\n")
	b.WriteString(formatSectionBlocks(sections, false))
	return b.String()
}

func formatSectionBlocks(sections []string, skipBadges bool) string {
	titles := map[string]string{
		"toc":            "Table of Contents",
		"stack":          "Tech Stack",
		"modules":        "Modules",
		"packages":       "Modules",
		"routes":         "API Routes",
		"endpoints":      "API Routes",
		"api":            "API Routes",
		"cli":            "CLI Reference",
		"flags":          "CLI Reference",
		"usage":          "CLI Reference",
		"structure":      "Project Structure",
		"tree":           "Project Structure",
		"languages":      "Languages",
		"scripts":        "Commands & Scripts",
		"commands":       "Commands & Scripts",
		"node":           "Node.js",
		"python":         "Python",
		"go":             "Go",
		"rust":           "Rust",
		"docker":         "Docker",
		"env":            "Environment Variables",
		"makefile":       "Makefile Targets",
		"changelog":      "Recent Changes",
		"recent_changes": "Recent Changes",
	}
	var b strings.Builder
	for _, sec := range sections {
		if sec == "badges" && skipBadges {
			continue
		}
		if sec == "badges" {
			b.WriteString("\n" + markers.Wrap("badges", "") + "\n")
			continue
		}
		title, ok := titles[strings.ToLower(sec)]
		if !ok {
			title = sec
		}
		fmt.Fprintf(&b, "\n## %s\n\n%s\n", title, markers.Wrap(sec, ""))
	}
	return b.String()
}

func (e *Engine) renderMarkers(content string, repo *scan.Repo, cfg config.Config) (string, []string, error) {
	// First pass renders all non-ToC sections; second pass renders ToC against
	// the updated headings so newly generated changelog subheadings are reflected
	// accurately and deterministically.
	updated, changed, err := markers.Replace(content, func(blk markers.Block) (string, bool, error) {
		if blk.Name == "toc" {
			return "", false, nil
		}
		return e.Registry.Render(blk.Name, plugins.Context{
			Repo:   repo,
			Config: cfg,
			Readme: content,
			Attrs:  blk.Attrs,
		})
	})
	if err != nil {
		return content, nil, err
	}
	updated2, changedToc, err := markers.Replace(updated, func(blk markers.Block) (string, bool, error) {
		if blk.Name != "toc" {
			return "", false, nil
		}
		return e.Registry.Render(blk.Name, plugins.Context{
			Repo:   repo,
			Config: cfg,
			Readme: updated,
			Attrs:  blk.Attrs,
		})
	})
	if err != nil {
		return content, nil, err
	}
	return updated2, append(changed, changedToc...), nil
}

func hasSection(sections []string, target string) bool {
	for _, s := range sections {
		if strings.EqualFold(s, target) {
			return true
		}
	}
	return false
}
