package plugins

import (
	"encoding/json"
	"fmt"
	"path"
	"regexp"
	"sort"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
	"github.com/Shashank0701-byte/readme-bot/internal/scan"
)

type routesPlugin struct{}

func (routesPlugin) Name() string { return "routes" }

type routeEntry struct {
	Method  string
	Path    string
	Source  string
	Summary string
}

var (
	// Go net/http, chi, gin, echo, fiber
	goHandleFuncRe = regexp.MustCompile(`\.?Handle(?:Func)?\(\s*"((?:(GET|POST|PUT|PATCH|DELETE|OPTIONS|HEAD)\s+)?(/[^"]*))"\s*,`)
	goRouterRe     = regexp.MustCompile(`\.(GET|POST|PUT|PATCH|DELETE|OPTIONS|HEAD|Get|Post|Put|Patch|Delete|Options|Head)\(\s*"(/[^"]*)"\s*,`)

	// JS/TS Express, Fastify, Hono, Koa
	jsRouteRe = regexp.MustCompile(`\b[a-zA-Z_$][a-zA-Z0-9_$]*\.(get|post|put|patch|delete|all)\(\s*["'\x60](/[^"'\x60]*)["'\x60]`)

	// Python FastAPI / Flask
	pyRouteRe      = regexp.MustCompile(`@[a-zA-Z_][a-zA-Z0-9_.]*\.(get|post|put|patch|delete|route)\(\s*["'](/[^"']*)["']([^)]*)`)
	pyMethodsRe    = regexp.MustCompile(`methods\s*=\s*\[([^\]]+)\]`)
	pySummaryRe    = regexp.MustCompile(`summary\s*=\s*["']([^"']+)["']`)
	nextExportFnRe = regexp.MustCompile(`export\s+(?:async\s+)?(?:function|const)\s+(GET|POST|PUT|PATCH|DELETE|OPTIONS|HEAD)\b`)
)

var validHTTPMethods = map[string]bool{
	"get": true, "post": true, "put": true, "patch": true,
	"delete": true, "options": true, "head": true,
}

