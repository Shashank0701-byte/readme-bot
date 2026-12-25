package plugins

import (
	"fmt"
	"net/url"
	"strings"
)

type badgesPlugin struct{}

func (badgesPlugin) Name() string { return "badges" }

func (badgesPlugin) Render(ctx Context) (string, bool, error) {
	var badges []string
	slug := ctx.Repo.Git.RepoSlug

	if slug != "" {
		for _, wf := range ctx.Repo.Workflows {
			label := wf.Name
			badges = append(badges, fmt.Sprintf("[![%s](https://github.com/%s/actions/workflows/%s/badge.svg)](https://github.com/%s/actions/workflows/%s)",
				label, slug, wf.File, slug, wf.File))
		}
	}

	if ctx.Repo.Git.LatestTag != "" {
		tagEsc := shieldEscape(ctx.Repo.Git.LatestTag)
		if slug != "" {
			badges = append(badges, fmt.Sprintf("[![Release](https://img.shields.io/badge/release-%s-blue)](https://github.com/%s/releases/tag/%s)",
				tagEsc, slug, url.PathEscape(ctx.Repo.Git.LatestTag)))
		} else {
			badges = append(badges, fmt.Sprintf("![Release](https://img.shields.io/badge/release-%s-blue)", tagEsc))
		}
	}

	if ctx.Repo.License != "" && ctx.Repo.License != "Custom" {
		licEsc := shieldEscape(ctx.Repo.License)
		badges = append(badges, fmt.Sprintf("[![License: %s](https://img.shields.io/badge/license-%s-green)](LICENSE)",
			ctx.Repo.License, licEsc))
	}

	if goInfo := parseGoMod(ctx.Repo); goInfo != nil && goInfo.GoVersion != "" {
		badges = append(badges, fmt.Sprintf("![Go](https://img.shields.io/badge/Go-%s-00ADD8?logo=go&logoColor=white)", shieldEscape(goInfo.GoVersion)))
	}
	if nodeInfo := parseNode(ctx.Repo); nodeInfo != nil && nodeInfo.NodeEngine != "" {
		badges = append(badges, fmt.Sprintf("![Node](https://img.shields.io/badge/Node-%s-339933?logo=node.js&logoColor=white)", shieldEscape(nodeInfo.NodeEngine)))
	}
	if pyInfo := parsePython(ctx.Repo); pyInfo != nil && pyInfo.RequiresPython != "" {
		badges = append(badges, fmt.Sprintf("![Python](https://img.shields.io/badge/Python-%s-3776AB?logo=python&logoColor=white)", shieldEscape(pyInfo.RequiresPython)))
	}
	if rsInfo := parseRust(ctx.Repo); rsInfo != nil && rsInfo.Edition != "" {
		badges = append(badges, fmt.Sprintf("![Rust](https://img.shields.io/badge/Rust-edition_%s-000000?logo=rust&logoColor=white)", shieldEscape(rsInfo.Edition)))
	}

	if len(badges) == 0 {
		return "", true, nil
	}
	return strings.Join(badges, " "), true, nil
}

func shieldEscape(s string) string {
	s = strings.TrimSpace(s)
	s = strings.ReplaceAll(s, "-", "--")
	s = strings.ReplaceAll(s, "_", "__")
	s = strings.ReplaceAll(s, " ", "_")
	return url.PathEscape(s)
}
