package summary

import (
	"os"
	"path/filepath"
	"strings"
	"testing"

	"github.com/Shashank0701-byte/readme-bot/internal/lint"
)

func TestRenderAndWriteGitHubSummary(t *testing.T) {
	outPath := filepath.Join(t.TempDir(), "step_summary.md")
	t.Setenv("GITHUB_STEP_SUMMARY", outPath)

	err := WriteGitHubSummary(Data{
		Status:   "pr-opened",
		Mode:     "promotion-aware",
		Message:  "Opened rolling PR #4",
		PRURL:    "https://github.com/acme/demo/pull/4",
		Sections: []string{"structure", "modules"},
		Findings: []lint.Finding{
			{Line: 12, Kind: "stale-path", Ref: "internal/old.go", Message: "path \"internal/old.go\" does not exist"},
		},
	})
	if err != nil {
		t.Fatal(err)
	}

	data, err := os.ReadFile(outPath)
	if err != nil {
		t.Fatal(err)
	}
	text := string(data)
	for _, want := range []string{"pr-opened", "promotion-aware", "https://github.com/acme/demo/pull/4", "internal/old.go", "Stale Reference Warnings (1)"} {
		if !strings.Contains(text, want) {
			t.Errorf("summary missing %q:\n%s", want, text)
		}
	}
}
