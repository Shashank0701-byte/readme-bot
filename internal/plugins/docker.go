package plugins

import (
	"fmt"
	"sort"
	"strings"

	"github.com/Shashank0701-byte/readme-bot/internal/config"
	"github.com/Shashank0701-byte/readme-bot/internal/scan"
)

type dockerPlugin struct{}

func (dockerPlugin) Name() string { return "docker" }

type dockerInfo struct {
	BaseImages []string
	Ports      []string
	Services   []composeService
	HasCompose bool
}

type composeService struct {
	Name  string
	Image string
	Ports []string
}

func (dockerPlugin) Render(ctx Context) (string, bool, error) {
	info := parseDocker(ctx.Repo)
	if info == nil {
		return "", false, nil
	}
	var b strings.Builder
	if len(info.BaseImages) > 0 {
		fmt.Fprintf(&b, "**Dockerfile base image(s):** `%s`\n", strings.Join(info.BaseImages, "`, `"))
	}
	if len(info.Ports) > 0 {
		fmt.Fprintf(&b, "**Exposed port(s):** `%s`\n", strings.Join(info.Ports, "`, `"))
	}
	if len(info.Services) > 0 {
		if b.Len() > 0 {
			b.WriteString("\n")
		}
		b.WriteString("| Service | Image / Build | Ports |\n")
		b.WriteString("| :--- | :--- | :--- |\n")
		for _, svc := range info.Services {
			img := svc.Image
			if img == "" {
				img = "_local build_"
			} else {
				img = "`" + escapeTableCell(img) + "`"
			}
			ports := "â€”"
			if len(svc.Ports) > 0 {
				ports = "`" + escapeTableCell(strings.Join(svc.Ports, ", ")) + "`"
			}
			fmt.Fprintf(&b, "| `%s` | %s | %s |\n", svc.Name, img, ports)
		}
	}
	return strings.TrimRight(b.String(), "\n"), true, nil
}

func parseDocker(repo *scan.Repo) *dockerInfo {
	hasDF := repo.HasFile("Dockerfile")
	composeFile := ""
	for _, c := range []string{"docker-compose.yml", "docker-compose.yaml", "compose.yml", "compose.yaml"} {
		if repo.HasFile(c) {
			composeFile = c
			break
		}
	}
	if !hasDF && composeFile == "" {
		return nil
	}
	info := &dockerInfo{HasCompose: composeFile != ""}

	if hasDF {
		if raw, ok := repo.ReadFile("Dockerfile"); ok {
			raw = strings.ReplaceAll(raw, "\r\n", "\n")
			seenImg := map[string]bool{}
			seenPort := map[string]bool{}
			for _, line := range strings.Split(raw, "\n") {
				trimmed := strings.TrimSpace(line)
				upper := strings.ToUpper(trimmed)
				if strings.HasPrefix(upper, "FROM ") {
					fields := strings.Fields(trimmed)
					if len(fields) >= 2 && fields[1] != "" && !seenImg[fields[1]] {
						seenImg[fields[1]] = true
						info.BaseImages = append(info.BaseImages, fields[1])
					}
				} else if strings.HasPrefix(upper, "EXPOSE ") {
					for _, p := range strings.Fields(trimmed)[1:] {
						if !seenPort[p] {
							seenPort[p] = true
							info.Ports = append(info.Ports, p)
						}
					}
				}
			}
		}
	}

	if composeFile != "" {
		if raw, ok := repo.ReadFile(composeFile); ok {
			if m, err := config.ParseYAMLMap(raw); err == nil {
				if svcs, ok := m["services"].(map[string]any); ok {
					names := make([]string, 0, len(svcs))
					for n := range svcs {
						names = append(names, n)
					}
					sort.Strings(names)
					for _, n := range names {
						svcMap, ok := svcs[n].(map[string]any)
						if !ok {
							continue
						}
						svc := composeService{Name: n}
						if img, ok := svcMap["image"].(string); ok {
							svc.Image = img
						}
						if ports, ok := svcMap["ports"].([]any); ok {
							for _, p := range ports {
								if ps, ok := p.(string); ok {
									svc.Ports = append(svc.Ports, ps)
								}
							}
						}
						info.Services = append(info.Services, svc)
					}
				}
			}
		}
	}
	return info
}
