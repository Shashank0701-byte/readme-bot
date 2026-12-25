package plugins

import (
	"fmt"
	"path"
	"sort"
	"strconv"
	"strings"
)

type treePlugin struct{}

func (treePlugin) Name() string { return "structure" }

type treeNode struct {
	name     string
	isDir    bool
	children map[string]*treeNode
}

func (treePlugin) Render(ctx Context) (string, bool, error) {
	if len(ctx.Repo.Files) == 0 {
		return "", false, nil
	}
	maxDepth := ctx.Config.Tree.Depth
	if maxDepth <= 0 {
		maxDepth = 3
	}
	if dStr, ok := ctx.Attrs["depth"]; ok {
		if d, err := strconv.Atoi(dStr); err == nil && d >= 1 && d <= 10 {
			maxDepth = d
		}
	}
	maxEntries := ctx.Config.Tree.MaxEntriesPerDir
	if maxEntries <= 0 {
		maxEntries = 30
	}

	root := &treeNode{name: ".", isDir: true, children: map[string]*treeNode{}}
	for _, f := range ctx.Repo.Files {
		parts := strings.Split(f.Path, "/")
		if len(parts) > maxDepth {
			// Ensure parent dir exists so depth cap still shows directories cleanly.
			cur := root
			for i := 0; i < maxDepth; i++ {
				part := parts[i]
				child, ok := cur.children[part]
				if !ok {
					child = &treeNode{name: part, isDir: true, children: map[string]*treeNode{}}
					cur.children[part] = child
				}
				cur = child
			}
			continue
		}
		cur := root
		for i, part := range parts {
			isDir := f.IsDir || i < len(parts)-1
			child, ok := cur.children[part]
			if !ok {
				child = &treeNode{name: part, isDir: isDir, children: map[string]*treeNode{}}
				cur.children[part] = child
			} else if isDir {
				child.isDir = true
			}
			cur = child
		}
	}

	var b strings.Builder
	b.WriteString("```text\n")
	b.WriteString(".\n")
	renderTreeNode(&b, root, "", 0, maxDepth, maxEntries)
	b.WriteString("```")
	return b.String(), true, nil
}

func renderTreeNode(b *strings.Builder, node *treeNode, prefix string, depth, maxDepth, maxEntries int) {
	if depth >= maxDepth || len(node.children) == 0 {
		return
	}
	keys := make([]string, 0, len(node.children))
	for k := range node.children {
		keys = append(keys, k)
	}
	sort.Slice(keys, func(i, j int) bool {
		ci, cj := node.children[keys[i]], node.children[keys[j]]
		if ci.isDir != cj.isDir {
			return ci.isDir // directories first
		}
		return strings.ToLower(path.Base(ci.name)) < strings.ToLower(path.Base(cj.name))
	})

	truncated := 0
	if len(keys) > maxEntries {
		truncated = len(keys) - maxEntries
		keys = keys[:maxEntries]
	}

	for i, k := range keys {
		child := node.children[k]
		isLast := i == len(keys)-1 && truncated == 0
		connector := "├── "
		nextPrefix := prefix + "│   "
		if isLast {
			connector = "└── "
			nextPrefix = prefix + "    "
		}
		label := child.name
		if child.isDir {
			label += "/"
		}
		fmt.Fprintf(b, "%s%s%s\n", prefix, connector, label)
		if child.isDir {
			renderTreeNode(b, child, nextPrefix, depth+1, maxDepth, maxEntries)
		}
	}
	if truncated > 0 {
		fmt.Fprintf(b, "%s└── ... (%d more entries)\n", prefix, truncated)
	}
}
