package plugins

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/scan"
	"github.com/Shashank0701-byte/readme-bot/internal/toml"
)

type rustPlugin struct{}

func (rustPlugin) Name() string { return "rust" }

type rustInfo struct {
	Name             string
	Version          string
	Edition          string
	WorkspaceMembers []string
	Features         []string
	Binaries         []string
}

func (rustPlugin) Render(ctx Context) (string, bool, error) {
	info := parseRust(ctx.Repo)
	if info == nil {
		return "", false, nil
	}
	var b strings.Builder
	var meta []string
	if info.Name != "" {
		meta = append(meta, fmt.Sprintf("Crate: `%s`", info.Name))
	}
	if info.Version != "" {
		meta = append(meta, fmt.Sprintf("Version: `%s`", info.Version))
	}
	if info.Edition != "" {
		meta = append(meta, fmt.Sprintf("Edition: `%s`", info.Edition))
	}
	if len(meta) > 0 {
		b.WriteString(strings.Join(meta, " Â· ") + "\n")
	}
	if len(info.WorkspaceMembers) > 0 {
		b.WriteString("\n**Workspace members:**\n")
		for _, m := range info.WorkspaceMembers {
			fmt.Fprintf(&b, "- `%s`\n", m)
		}
	}
	if len(info.Binaries) > 0 {
		b.WriteString("\n**Binaries:**\n")
		for _, bin := range info.Binaries {
			fmt.Fprintf(&b, "- `%s`\n", bin)
		}
	}
	if len(info.Features) > 0 {
		b.WriteString("\n**Features:** `" + strings.Join(info.Features, "`, `") + "`\n")
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}

func parseRust(repo *scan.Repo) *rustInfo {
	raw, ok := repo.ReadFile("Cargo.toml")
	if !ok {
		return nil
	}
	doc := toml.Parse(raw)
	info := &rustInfo{
		Name:             doc.String("package", "name"),
		Version:          doc.String("package", "version"),
		Edition:          doc.String("package", "edition"),
		WorkspaceMembers: doc.StringSlice("workspace", "members"),
	}
	if feats := doc.Table("features"); feats != nil {
		for k := range feats {
			if k != "default" {
				info.Features = append(info.Features, k)
			}
		}
		sort.Strings(info.Features)
	}
	for _, bin := range doc.Arrays["bin"] {
		if n, ok := bin["name"].(string); ok && n != "" {
			info.Binaries = append(info.Binaries, n)
		}
	}
	sort.Strings(info.Binaries)
	return info
}
