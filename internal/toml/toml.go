// Package toml implements a focused TOML parser for pyproject.toml and Cargo.toml manifests.
package toml

import (
	"strings"
)

// Document holds parsed TOML tables keyed by dotted section path.
// The root table is stored under key "".
type Document struct {
	Tables map[string]map[string]any
	Arrays map[string][]map[string]any
}

// Parse parses a practical subset of TOML sufficient for pyproject.toml and Cargo.toml:
// tables ([section]), arrays of tables ([[section]]), quoted/literal/basic strings,
// multiline arrays, inline tables, booleans, and comments.
func Parse(input string) *Document {
	doc := &Document{
		Tables: map[string]map[string]any{"": {}},
		Arrays: map[string][]map[string]any{},
	}
	input = strings.ReplaceAll(input, "\r\n", "\n")
	lines := strings.Split(input, "\n")

	currentTable := ""
	currentMap := doc.Tables[""]

	for i := 0; i < len(lines); i++ {
		line := strings.TrimSpace(stripComment(lines[i]))
		if line == "" {
			continue
		}
		if strings.HasPrefix(line, "[[") && strings.HasSuffix(line, "]]") {
			name := strings.TrimSpace(line[2 : len(line)-2])
			name = unquoteKeyPath(name)
			m := map[string]any{}
			doc.Arrays[name] = append(doc.Arrays[name], m)
			currentTable = name
			currentMap = m
			continue
		}
		if strings.HasPrefix(line, "[") && strings.HasSuffix(line, "]") {
			name := strings.TrimSpace(line[1 : len(line)-1])
			name = unquoteKeyPath(name)
			if _, ok := doc.Tables[name]; !ok {
				doc.Tables[name] = map[string]any{}
			}
			currentTable = name
			currentMap = doc.Tables[name]
			continue
		}
		eq := indexUnquoted(line, '=')
		if eq < 0 {
			continue
		}
		key := unquoteKeyPath(strings.TrimSpace(line[:eq]))
		valRaw := strings.TrimSpace(line[eq+1:])

		// Accumulate multiline arrays or inline tables until brackets balance.
		for !bracketsBalanced(valRaw) && i+1 < len(lines) {
			i++
			next := strings.TrimSpace(stripComment(lines[i]))
			if next != "" {
				valRaw += " " + next
			}
		}
		// Skip triple-quoted multiline strings cleanly.
		if strings.HasPrefix(valRaw, `"""`) || strings.HasPrefix(valRaw, `'''`) {
			delim := valRaw[:3]
			if !strings.HasSuffix(valRaw[3:], delim) {
				for i+1 < len(lines) {
					i++
					valRaw += "\n" + lines[i]
					if strings.Contains(lines[i], delim) {
						break
					}
				}
			}
			trimmed := strings.TrimPrefix(valRaw, delim)
			if idx := strings.Index(trimmed, delim); idx >= 0 {
				trimmed = trimmed[:idx]
			}
			currentMap[key] = strings.TrimSpace(trimmed)
			continue
		}

		// Handle dotted key paths like workspace.members = [...]
		_ = currentTable
		setDotted(currentMap, key, parseValue(valRaw))
	}
	return doc
}

// Table returns a table map by dotted path (or nil if absent).
func (d *Document) Table(path string) map[string]any {
	if d == nil {
		return nil
	}
	return d.Tables[path]
}

// String returns a string scalar at table path + key.
func (d *Document) String(table, key string) string {
	t := d.Table(table)
	if t == nil {
		return ""
	}
	if s, ok := t[key].(string); ok {
		return s
	}
	return ""
}

// StringSlice returns a slice of strings at table path + key.
func (d *Document) StringSlice(table, key string) []string {
	t := d.Table(table)
	if t == nil {
		return nil
	}
	raw, ok := t[key].([]any)
	if !ok {
		return nil
	}
	out := make([]string, 0, len(raw))
	for _, item := range raw {
		if s, ok := item.(string); ok {
			out = append(out, s)
		}
	}
	return out
}

