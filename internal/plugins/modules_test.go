package plugins

import (
	"strings"
	"testing"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
	"github.com/Shashank0701-byte/readme-bot/internal/scan"
)

func TestModulesPluginPolyglot(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"internal/auth/doc.go":       "// Package auth handles JWT validation and session rotation.\npackage auth\n",
		"packages/ui/package.json":   `{"name":"@acme/ui","description":"Shared React component library"}`,
		"services/worker/__init__.py": "\"\"\"Background job runner. Processes queued webhooks.\"\"\"\n",
		"crates/core/Cargo.toml":     "[package]\nname = \"core\"\ndescription = \"Core domain models\"\n",
		"apps/web/README.md":         "# Web App\n\n![badge](x)\n\nCustomer-facing dashboard application.\n",
	})

	repo, err := scan.Scan(root, config.Default())
	if err != nil {
		t.Fatal(err)
	}
	out, ok, err := DefaultRegistry().Render("modules", Context{Repo: repo, Config: config.Default()})
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected modules plugin to be applicable")
	}

	wants := []string{
		"`apps/web` | Customer-facing dashboard application. | `README`",
		"`crates/core` | Core domain models | `Cargo.toml`",
		"`internal/auth` | Handles JWT validation and session rotation. | `Go`",
		"`packages/ui` | Shared React component library | `package.json`",
		"`services/worker` | Background job runner. | `Python`",
	}
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("modules output missing %q:\n%s", w, out)
		}
	}
}
