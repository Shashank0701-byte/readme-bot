// Package markers parses and replaces HTML comment marker blocks while preserving line endings.
package markers

import (
	"fmt"
	"regexp"
	"strings"
)

var (
	startRe = regexp.MustCompile(`^<!--\s*readme-bot:start:([a-zA-Z0-9_-]+)(?:\s+([^>]*?))?\s*-->$`)
	endRe   = regexp.MustCompile(`^<!--\s*readme-bot:end:([a-zA-Z0-9_-]+)\s*-->$`)
	attrRe  = regexp.MustCompile(`([a-zA-Z0-9_-]+)=([^\s"']+|"[^"]*"|'[^']*')`)
)

// Block describes a marker-delimited section found in a Markdown file.
type Block struct {
	Name      string
	Attrs     map[string]string
	StartLine int // 0-indexed line containing start marker
	EndLine   int // 0-indexed line containing end marker
	Content   string
}

// Parse finds all balanced readme-bot marker blocks in content.
// Marker lines inside fenced code blocks (``` or ~~~) are ignored.
func Parse(content string) ([]Block, error) {
	norm := normalizeNewlines(content)
	lines := strings.Split(norm, "\n")

	var blocks []Block
	var active *Block
	var contentLines []string
	fenceChar := byte(0)
	fenceLen := 0

	for i, line := range lines {
		trimmed := strings.TrimSpace(line)
		if fc, fl := fenceMarker(trimmed); fc != 0 {
			if fenceChar == 0 {
				fenceChar, fenceLen = fc, fl
			} else if fc == fenceChar && fl >= fenceLen && strings.Trim(trimmed, string(fc)) == "" {
				fenceChar, fenceLen = 0, 0
			}
			if active != nil {
				contentLines = append(contentLines, line)
			}
			continue
		}
		if fenceChar != 0 {
			if active != nil {
				contentLines = append(contentLines, line)
			}
			continue
		}

		if m := startRe.FindStringSubmatch(trimmed); m != nil {
			if active != nil {
				return nil, fmt.Errorf("line %d: nested marker %q inside unclosed %q", i+1, m[1], active.Name)
			}
			active = &Block{
				Name:      strings.ToLower(m[1]),
				Attrs:     parseAttrs(m[2]),
				StartLine: i,
			}
			contentLines = nil
			continue
		}

		if m := endRe.FindStringSubmatch(trimmed); m != nil {
			name := strings.ToLower(m[1])
			if active == nil {
				return nil, fmt.Errorf("line %d: unexpected end marker %q with no matching start marker", i+1, name)
			}
			if active.Name != name {
				return nil, fmt.Errorf("line %d: end marker %q does not match open marker %q", i+1, name, active.Name)
			}
			active.EndLine = i
			active.Content = strings.TrimSpace(strings.Join(contentLines, "\n"))
			blocks = append(blocks, *active)
			active = nil
			contentLines = nil
			continue
		}

		if active != nil {
			contentLines = append(contentLines, line)
		}
	}

	if active != nil {
		return nil, fmt.Errorf("line %d: unclosed start marker %q", active.StartLine+1, active.Name)
	}
	return blocks, nil
}

// Replace updates every marker block using renderer(block).
// It preserves original line endings (CRLF vs LF) and guarantees idempotent output.
func Replace(content string, renderer func(Block) (string, bool, error)) (updated string, changed []string, err error) {
	crlf := strings.Contains(content, "\r\n")
	norm := normalizeNewlines(content)
	blocks, err := Parse(norm)
	if err != nil {
		return content, nil, err
	}
	if len(blocks) == 0 {
		return content, nil, nil
	}

	lines := strings.Split(norm, "\n")
	var out []string
	cursor := 0

	for _, blk := range blocks {
		out = append(out, lines[cursor:blk.StartLine+1]...)
		rendered, ok, err := renderer(blk)
		if err != nil {
			return content, nil, fmt.Errorf("render section %q: %w", blk.Name, err)
		}
		if !ok {
			// Leave untouched if section renderer opted out (e.g. unknown section).
			out = append(out, lines[blk.StartLine+1:blk.EndLine]...)
		} else {
			rendered = strings.Trim(normalizeNewlines(rendered), "\n")
			if rendered != "" {
				out = append(out, "")
				out = append(out, strings.Split(rendered, "\n")...)
				out = append(out, "")
			}
			if strings.TrimSpace(blk.Content) != strings.TrimSpace(rendered) {
				changed = append(changed, blk.Name)
			}
		}
		out = append(out, lines[blk.EndLine])
		cursor = blk.EndLine + 1
	}
	out = append(out, lines[cursor:]...)

	res := strings.Join(out, "\n")
	if crlf {
		res = strings.ReplaceAll(res, "\n", "\r\n")
	}
	return res, changed, nil
}