func (routesPlugin) Render(ctx Context) (string, bool, error) {
	entries := extractRoutes(ctx.Repo)
	if len(entries) == 0 {
		return "", false, nil
	}

	hasSummary := false
	for _, e := range entries {
		if e.Summary != "" {
			hasSummary = true
			break
		}
	}

	var b strings.Builder
	if hasSummary {
		b.WriteString("| Method | Path | Summary | Source |\n")
		b.WriteString("| :--- | :--- | :--- | :--- |\n")
		for _, e := range entries {
			summary := escapeTableCell(e.Summary)
			if summary == "" {
				summary = "—"
			}
			fmt.Fprintf(&b, "| `%s` | `%s` | %s | `%s` |\n",
				e.Method, escapeTableCell(e.Path), summary, e.Source)
		}
	} else {
		b.WriteString("| Method | Path | Source |\n")
		b.WriteString("| :--- | :--- | :--- |\n")
		for _, e := range entries {
			fmt.Fprintf(&b, "| `%s` | `%s` | `%s` |\n",
				e.Method, escapeTableCell(e.Path), e.Source)
		}
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}

func extractRoutes(repo *scan.Repo) []routeEntry {
	seen := map[string]int{}
	var entries []routeEntry
	add := func(e routeEntry) {
		e.Method = strings.ToUpper(strings.TrimSpace(e.Method))
		e.Path = strings.TrimSpace(e.Path)
		e.Summary = strings.TrimSpace(e.Summary)
		if e.Path == "" || !strings.HasPrefix(e.Path, "/") {
			return
		}
		key := e.Method + " " + e.Path
		if idx, exists := seen[key]; exists {
			// Prefer OpenAPI or richer summary if already seen.
			if entries[idx].Summary == "" && e.Summary != "" {
				entries[idx].Summary = e.Summary
			}
			if e.Source == "OpenAPI" {
				entries[idx].Source = e.Source
			}
			return
		}
		seen[key] = len(entries)
		entries = append(entries, e)
	}

	// 1. OpenAPI / Swagger specs
	for _, f := range repo.Files {
		if f.IsDir {
			continue
		}
		base := strings.ToLower(path.Base(f.Path))
		if base == "openapi.yaml" || base == "openapi.yml" || base == "openapi.json" ||
			base == "swagger.yaml" || base == "swagger.yml" || base == "swagger.json" {
			if raw, ok := repo.ReadFile(f.Path); ok {
				for _, r := range parseOpenAPI(raw, strings.HasSuffix(base, ".json")) {
					add(r)
				}
			}
		}
	}

	// 2. Source-code route extraction across Next.js, Go, JS/TS, Python
	for _, f := range repo.Files {
		if f.IsDir || isTestFile(f.Path) {
			continue
		}
		lower := strings.ToLower(f.Path)
		ext := path.Ext(lower)

		// Next.js App Router & Pages API
		if isNextAppRoute(f.Path) {
			if raw, ok := repo.ReadFile(f.Path); ok {
				routePath := nextRoutePath(f.Path)
				for _, m := range nextExportFnRe.FindAllStringSubmatch(raw, -1) {
					add(routeEntry{Method: m[1], Path: routePath, Source: "Next.js"})
				}
			}
			continue
		}
		if isNextPagesAPI(f.Path) {
			add(routeEntry{Method: "ANY", Path: nextPagesAPIPath(f.Path), Source: "Next.js"})
			continue
		}

		switch ext {
		case ".go":
			if raw, ok := repo.ReadFile(f.Path); ok {
				for _, r := range parseGoRoutes(raw, f.Path) {
					add(r)
				}
			}
		case ".ts", ".tsx", ".js", ".jsx", ".mjs", ".cjs":
			if raw, ok := repo.ReadFile(f.Path); ok {
				for _, r := range parseJSRoutes(raw, f.Path) {
					add(r)
				}
			}
		case ".py":
			if raw, ok := repo.ReadFile(f.Path); ok {
				for _, r := range parsePythonRoutes(raw, f.Path) {
					add(r)
				}
			}
		}
	}

	sort.Slice(entries, func(i, j int) bool {
		if entries[i].Path == entries[j].Path {
			return methodRank(entries[i].Method) < methodRank(entries[j].Method)
		}
		return entries[i].Path < entries[j].Path
	})
	return entries
}

func parseOpenAPI(raw string, isJSON bool) []routeEntry {
	var doc map[string]any
	if isJSON {
		if err := json.Unmarshal([]byte(raw), &doc); err != nil {
			return nil
		}
	} else {
		var err error
		doc, err = config.ParseYAMLMap(raw)
		if err != nil {
			return nil
		}
	}
	paths, ok := doc["paths"].(map[string]any)
	if !ok {
		return nil
	}
	var out []routeEntry
	for routePath, rawOps := range paths {
		ops, ok := rawOps.(map[string]any)
		if !ok {
			continue
		}
		for method, rawOp := range ops {
			ml := strings.ToLower(method)
			if !validHTTPMethods[ml] {
				continue
			}
			summary := ""
			if opMap, ok := rawOp.(map[string]any); ok {
				if s, ok := opMap["summary"].(string); ok {
					summary = s
				}
			}
			out = append(out, routeEntry{
				Method:  strings.ToUpper(ml),
				Path:    routePath,
				Source:  "OpenAPI",
				Summary: summary,
			})
		}
	}
	return out
}

func parseGoRoutes(raw, file string) []routeEntry {
	var out []routeEntry
	src := path.Base(file)
	for _, m := range goHandleFuncRe.FindAllStringSubmatch(raw, -1) {
		method := m[2]
		routePath := m[3]
		if method == "" {
			method = "ANY"
		}
		out = append(out, routeEntry{Method: method, Path: routePath, Source: src})
	}
	for _, m := range goRouterRe.FindAllStringSubmatch(raw, -1) {
		out = append(out, routeEntry{Method: strings.ToUpper(m[1]), Path: m[2], Source: src})
	}
	return out
}

func parseJSRoutes(raw, file string) []routeEntry {
	var out []routeEntry
	src := path.Base(file)
	for _, m := range jsRouteRe.FindAllStringSubmatch(raw, -1) {
		method := strings.ToUpper(m[1])
		if method == "ALL" {
			method = "ANY"
		}
		out = append(out, routeEntry{Method: method, Path: m[2], Source: src})
	}
	return out
}

func parsePythonRoutes(raw, file string) []routeEntry {
	var out []routeEntry
	src := path.Base(file)
	for _, m := range pyRouteRe.FindAllStringSubmatch(raw, -1) {
		kind := strings.ToLower(m[1])
		routePath := m[2]
		args := m[3]
		summary := ""
		if sm := pySummaryRe.FindStringSubmatch(args); sm != nil {
			summary = sm[1]
		}
		if kind == "route" {
			if mm := pyMethodsRe.FindStringSubmatch(args); mm != nil {
				for _, part := range strings.Split(mm[1], ",") {
					meth := strings.Trim(strings.TrimSpace(part), `"'`)
					if validHTTPMethods[strings.ToLower(meth)] {
						out = append(out, routeEntry{Method: strings.ToUpper(meth), Path: routePath, Source: src, Summary: summary})
					}
				}
				continue
			}
			out = append(out, routeEntry{Method: "GET", Path: routePath, Source: src, Summary: summary})
			continue
		}
		out = append(out, routeEntry{Method: strings.ToUpper(kind), Path: routePath, Source: src, Summary: summary})
	}
	return out
}

func isNextAppRoute(rel string) bool {
	if !strings.HasPrefix(rel, "app/") && !strings.HasPrefix(rel, "src/app/") {
		return false
	}
	base := path.Base(rel)
	switch base {
	case "route.ts", "route.js", "route.tsx", "route.jsx", "route.mjs":
		return true
	}
	return false
}

func nextRoutePath(rel string) string {
	p := strings.TrimPrefix(rel, "src/")
	p = strings.TrimPrefix(p, "app")
	p = path.Dir(p)
	var parts []string
	for _, seg := range strings.Split(p, "/") {
		if seg == "" || seg == "." {
			continue
		}
		// Drop Next.js route groups like (marketing).
		if strings.HasPrefix(seg, "(") && strings.HasSuffix(seg, ")") {
			continue
		}
		parts = append(parts, seg)
	}
	if len(parts) == 0 {
		return "/"
	}
	return "/" + strings.Join(parts, "/")
}

func isNextPagesAPI(rel string) bool {
	if !strings.HasPrefix(rel, "pages/api/") && !strings.HasPrefix(rel, "src/pages/api/") {
		return false
	}
	ext := path.Ext(rel)
	return ext == ".ts" || ext == ".js" || ext == ".tsx" || ext == ".jsx" || ext == ".mjs"
}

func nextPagesAPIPath(rel string) string {
	p := strings.TrimPrefix(rel, "src/")
	p = strings.TrimPrefix(p, "pages")
	p = strings.TrimSuffix(p, path.Ext(p))
	p = strings.TrimSuffix(p, "/index")
	if p == "" {
		return "/api"
	}
	return p
}

func isTestFile(rel string) bool {
	lower := strings.ToLower(path.Base(rel))
	return strings.HasSuffix(lower, "_test.go") ||
		strings.Contains(lower, ".test.") ||
		strings.Contains(lower, ".spec.") ||
		strings.HasPrefix(lower, "test_") && strings.HasSuffix(lower, ".py")
}

func methodRank(m string) int {
	switch m {
	case "GET":
		return 1
	case "POST":
		return 2
	case "PUT":
		return 3
	case "PATCH":
		return 4
	case "DELETE":
		return 5
	case "HEAD":
		return 6
	case "OPTIONS":
		return 7
	default:
		return 8
	}
}
