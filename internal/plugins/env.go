package plugins

import (
	"fmt"
	"strings"
)

type envPlugin struct{}

func (envPlugin) Name() string { return "env" }

type envVar struct {
	Name        string
	Default     string
	Description string
}

func (envPlugin) Render(ctx Context) (string, bool, error) {
	candidates := []string{".env.example", ".env.sample", ".env.template"}
	var content, source string
	for _, c := range candidates {
		if text, ok := ctx.Repo.ReadFile(c); ok {
			content = text
			source = c
			break
		}
	}
	if source == "" {
		return "", false, nil
	}
	vars := parseEnvExample(content)
	if len(vars) == 0 {
		return "", false, nil
	}

	var b strings.Builder
	fmt.Fprintf(&b, "From `%s`:\n\n", source)
	b.WriteString("| Variable | Default / Example | Description |\n")
	b.WriteString("| :--- | :--- | :--- |\n")
	for _, v := range vars {
		def := "_required_"
		if v.Default != "" {
			def = fmt.Sprintf("`%s`", escapeTableCell(v.Default))
		}
		desc := escapeTableCell(v.Description)
		if desc == "" {
			desc = "—"
		}
		fmt.Fprintf(&b, "| `%s` | %s | %s |\n", v.Name, def, desc)
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}

func parseEnvExample(content string) []envVar {
	content = strings.ReplaceAll(content, "\r\n", "\n")
	lines := strings.Split(content, "\n")
	var vars []envVar
	var pendingComment []string

	for _, raw := range lines {
		line := strings.TrimSpace(raw)
		if line == "" {
			pendingComment = nil
			continue
		}
		if strings.HasPrefix(line, "#") {
			c := strings.TrimSpace(strings.TrimPrefix(line, "#"))
			if c != "" {
				pendingComment = append(pendingComment, c)
			}
			continue
		}
		line = strings.TrimPrefix(line, "export ")
		eq := strings.IndexByte(line, '=')
		if eq <= 0 {
			pendingComment = nil
			continue
		}
		name := strings.TrimSpace(line[:eq])
		valPart := strings.TrimSpace(line[eq+1:])
		inlineDesc := ""
		if strings.HasPrefix(valPart, "#") {
			inlineDesc = strings.TrimSpace(valPart[1:])
			valPart = ""
		} else if idx := indexInlineEnvComment(valPart); idx >= 0 {
			inlineDesc = strings.TrimSpace(valPart[idx+1:])
			valPart = strings.TrimSpace(valPart[:idx])
		}
		valPart = strings.Trim(valPart, `"'`)

		desc := strings.Join(pendingComment, " ")
		if inlineDesc != "" {
			if desc != "" {
				desc += " " + inlineDesc
			} else {
				desc = inlineDesc
			}
		}
		vars = append(vars, envVar{
			Name:        name,
			Default:     valPart,
			Description: desc,
		})
		pendingComment = nil
	}
	return vars
}

func indexInlineEnvComment(s string) int {
	inSingle := false
	inDouble := false
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case '\'':
			if !inDouble {
				inSingle = !inSingle
			}
		case '"':
			if !inSingle {
				inDouble = !inDouble
			}
		case '#':
			if !inSingle && !inDouble && i > 0 && (s[i-1] == ' ' || s[i-1] == '\t') {
				return i
			}
		}
	}
	return -1
}
