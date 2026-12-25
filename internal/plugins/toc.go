package plugins

import (
	"fmt"
	"regexp"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/markers"
)

var (
	headingRe    = regexp.MustCompile(`^(#{1,6})\s+(.+?)\s*#*\s*$`)
	inlineLinkRe = regexp.MustCompile(`\[([^\]]+)\]\([^)]+\)`)
	stripHTMLRe  = regexp.MustCompile(`<[^>]+>`)
	slugKeepRe   = regexp.MustCompile(`[^a-z0-9\s\-_]`)
)

type tocPlugin struct{}

func (tocPlugin) Name() string { return "toc" }

func (tocPlugin) Render(ctx Context) (string, bool, error) {
	cleaned := markers.StripBlock(ctx.Readme, "toc")
	cleaned = strings.ReplaceAll(cleaned, "\r\n", "\n")
	lines := strings.Split(cleaned, "\n")

	type entry struct {
		level int
		title string
		slug  string
	}
	var entries []entry
	slugCounts := map[string]int{}
	inFence := false
	fenceChar := byte(0)
	fenceLen := 0

	for _, line := range lines {
		trimmed := strings.TrimSpace(line)
		if fc, fl := tocFence(trimmed); fc != 0 {
			if !inFence {
				inFence, fenceChar, fenceLen = true, fc, fl
			} else if fc == fenceChar && fl >= fenceLen && strings.Trim(trimmed, string(fc)) == "" {
				inFence, fenceChar, fenceLen = false, 0, 0
			}
			continue
		}
		if inFence {
			continue
		}
		m := headingRe.FindStringSubmatch(line)
		if m == nil {
			continue
		}
		level := len(m[1])
		// Skip top-level H1 title and deep H5/H6 headings.
		if level == 1 || level > 4 {
			continue
		}
		rawTitle := strings.TrimSpace(m[2])
		displayTitle := inlineLinkRe.ReplaceAllString(rawTitle, "$1")
		displayTitle = strings.TrimSpace(stripHTMLRe.ReplaceAllString(displayTitle, ""))
		if displayTitle == "" || strings.EqualFold(displayTitle, "table of contents") {
			continue
		}
		base := githubSlug(displayTitle)
		if base == "" {
			continue
		}
		slug := base
		if n := slugCounts[base]; n > 0 {
			slug = fmt.Sprintf("%s-%d", base, n)
		}
		slugCounts[base]++
		entries = append(entries, entry{level: level, title: displayTitle, slug: slug})
	}

	if len(entries) == 0 {
		return "", true, nil
	}

	minLevel := entries[0].level
	for _, e := range entries {
		if e.level < minLevel {
			minLevel = e.level
		}
	}

	var b strings.Builder
	for _, e := range entries {
		indent := strings.Repeat("  ", e.level-minLevel)
		fmt.Fprintf(&b, "%s- [%s](#%s)\n", indent, e.title, e.slug)
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}

func githubSlug(title string) string {
	s := strings.ToLower(title)
	s = strings.ReplaceAll(s, "`", "")
	s = slugKeepRe.ReplaceAllString(s, "")
	s = strings.ReplaceAll(s, " ", "-")
	s = strings.Trim(s, "-")
	return s
}

func tocFence(trimmed string) (byte, int) {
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
