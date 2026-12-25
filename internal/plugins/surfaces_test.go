package plugins

import (
	"strings"
	"testing"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
	"github.com/Shashank0701-byte/readme-bot/internal/scan"
)

func TestRoutesPluginPolyglot(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"openapi.yaml": `
paths:
  /v1/health:
    get:
      summary: Service health check
`,
		"app/(public)/api/users/[id]/route.ts": `
export async function GET() { return new Response("ok") }
export async function DELETE() { return new Response("deleted") }
`,
		"pages/api/ping.ts": `export default function handler() {}`,
		"server.ts":         `app.post("/api/orders", (req, res) => {})`,
		"api/main.py": `
@app.get("/items", summary="List items")
def list_items(): pass

@app.route("/legacy", methods=["GET", "POST"])
def legacy(): pass
`,
		"cmd/api/routes.go": `
package main
import "net/http"
func register(mux *http.ServeMux) {
	mux.HandleFunc("GET /metrics", nil)
	r.POST("/webhooks/stripe", nil)
}
`,
		"cmd/api/routes_test.go": `
package main
func TestStuff() { r.GET("/should-ignore-tests", nil) }
`,
	})

	repo, err := scan.Scan(root, config.Default())
	if err != nil {
		t.Fatal(err)
	}
	out, ok, err := DefaultRegistry().Render("routes", Context{Repo: repo, Config: config.Default()})
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected routes plugin to be applicable")
	}

	wants := []string{
		"| `GET` | `/v1/health` | Service health check | `OpenAPI` |",
		"| `GET` | `/api/users/[id]` |",
		"| `DELETE` | `/api/users/[id]` |",
		"| `ANY` | `/api/ping` |",
		"| `POST` | `/api/orders` |",
		"| `GET` | `/items` | List items | `main.py` |",
		"| `POST` | `/legacy` |",
		"| `GET` | `/metrics` |",
		"| `POST` | `/webhooks/stripe` |",
	}
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("routes output missing %q:\n%s", w, out)
		}
	}
	if strings.Contains(out, "/should-ignore-tests") {
		t.Errorf("routes output should ignore test files:\n%s", out)
	}
}

func TestCLIPluginPolyglot(t *testing.T) {
	root := t.TempDir()
	writeFiles(t, root, map[string]string{
		"internal/cli/run.go": `
package cli
import "flag"
func cmdSync(args []string) {
	fs := flag.NewFlagSet("sync", flag.ContinueOnError)
	dryRun := fs.Bool("dry-run", false, "Preview without pushing")
	_ = dryRun
}
`,
		"cmd/cobra.go": `
package main
var deployCmd = &cobra.Command{
	Use: "deploy",
	Short: "Deploy service",
}
func init() {
	deployCmd.Flags().StringP("env", "e", "staging", "Target environment")
}
`,
		"tool.py": `
import argparse
p = argparse.ArgumentParser()
sub = p.add_subparsers()
sub.add_parser("export", help="Export records")
p.add_argument("--format", help="Output format")
`,
		"index.js": `
const { Command } = require("commander")
const program = new Command()
program.command("serve").option("-p, --port <num>", "Port to listen on")
`,
	})

	repo, err := scan.Scan(root, config.Default())
	if err != nil {
		t.Fatal(err)
	}
	out, ok, err := DefaultRegistry().Render("cli", Context{Repo: repo, Config: config.Default()})
	if err != nil {
		t.Fatal(err)
	}
	if !ok {
		t.Fatal("expected cli plugin to be applicable")
	}

	wants := []string{
		"| `deploy` | Deploy service | `cobra.go` |",
		"| `export` | Export records | `tool.py` |",
		"| `sync` | `--dry-run` | `bool` | `false` | Preview without pushing |",
		"| `deploy` | `--env` | `string` | `staging` | Target environment |",
		"| _global_ | `--format` | `option` | — | Output format |",
		"| _global_ | `-p, --port <num>` | `option` | — | Port to listen on |",
	}
	for _, w := range wants {
		if !strings.Contains(out, w) {
			t.Errorf("cli output missing %q:\n%s", w, out)
		}
	}
}
