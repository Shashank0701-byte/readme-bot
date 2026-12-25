// Package summary formats run and lint outcomes for GitHub Actions
// step summaries ($GITHUB_STEP_SUMMARY).
package summary

import (
	"fmt"
	"os"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/lint"
)

// Data holds the structured summary of a readme-bot run or sync.
type Data struct {
	Status     string
	Mode       string
	Message    string
	PRURL      string
	Sections   []string
	Findings   []lint.Finding
	StrictLint bool
}

// Render builds a concise Markdown summary suitable for $GITHUB_STEP_SUMMARY.
func Render(d Data) string {
	var b strings.Builder
	icon := "✅"
	switch d.Status {
	case "stale":
		icon = "❌"
	case "updated":
		icon = "🔄"
	case "pr-opened", "pr-updated", "onboard-opened":
		icon = "📬"
	case "pr-closed":
		icon = "🧹"
	case "skipped", "no-markers":
		icon = "⏭️"
	}
	if len(d.Findings) > 0 && d.Status == "up-to-date" {
		icon = "⚠️"
	}

	fmt.Fprintf(&b, "### %s readme-bot: `%s`\n\n", icon, d.Status)
	if d.Mode != "" {
		fmt.Fprintf(&b, "- **Mode:** `%s`\n", d.Mode)
	}
	if d.Message != "" {
		fmt.Fprintf(&b, "- **Result:** %s\n", d.Message)
	}
	if len(d.Sections) > 0 {
		fmt.Fprintf(&b, "- **Updated sections:** `%s`\n", strings.Join(d.Sections, "`, `"))
	}
	if d.PRURL != "" {
		fmt.Fprintf(&b, "- **Pull Request:** %s\n", d.PRURL)
	}

	if len(d.Findings) > 0 {
		label := "Warnings"
		if d.StrictLint {
			label = "Errors"
		}
		fmt.Fprintf(&b, "\n#### Stale Reference %s (%d)\n\n", label, len(d.Findings))
		b.WriteString("| Line | Kind | Reference | Details |\n")
		b.WriteString("| ---: | :--- | :--- | :--- |\n")
		for _, f := range d.Findings {
			msg := strings.ReplaceAll(f.Message, "|", `\|`)
			ref := strings.ReplaceAll(f.Ref, "|", `\|`)
			fmt.Fprintf(&b, "| %d | `%s` | `%s` | %s |\n", f.Line, f.Kind, ref, msg)
		}
	}
	b.WriteString("\n")
	return b.String()
}

// WriteGitHubSummary appends Render(d) to $GITHUB_STEP_SUMMARY when running
// inside GitHub Actions. It is a no-op outside GitHub Actions.
func WriteGitHubSummary(d Data) error {
	path := os.Getenv("GITHUB_STEP_SUMMARY")
	if path == "" {
		return nil
	}
	f, err := os.OpenFile(path, os.O_CREATE|os.O_WRONLY|os.O_APPEND, 0o644)
	if err != nil {
		return err
	}
	defer f.Close()
	_, err = f.WriteString(Render(d))
	return err
}
