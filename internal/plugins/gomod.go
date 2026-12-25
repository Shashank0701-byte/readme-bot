package plugins

import (
	"fmt"
	"path"
	"sort"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/scan"
)

type goModPlugin struct{}

func (goModPlugin) Name() string { return "go" }

type goModInfo struct {
	Module    string
	GoVersion string
	Binaries  []string
}

func (goModPlugin) Render(ctx Context) (string, bool, error) {
	info := parseGoMod(ctx.Repo)
	if info == nil {
		return "", false, nil
	}
	var b strings.Builder
	var meta []string
	if info.Module != "" {
		meta = append(meta, fmt.Sprintf("Module: `%s`", info.Module))
	}
	if info.GoVersion != "" {
		meta = append(meta, fmt.Sprintf("Go: `%s`", info.GoVersion))
	}
	if len(meta) > 0 {
		b.WriteString(strings.Join(meta, " Â· ") + "\n")
	}
	if len(info.Binaries) > 0 {
		b.WriteString("\n**Binaries (`cmd/`):**\n")
		for _, bin := range info.Binaries {
			fmt.Fprintf(&b, "- `%s` (`./cmd/%s`)\n", bin, bin)
		}
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}

func parseGoMod(repo *scan.Repo) *goModInfo {
	raw, ok := repo.ReadFile("go.mod")
	if !ok {
		return nil
	}
	info := &goModInfo{}
	raw = strings.ReplaceAll(raw, "\r\n", "\n")
	for _, line := range strings.Split(raw, "\n") {
		trimmed := strings.TrimSpace(line)
		if strings.HasPrefix(trimmed, "module ") {
			info.Module = strings.TrimSpace(strings.TrimPrefix(trimmed, "module "))
		} else if strings.HasPrefix(trimmed, "go ") {
			info.GoVersion = strings.TrimSpace(strings.TrimPrefix(trimmed, "go "))
		}
	}

	seen := map[string]bool{}
	for _, f := range repo.Files {
		if f.IsDir || !strings.HasPrefix(f.Path, "cmd/") {
			continue
		}
		parts := strings.Split(f.Path, "/")
		if len(parts) == 3 && path.Base(f.Path) == "main.go" && !seen[parts[1]] {
			seen[parts[1]] = true
			info.Binaries = append(info.Binaries, parts[1])
		}
	}
	sort.Strings(info.Binaries)
	return info
}
