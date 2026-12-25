package plugins

import (
	"fmt"
	"math"
	"strings"
)

type languagesPlugin struct{}

func (languagesPlugin) Name() string { return "languages" }

func (languagesPlugin) Render(ctx Context) (string, bool, error) {
	if len(ctx.Repo.Languages) == 0 {
		return "", false, nil
	}
	langs := ctx.Repo.Languages
	if len(langs) > 10 {
		langs = langs[:10]
	}
	var b strings.Builder
	b.WriteString("| Language | Files | Size | Share |\n")
	b.WriteString("| :--- | ---: | ---: | :--- |\n")
	for _, l := range langs {
		filled := int(math.Round(l.Percent / 10))
		if l.Percent > 0 && filled == 0 {
			filled = 1
		}
		if filled > 10 {
			filled = 10
		}
		bar := strings.Repeat("█", filled) + strings.Repeat("░", 10-filled)
		fmt.Fprintf(&b, "| %s | %d | %s | `%s` %.1f%% |\n",
			l.Name, l.Files, formatBytes(l.Bytes), bar, l.Percent)
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}