// Wrap wraps content in start/end markers for the named section.
func Wrap(name, body string) string {
	name = strings.ToLower(strings.TrimSpace(name))
	body = strings.Trim(normalizeNewlines(body), "\n")
	if body == "" {
		return fmt.Sprintf("<!-- readme-bot:start:%s -->\n<!-- readme-bot:end:%s -->", name, name)
	}
	return fmt.Sprintf("<!-- readme-bot:start:%s -->\n\n%s\n\n<!-- readme-bot:end:%s -->", name, body, name)
}

// StripBlocks removes content inside marker blocks (used by ToC generation so
// headings inside generated sections don't self-reference unexpectedly when
// generating the ToC block).
func StripBlock(content, name string) string {
	norm := normalizeNewlines(content)
	blocks, err := Parse(norm)
	if err != nil {
		return content
	}
	name = strings.ToLower(strings.TrimSpace(name))
	lines := strings.Split(norm, "\n")
	var out []string
	cursor := 0
	for _, b := range blocks {
		if b.Name != name {
			continue
		}
		out = append(out, lines[cursor:b.StartLine+1]...)
		out = append(out, lines[b.EndLine])
		cursor = b.EndLine + 1
	}
	out = append(out, lines[cursor:]...)
	return strings.Join(out, "\n")
}

// UnifiedDiff produces a concise line-oriented diff between oldText and newText.
func UnifiedDiff(filename, oldText, newText string) string {
	oldLines := strings.Split(normalizeNewlines(oldText), "\n")
	newLines := strings.Split(normalizeNewlines(newText), "\n")
	if normalizeNewlines(oldText) == normalizeNewlines(newText) {
		return ""
	}

	var b strings.Builder
	fmt.Fprintf(&b, "--- a/%s\n+++ b/%s\n", filename, filename)

	// Simple prefix/suffix trimmed hunk output (zero dependencies, crystal clear).
	prefix := 0
	for prefix < len(oldLines) && prefix < len(newLines) && oldLines[prefix] == newLines[prefix] {
		prefix++
	}
	suffix := 0
	for suffix < len(oldLines)-prefix && suffix < len(newLines)-prefix &&
		oldLines[len(oldLines)-1-suffix] == newLines[len(newLines)-1-suffix] {
		suffix++
	}

	ctx := 2
	start := prefix - ctx
	if start < 0 {
		start = 0
	}
	oldEnd := len(oldLines) - suffix + ctx
	if oldEnd > len(oldLines) {
		oldEnd = len(oldLines)
	}
	newEnd := len(newLines) - suffix + ctx
	if newEnd > len(newLines) {
		newEnd = len(newLines)
	}

	fmt.Fprintf(&b, "@@ -%d,%d +%d,%d @@\n", start+1, oldEnd-start, start+1, newEnd-start)
	for i := start; i < prefix; i++ {
		fmt.Fprintf(&b, " %s\n", oldLines[i])
	}
	for i := prefix; i < len(oldLines)-suffix; i++ {
		fmt.Fprintf(&b, "-%s\n", oldLines[i])
	}
	for i := prefix; i < len(newLines)-suffix; i++ {
		fmt.Fprintf(&b, "+%s\n", newLines[i])
	}
	for i := len(oldLines) - suffix; i < oldEnd; i++ {
		fmt.Fprintf(&b, " %s\n", oldLines[i])
	}
	return b.String()
}

func parseAttrs(raw string) map[string]string {
	attrs := map[string]string{}
	for _, m := range attrRe.FindAllStringSubmatch(raw, -1) {
		k := strings.ToLower(m[1])
		v := strings.Trim(m[2], `"'`)
		attrs[k] = v
	}
	return attrs
}

func fenceMarker(trimmed string) (byte, int) {
	if len(trimmed) < 3 {
		return 0, 0
	}
	ch := trimmed[0]
	if ch != '`' && ch != '~' {
		return 0, 0
	}
	n := 0
	for n < len(trimmed) && trimmed[n] == ch {
		n++
	}
	if n < 3 {
		return 0, 0
	}
	return ch, n
}

func normalizeNewlines(s string) string {
	s = strings.ReplaceAll(s, "\r\n", "\n")
	return strings.ReplaceAll(s, "\r", "\n")
}
