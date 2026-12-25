package toml

import "testing"

func TestParsePyprojectAndCargo(t *testing.T) {
	py := `
[project]
name = "demo-app"
version = "1.2.3"
requires-python = ">=3.11" # inline comment

[project.scripts]
demo = "demo_app.cli:main"
`
	doc := Parse(py)
	if got := doc.String("project", "name"); got != "demo-app" {
		t.Fatalf("name = %q", got)
	}
	if got := doc.String("project", "requires-python"); got != ">=3.11" {
		t.Fatalf("requires-python = %q", got)
	}
	scripts := doc.Table("project.scripts")
	if scripts["demo"] != "demo_app.cli:main" {
		t.Fatalf("scripts = %#v", scripts)
	}

	cargo := `
[package]
name = "my-crate"
edition = "2021"
version = "0.4.0"

[workspace]
members = [
  "crates/core",
  "crates/cli",
]

[[bin]]
name = "my-cli"
path = "src/main.rs"
`
	cdoc := Parse(cargo)
	members := cdoc.StringSlice("workspace", "members")
	if len(members) != 2 || members[0] != "crates/core" || members[1] != "crates/cli" {
		t.Fatalf("members = %v", members)
	}
	if len(cdoc.Arrays["bin"]) != 1 || cdoc.Arrays["bin"][0]["name"] != "my-cli" {
		t.Fatalf("bin = %#v", cdoc.Arrays["bin"])
	}
}
