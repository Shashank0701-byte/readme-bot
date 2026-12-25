package scan

import "testing"

func TestIgnorer(t *testing.T) {
	ig := NewIgnorerFromPatterns(
		"node_modules/",
		"*.log",
		"!important.log",
		"fixtures/**",
		"/rootonly.txt",
	)

	cases := []struct {
		path  string
		isDir bool
		want  bool
	}{
		{"node_modules", true, true},
		{"node_modules/pkg/index.js", false, true},
		{"app.log", false, true},
		{"important.log", false, false},
		{"fixtures/a/b.json", false, true},
		{"rootonly.txt", false, true},
		{"sub/rootonly.txt", false, false},
		{"src/main.go", false, false},
	}

	for _, tc := range cases {
		if got := ig.Match(tc.path, tc.isDir); got != tc.want {
			t.Errorf("Match(%q, %v) = %v, want %v", tc.path, tc.isDir, got, tc.want)
		}
	}
}

func TestParseRepoSlug(t *testing.T) {
	cases := map[string]string{
		"git@github.com:acme/widget.git":     "acme/widget",
		"https://github.com/acme/widget.git": "acme/widget",
		"https://github.com/acme/widget":     "acme/widget",
		"https://github.com/acme/widget/":    "acme/widget",
		"ssh://not-standard":                 "",
	}
	for in, want := range cases {
		if got := ParseRepoSlug(in); got != want {
			t.Errorf("ParseRepoSlug(%q) = %q, want %q", in, got, want)
		}
	}
}

func TestDetectIntegrationBranch(t *testing.T) {
	got := DetectIntegrationBranch([]string{"main", "staging", "feat/login"}, "main")
	if got != "staging" {
		t.Fatalf("got %q, want staging", got)
	}
	got = DetectIntegrationBranch([]string{"main", "feat/login"}, "main")
	if got != "" {
		t.Fatalf("got %q, want empty", got)
	}
}
