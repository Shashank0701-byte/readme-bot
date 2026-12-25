package plugins

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/scan"
	"github.com/Shashank0701-byte/readme-bot/internal/toml"
)

type pythonPlugin struct{}

func (pythonPlugin) Name() string { return "python" }

type pythonInfo struct {
	Name           string
	Version        string
	RequiresPython string
	Manager        string
	Scripts        map[string]string
}

func (pythonPlugin) Render(ctx Context) (string, bool, error) {
	info := parsePython(ctx.Repo)
	if info == nil {
		return "", false, nil
	}
	var b strings.Builder
	var meta []string
	if info.Manager != "" {
		meta = append(meta, fmt.Sprintf("Tooling: `%s`", info.Manager))
	}
	if info.RequiresPython != "" {
		meta = append(meta, fmt.Sprintf("Python: `%s`", info.RequiresPython))
	}
	if len(meta) > 0 {
		b.WriteString(strings.Join(meta, " Â· ") + "\n\n")
	}
	if len(info.Scripts) > 0 {
		b.WriteString("| Entry Point | Target |\n")
		b.WriteString("| :--- | :--- |\n")
		for _, k := range sortedMapKeys(info.Scripts) {
			fmt.Fprintf(&b, "| `%s` | `%s` |\n", k, escapeTableCell(info.Scripts[k]))
		}
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}

func parsePython(repo *scan.Repo) *pythonInfo {
	hasPyproject := repo.HasFile("pyproject.toml")
	hasReq := repo.HasFile("requirements.txt")
	hasSetup := repo.HasFile("setup.py") || repo.HasFile("setup.cfg")
	if !hasPyproject && !hasReq && !hasSetup {
		return nil
	}

	info := &pythonInfo{
		Manager: detectPythonManager(repo),
		Scripts: map[string]string{},
	}

	if hasPyproject {
		if raw, ok := repo.ReadFile("pyproject.toml"); ok {
			doc := toml.Parse(raw)
			info.Name = doc.String("project", "name")
			info.Version = doc.String("project", "version")
			info.RequiresPython = doc.String("project", "requires-python")
			if info.Name == "" {
				info.Name = doc.String("tool.poetry", "name")
			}
			if info.Version == "" {
				info.Version = doc.String("tool.poetry", "version")
			}
			if scripts := doc.Table("project.scripts"); scripts != nil {
				for k, v := range scripts {
					if s, ok := v.(string); ok {
						info.Scripts[k] = s
					}
				}
			}
			if scripts := doc.Table("tool.poetry.scripts"); scripts != nil {
				for k, v := range scripts {
					if s, ok := v.(string); ok {
						info.Scripts[k] = s
					}
				}
			}
			if info.RequiresPython == "" {
				if deps := doc.Table("tool.poetry.dependencies"); deps != nil {
					if py, ok := deps["python"].(string); ok {
						info.RequiresPython = py
					}
				}
			}
		}
	}
	if len(info.Scripts) == 0 {
		info.Scripts = nil
	} else {
		// Deterministic key order checked during render.
		_ = sort.StringsAreSorted
	}
	return info
}

func detectPythonManager(repo *scan.Repo) string {
	switch {
	case repo.HasFile("uv.lock"):
		return "uv"
	case repo.HasFile("poetry.lock"):
		return "poetry"
	case repo.HasFile("Pipfile.lock") || repo.HasFile("Pipfile"):
		return "pipenv"
	case repo.HasFile("pyproject.toml"):
		return "pip / pyproject"
	default:
		return "pip"
	}
}