func setDotted(m map[string]any, key string, val any) {
	parts := splitKeyPath(key)
	if len(parts) <= 1 {
		m[key] = val
		return
	}
	cur := m
	for _, p := range parts[:len(parts)-1] {
		next, ok := cur[p].(map[string]any)
		if !ok {
			next = map[string]any{}
			cur[p] = next
		}
		cur = next
	}
	cur[parts[len(parts)-1]] = val
}

func parseValue(s string) any {
	s = strings.TrimSpace(s)
	if s == "" {
		return ""
	}
	if len(s) >= 2 && ((s[0] == '"' && s[len(s)-1] == '"') || (s[0] == '\'' && s[len(s)-1] == '\'')) {
		return s[1 : len(s)-1]
	}
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		inner := strings.TrimSpace(s[1 : len(s)-1])
		if inner == "" {
			return []any{}
		}
		parts := splitTopLevel(inner, ',')
		out := make([]any, 0, len(parts))
		for _, p := range parts {
			p = strings.TrimSpace(p)
			if p != "" {
				out = append(out, parseValue(p))
			}
		}
		return out
	}
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		inner := strings.TrimSpace(s[1 : len(s)-1])
		out := map[string]any{}
		if inner == "" {
			return out
		}
		for _, p := range splitTopLevel(inner, ',') {
			eq := indexUnquoted(p, '=')
			if eq < 0 {
				continue
			}
			k := unquoteKeyPath(strings.TrimSpace(p[:eq]))
			v := strings.TrimSpace(p[eq+1:])
			out[k] = parseValue(v)
		}
		return out
	}
	switch s {
	case "true":
		return true
	case "false":
		return false
	}
	return s
}

func stripComment(s string) string {
	inSingle := false
	inDouble := false
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble && ch == '\\' {
			escaped = true
			continue
		}
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if !inSingle && !inDouble && ch == '#' {
			return s[:i]
		}
	}
	return s
}

func indexUnquoted(s string, target byte) int {
	inSingle := false
	inDouble := false
	escaped := false
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble && ch == '\\' {
			escaped = true
			continue
		}
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if !inSingle && !inDouble && ch == target {
			return i
		}
	}
	return -1
}

func bracketsBalanced(s string) bool {
	inSingle := false
	inDouble := false
	escaped := false
	sq := 0
	br := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble && ch == '\\' {
			escaped = true
			continue
		}
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if !inSingle && !inDouble {
			switch ch {
			case '[':
				sq++
			case ']':
				sq--
			case '{':
				br++
			case '}':
				br--
			}
		}
	}
	return sq <= 0 && br <= 0
}

func splitTopLevel(s string, sep byte) []string {
	var out []string
	start := 0
	inSingle := false
	inDouble := false
	escaped := false
	depth := 0
	for i := 0; i < len(s); i++ {
		ch := s[i]
		if escaped {
			escaped = false
			continue
		}
		if inDouble && ch == '\\' {
			escaped = true
			continue
		}
		if ch == '\'' && !inDouble {
			inSingle = !inSingle
			continue
		}
		if ch == '"' && !inSingle {
			inDouble = !inDouble
			continue
		}
		if !inSingle && !inDouble {
			if ch == '[' || ch == '{' {
				depth++
			} else if (ch == ']' || ch == '}') && depth > 0 {
				depth--
			} else if ch == sep && depth == 0 {
				out = append(out, s[start:i])
				start = i + 1
			}
		}
	}
	out = append(out, s[start:])
	return out
}

func splitKeyPath(path string) []string {
	parts := splitTopLevel(path, '.')
	out := make([]string, 0, len(parts))
	for _, p := range parts {
		p = strings.TrimSpace(p)
		if len(p) >= 2 && ((p[0] == '"' && p[len(p)-1] == '"') || (p[0] == '\'' && p[len(p)-1] == '\'')) {
			p = p[1 : len(p)-1]
		}
		if p != "" {
			out = append(out, p)
		}
	}
	return out
}

func unquoteKeyPath(path string) string {
	return strings.Join(splitKeyPath(path), ".")
}
