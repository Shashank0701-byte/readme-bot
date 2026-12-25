package plugins

import (
	"encoding/json"
	"fmt"
	"sort"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/scan"
)

type nodePlugin struct{}

func (nodePlugin) Name() string { return "node" }

type nodeInfo struct {
	Name           string
	Version        string
	Description    string
	PackageManager string
	NodeEngine     string
	Scripts        map[string]string
	Bins           []string
	Workspaces     bool
}

type pkgJSON struct {
	Name        string            `json:"name"`
	Version     string            `json:"version"`
	Description string            `json:"description"`
	Scripts     map[string]string `json:"scripts"`
	Engines     map[string]string `json:"engines"`
	Bin         any               `json:"bin"`
	Workspaces  any               `json:"workspaces"`
}

func (nodePlugin) Render(ctx Context) (string, bool, error) {
	info := parseNode(ctx.Repo)
	if info == nil {
		return "", false, nil
	}
	var b strings.Builder
	var meta []string
	if info.PackageManager != "" {
		meta = append(meta, fmt.Sprintf("Package manager: `%s`", info.PackageManager))
	}
	if info.NodeEngine != "" {
		meta = append(meta, fmt.Sprintf("Node: `%s`", info.NodeEngine))
	}
	if info.Workspaces {
		meta = append(meta, "Monorepo workspaces enabled")
	}
	if len(meta) > 0 {
		b.WriteString(strings.Join(meta, " Â· ") + "\n\n")
	}
	if len(info.Scripts) > 0 {
		b.WriteString("| Script | Command |\n")
		b.WriteString("| :--- | :--- |\n")
		keys := sortedMapKeys(info.Scripts)
		for _, k := range keys {
			fmt.Fprintf(&b, "| `%s` | `%s` |\n", k, escapeTableCell(info.Scripts[k]))
		}
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}

func parseNode(repo *scan.Repo) *nodeInfo {
	raw, ok := repo.ReadFile("package.json")
	if !ok {
		return nil
	}
	var pkg pkgJSON
	if err := json.Unmarshal([]byte(raw), &pkg); err != nil {
		return nil
	}
	info := &nodeInfo{
		Name:           pkg.Name,
		Version:        pkg.Version,
		Description:    pkg.Description,
		PackageManager: detectNodePM(repo),
		NodeEngine:     pkg.Engines["node"],
		Scripts:        pkg.Scripts,
		Workspaces:     pkg.Workspaces != nil,
	}
	switch v := pkg.Bin.(type) {
	case string:
		if pkg.Name != "" {
			info.Bins = []string{pkg.Name}
		}
	case map[string]any:
		for k := range v {
			info.Bins = append(info.Bins, k)
		}
		sort.Strings(info.Bins)
	}
	return info
}

func detectNodePM(repo *scan.Repo) string {
	switch {
	case repo.HasFile("bun.lockb") || repo.HasFile("bun.lock"):
		return "bun"
	case repo.HasFile("pnpm-lock.yaml"):
		return "pnpm"
	case repo.HasFile("yarn.lock"):
		return "yarn"
	case repo.HasFile("package-lock.json"):
		return "npm"
	default:
		return "npm"
	}
}

func sortedMapKeys(m map[string]string) []string {
	keys := make([]string, 0, len(m))
	for k := range m {
		keys = append(keys, k)
	}
	sort.Strings(keys)
	return keys
}
