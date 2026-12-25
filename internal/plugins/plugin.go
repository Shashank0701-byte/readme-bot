// Package plugins provides deterministic, zero-LLM extractors and Markdown section renderers.
package plugins

import (
	"fmt"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
	"github.com/Shashank0701-byte/readme-bot/internal/scan"
)

// Context passes repo snapshot, config, existing README content, and optional
// inline marker attributes into a plugin renderer.
type Context struct {
	Repo   *scan.Repo
	Config config.Config
	Readme string
	Attrs  map[string]string
}

// Plugin renders a single deterministic README section.
type Plugin interface {
	Name() string
	Render(ctx Context) (content string, applicable bool, err error)
}

var aliases = map[string]string{
	"tree":           "structure",
	"recent_changes": "changelog",
	"changes":        "changelog",
	"langs":          "languages",
	"commands":       "scripts",
	"envs":           "env",
	"make":           "makefile",
	"packages":       "modules",
	"pkgs":           "modules",
	"endpoints":      "routes",
	"api":            "routes",
	"flags":          "cli",
	"usage":          "cli",
}

// Registry maps canonical section names to their plugins.
type Registry struct {
	plugins map[string]Plugin
}

// DefaultRegistry registers every built-in deterministic plugin.
func DefaultRegistry() *Registry {
	r := &Registry{plugins: map[string]Plugin{}}
	all := []Plugin{
		badgesPlugin{},
		tocPlugin{},
		treePlugin{},
		languagesPlugin{},
		stackPlugin{},
		modulesPlugin{},
		routesPlugin{},
		cliPlugin{},
		scriptsPlugin{},
		nodePlugin{},
		pythonPlugin{},
		goModPlugin{},
		rustPlugin{},
		dockerPlugin{},
		envPlugin{},
		makefilePlugin{},
		changelogPlugin{},
	}
	for _, p := range all {
		r.plugins[p.Name()] = p
	}
	return r
}

// Resolve finds a plugin by name or alias.
func (r *Registry) Resolve(name string) (Plugin, bool) {
	key := strings.ToLower(strings.TrimSpace(name))
	if canon, ok := aliases[key]; ok {
		key = canon
	}
	p, ok := r.plugins[key]
	return p, ok
}

// Render renders a named section. Unknown section names return (ok=false, err=nil)
// so custom user markers are left untouched cleanly.
func (r *Registry) Render(name string, ctx Context) (string, bool, error) {
	p, ok := r.Resolve(name)
	if !ok {
		return "", false, nil
	}
	return p.Render(ctx)
}

// escapeTableCell keeps Markdown tables valid when values contain pipes or newlines.
func escapeTableCell(s string) string {
	s = strings.ReplaceAll(s, "\r\n", " ")
	s = strings.ReplaceAll(s, "\n", " ")
	s = strings.ReplaceAll(s, "|", `\|`)
	return strings.TrimSpace(s)
}

func formatBytes(b int64) string {
	switch {
	case b >= 1<<20:
		return fmt.Sprintf("%.1f MB", float64(b)/(1<<20))
	case b >= 1<<10:
		return fmt.Sprintf("%.1f KB", float64(b)/(1<<10))
	default:
		return fmt.Sprintf("%d B", b)
	}
}
