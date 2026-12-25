package config

import (
	"fmt"
	"strconv"
	"strings"
)

// yamlDoc is a lightweight, zero-dependency parser for the subset of YAML used
// in .readme-bot.yml, .github/workflows/*.yml, and docker-compose.yml.
// It supports nested mappings, block/inline sequences, quoted/unquoted scalars,
// booleans, integers, and # comments.
type yamlNode struct {
	Map   map[string]*yamlNode
	Order []string
	List  []*yamlNode
	Val   string
	IsMap bool
	IsSeq bool
}

type yamlLine struct {
	indent int
	text   string
	num    int
}

func parseYAML(input string) (*yamlNode, error) {
	input = strings.ReplaceAll(input, "\r\n", "\n")
	rawLines := strings.Split(input, "\n")
	lines := make([]yamlLine, 0, len(rawLines))
	for i, raw := range rawLines {
		stripped := stripYAMLComment(raw)
		trimmed := strings.TrimSpace(stripped)
		if trimmed == "" || trimmed == "---" || trimmed == "..." {
			continue
		}
		indent := countLeadingSpaces(raw)
		lines = append(lines, yamlLine{indent: indent, text: trimmed, num: i + 1})
	}
	if len(lines) == 0 {
		return &yamlNode{IsMap: true, Map: map[string]*yamlNode{}}, nil
	}
	idx := 0
	node, err := parseYAMLBlock(lines, &idx, lines[0].indent)
	if err != nil {
		return nil, err
	}
	return node, nil
}

func parseYAMLBlock(lines []yamlLine, idx *int, minIndent int) (*yamlNode, error) {
	if *idx >= len(lines) {
		return &yamlNode{Val: ""}, nil
	}
	if strings.HasPrefix(lines[*idx].text, "- ") || lines[*idx].text == "-" {
		return parseYAMLSeq(lines, idx, lines[*idx].indent)
	}
	return parseYAMLMap(lines, idx, minIndent)
}

func parseYAMLMap(lines []yamlLine, idx *int, mapIndent int) (*yamlNode, error) {
	node := &yamlNode{IsMap: true, Map: make(map[string]*yamlNode)}
	for *idx < len(lines) {
		line := lines[*idx]
		if line.indent < mapIndent {
			break
		}
		if line.indent > mapIndent {
			// Skip unexpected deeper indentation cleanly only when inside unsupported multi-line blocks.
			*idx++
			continue
		}
		if strings.HasPrefix(line.text, "- ") || line.text == "-" {
			break
		}
		key, rest, ok := splitYAMLKeyValue(line.text)
		if !ok {
			return nil, fmt.Errorf("yaml line %d: expected key: value, got %q", line.num, line.text)
		}
		*idx++
		key = unquoteYAMLScalar(strings.TrimSpace(key))
		rest = strings.TrimSpace(rest)

		var val *yamlNode
		var err error
		switch {
		case rest == "|" || rest == ">" || rest == "|-" || rest == ">-" || rest == "|+" || rest == ">+":
			// Consume block scalar lines without interpreting them as mappings.
			var buf []string
			for *idx < len(lines) && lines[*idx].indent > mapIndent {
				buf = append(buf, lines[*idx].text)
				*idx++
			}
			val = &yamlNode{Val: strings.Join(buf, "\n")}
		case rest != "":
			val = parseYAMLInlineValue(rest)
		case *idx < len(lines) && lines[*idx].indent > mapIndent:
			val, err = parseYAMLBlock(lines, idx, lines[*idx].indent)
			if err != nil {
				return nil, err
			}
		case *idx < len(lines) && lines[*idx].indent == mapIndent &&
			(strings.HasPrefix(lines[*idx].text, "- ") || lines[*idx].text == "-"):
			// YAML allows list items aligned with the parent key.
			val, err = parseYAMLSeq(lines, idx, mapIndent)
			if err != nil {
				return nil, err
			}
		default:
			val = &yamlNode{Val: ""}
		}
		if _, exists := node.Map[key]; !exists {
			node.Order = append(node.Order, key)
		}
		node.Map[key] = val
	}
	return node, nil
}

func parseYAMLSeq(lines []yamlLine, idx *int, seqIndent int) (*yamlNode, error) {
	node := &yamlNode{IsSeq: true}
	for *idx < len(lines) {
		line := lines[*idx]
		if line.indent < seqIndent {
			break
		}
		if line.indent > seqIndent {
			break
		}
		if !strings.HasPrefix(line.text, "- ") && line.text != "-" {
			break
		}
		after := strings.TrimSpace(strings.TrimPrefix(line.text, "-"))
		*idx++
		if after == "" {
			if *idx < len(lines) && lines[*idx].indent > seqIndent {
				item, err := parseYAMLBlock(lines, idx, lines[*idx].indent)
				if err != nil {
					return nil, err
				}
				node.List = append(node.List, item)
			} else {
				node.List = append(node.List, &yamlNode{Val: ""})
			}
			continue
		}
		// Inline mapping item like "- key: val"
		if k, v, ok := splitYAMLKeyValue(after); ok && !strings.HasPrefix(after, "[") && !strings.HasPrefix(after, "{") {
			item := &yamlNode{IsMap: true, Map: make(map[string]*yamlNode)}
			k = unquoteYAMLScalar(strings.TrimSpace(k))
			v = strings.TrimSpace(v)
			item.Order = append(item.Order, k)
			if v != "" {
				item.Map[k] = parseYAMLInlineValue(v)
			} else if *idx < len(lines) && lines[*idx].indent > seqIndent {
				sub, err := parseYAMLBlock(lines, idx, lines[*idx].indent)
				if err != nil {
					return nil, err
				}
				item.Map[k] = sub
			} else {
				item.Map[k] = &yamlNode{Val: ""}
			}
			// Consume sibling keys indented past the dash.
			if *idx < len(lines) && lines[*idx].indent > seqIndent {
				sib, err := parseYAMLMap(lines, idx, lines[*idx].indent)
				if err != nil {
					return nil, err
				}
				for _, sk := range sib.Order {
					if _, exists := item.Map[sk]; !exists {
						item.Order = append(item.Order, sk)
					}
					item.Map[sk] = sib.Map[sk]
				}
			}
			node.List = append(node.List, item)
			continue
		}
		node.List = append(node.List, parseYAMLInlineValue(after))
	}
	return node, nil
}

func parseYAMLInlineValue(s string) *yamlNode {
	s = strings.TrimSpace(s)
	if strings.HasPrefix(s, "[") && strings.HasSuffix(s, "]") {
		inner := strings.TrimSpace(s[1 : len(s)-1])
		node := &yamlNode{IsSeq: true}
		if inner == "" {
			return node
		}
		for _, part := range splitRespectingQuotes(inner, ',') {
			part = strings.TrimSpace(part)
			if part != "" {
				node.List = append(node.List, parseYAMLInlineValue(part))
			}
		}
		return node
	}
	if strings.HasPrefix(s, "{") && strings.HasSuffix(s, "}") {
		inner := strings.TrimSpace(s[1 : len(s)-1])
		node := &yamlNode{IsMap: true, Map: make(map[string]*yamlNode)}
		if inner == "" {
			return node
		}
		for _, part := range splitRespectingQuotes(inner, ',') {
			part = strings.TrimSpace(part)
			if k, v, ok := splitYAMLKeyValue(part); ok {
				k = unquoteYAMLScalar(strings.TrimSpace(k))
				node.Order = append(node.Order, k)
				node.Map[k] = parseYAMLInlineValue(strings.TrimSpace(v))
			}
		}
		return node
	}
	return &yamlNode{Val: unquoteYAMLScalar(s)}
}

func splitYAMLKeyValue(line string) (string, string, bool) {
	inSingle := false
	inDouble := false
	escaped := false
	for i := 0; i < len(line); i++ {
		ch := line[i]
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
		if !inSingle && !inDouble && ch == ':' {
			if i+1 == len(line) || line[i+1] == ' ' || line[i+1] == '\t' {
				return line[:i], line[i+1:], true
			}
		}
	}
	return "", "", false
}

func stripYAMLComment(s string) string {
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
			if i == 0 || s[i-1] == ' ' || s[i-1] == '\t' {
				return s[:i]
			}
		}
	}
	return s
}

func unquoteYAMLScalar(s string) string {
	s = strings.TrimSpace(s)
	if len(s) >= 2 && s[0] == '"' && s[len(s)-1] == '"' {
		if unq, err := strconv.Unquote(s); err == nil {
			return unq
		}
		return s[1 : len(s)-1]
	}
	if len(s) >= 2 && s[0] == '\'' && s[len(s)-1] == '\'' {
		return strings.ReplaceAll(s[1:len(s)-1], "''", "'")
	}
	return s
}

func splitRespectingQuotes(s string, sep byte) []string {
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

func countLeadingSpaces(s string) int {
	n := 0
	for i := 0; i < len(s); i++ {
		switch s[i] {
		case ' ':
			n++
		case '\t':
			n += 2
		default:
			return n
		}
	}
	return n
}

func (n *yamlNode) get(key string) *yamlNode {
	if n == nil || !n.IsMap {
		return nil
	}
	return n.Map[key]
}

func (n *yamlNode) strSlice() []string {
	if n == nil {
		return nil
	}
	if n.IsSeq {
		out := make([]string, 0, len(n.List))
		for _, item := range n.List {
			if item != nil {
				out = append(out, item.Val)
			}
		}
		return out
	}
	if n.Val != "" {
		return []string{n.Val}
	}
	return nil
}

// ParseYAMLMap exposes simple YAML parsing for other internal packages
// (e.g. .github/workflows/*.yml and docker-compose.yml extraction).
func ParseYAMLMap(input string) (map[string]any, error) {
	root, err := parseYAML(input)
	if err != nil {
		return nil, err
	}
	if root == nil || !root.IsMap {
		return map[string]any{}, nil
	}
	v, ok := toAny(root).(map[string]any)
	if !ok {
		return map[string]any{}, nil
	}
	return v, nil
}

func toAny(n *yamlNode) any {
	if n == nil {
		return nil
	}
	if n.IsMap {
		m := make(map[string]any, len(n.Map))
		for k, v := range n.Map {
			m[k] = toAny(v)
		}
		return m
	}
	if n.IsSeq {
		l := make([]any, 0, len(n.List))
		for _, v := range n.List {
			l = append(l, toAny(v))
		}
		return l
	}
	return n.Val
}
