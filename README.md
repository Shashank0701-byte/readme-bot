# readme-bot

<!-- readme-bot:start:badges -->

[![CI](https://github.com/Shashank0701-byte/readme-bot/actions/workflows/ci.yml/badge.svg)](https://github.com/Shashank0701-byte/readme-bot/actions/workflows/ci.yml) [![readme-bot](https://github.com/Shashank0701-byte/readme-bot/actions/workflows/readme-bot.yml/badge.svg)](https://github.com/Shashank0701-byte/readme-bot/actions/workflows/readme-bot.yml) [![License: MIT](https://img.shields.io/badge/license-MIT-green)](LICENSE) ![Go](https://img.shields.io/badge/Go-1.26-00ADD8?logo=go&logoColor=white)

<!-- readme-bot:end:badges -->

A universal, **zero-LLM**, deterministic README updater written in Go with zero external dependencies. You keep control of the human-written intro and prose — `readme-bot` strictly maintains content between `<!-- readme-bot:start:* -->` and `<!-- readme-bot:end:* -->` markers.

Built to work cleanly across direct-push repos, protected default branches, and multi-stage promotion flows (`feat/* -> staging -> main`).

## Table of Contents

<!-- readme-bot:start:toc -->

- [Why Zero-LLM?](#why-zero-llm)
- [Tech Stack](#tech-stack)
- [Modules](#modules)
- [Project Structure](#project-structure)
- [Languages](#languages)
- [Quick Start](#quick-start)
  - [Local CLI](#local-cli)
  - [GitHub Action](#github-action)
- [Workflow Modes](#workflow-modes)
- [Available Marker Sections](#available-marker-sections)
- [Commands & Scripts](#commands--scripts)
- [CLI Reference](#cli-reference)
- [Recent Changes](#recent-changes)
  - [Features](#features)
- [License](#license)

<!-- readme-bot:end:toc -->

## Why Zero-LLM?

- **Deterministic & idempotent:** same repo state always produces the exact same Markdown.
- **Fast & free:** single static Go binary with zero API keys, zero tokens, zero rate limits.
- **Safe by default:** never rewrites an existing README without markers unless you explicitly opt in.
- **Branch-aware:** supports direct commits, single rolling PRs, and `feat/* -> staging -> main` promotion pipelines without drift or merge conflicts.

## Tech Stack

<!-- readme-bot:start:stack -->

- Go `1.26`
- Makefile
- GitHub Actions (2 workflows)
- License: `MIT`

<!-- readme-bot:end:stack -->

## Modules

<!-- readme-bot:start:modules -->

| Module | Description | Source |
| :--- | :--- | :--- |
| `internal/cli` | Implements the readme-bot command-line interface (init, run, check, lint, sync). | `Go` |
| `internal/config` | Loads, validates, and serializes .readme-bot.yml configuration. | `Go` |
| `internal/engine` | Orchestrates repository scanning, plugin rendering, and idempotent README updates. | `Go` |
| `internal/github` | Provides a zero-dependency GitHub REST API client for branch protection and PRs. | `Go` |
| `internal/lint` | Checks human-written README content for broken links, deleted repository paths, removed scripts/targets, and dropped env vars. | `Go` |
| `internal/markers` | Parses and replaces HTML comment marker blocks while preserving line endings. | `Go` |
| `internal/plugins` | Provides deterministic, zero-LLM extractors and Markdown section renderers. | `Go` |
| `internal/scan` | Walks repositories respecting .gitignore and collects language, license, workflow, and git metadata. | `Go` |
| `internal/summary` | Formats run and lint outcomes for GitHub Actions step summaries ($GITHUB_STEP_SUMMARY). | `Go` |
| `internal/toml` | Implements a focused TOML parser for pyproject.toml and Cargo.toml manifests. | `Go` |
| `internal/workflow` | Implements branch-aware sync modes (direct, rolling-pr, promotion-aware) and loop protection. | `Go` |

<!-- readme-bot:end:modules -->

## Project Structure

<!-- readme-bot:start:structure -->

```text
.
├── .github/
│   └── workflows/
│       ├── ci.yml
│       └── readme-bot.yml
├── cmd/
│   └── readme-bot/
│       └── main.go
├── internal/
│   ├── cli/
│   │   ├── cli.go
│   │   └── cli_test.go
│   ├── config/
│   │   ├── config.go
│   │   ├── config_test.go
│   │   └── yaml.go
│   ├── engine/
│   │   ├── engine.go
│   │   └── engine_test.go
│   ├── github/
│   │   └── client.go
│   ├── lint/
│   │   ├── lint.go
│   │   └── lint_test.go
│   ├── markers/
│   │   ├── markers.go
│   │   └── markers_test.go
│   ├── plugins/
│   │   ├── badges.go
│   │   ├── changelog.go
│   │   ├── cli.go
│   │   ├── docker.go
│   │   ├── env.go
│   │   ├── gomod.go
│   │   ├── languages.go
│   │   ├── makefile.go
│   │   ├── modules.go
│   │   ├── modules_test.go
│   │   ├── node.go
│   │   ├── plugin.go
│   │   ├── plugins_test.go
│   │   ├── project.go
│   │   ├── python.go
│   │   ├── routes.go
│   │   ├── rust.go
│   │   ├── surfaces_test.go
│   │   ├── toc.go
│   │   └── tree.go
│   ├── scan/
│   │   ├── git.go
│   │   ├── ignore.go
│   │   ├── ignore_test.go
│   │   └── scan.go
│   ├── summary/
│   │   ├── summary.go
│   │   └── summary_test.go
│   ├── toml/
│   │   ├── toml.go
│   │   └── toml_test.go
│   └── workflow/
│       ├── detect.go
│       ├── gitops.go
│       ├── sync.go
│       └── workflow_test.go
├── .gitignore
├── .readme-bot.yml
├── action.yml
├── go.mod
├── LICENSE
├── Makefile
└── README.md
```

<!-- readme-bot:end:structure -->

## Languages

<!-- readme-bot:start:languages -->

| Language | Files | Size | Share |
| :--- | ---: | ---: | :--- |
| Go | 45 | 206.6 KB | `██████████` 99.7% |
| Makefile | 1 | 627 B | `█░░░░░░░░░` 0.3% |

<!-- readme-bot:end:languages -->

## Quick Start

### Local CLI

```bash
go build -o bin/readme-bot ./cmd/readme-bot

# Inspect repo and generate .readme-bot.yml
./bin/readme-bot init

# Preview updates without touching README.md
./bin/readme-bot run --dry-run

# Update README.md marker sections in place
./bin/readme-bot run

# Fail with diff if README.md is stale (ideal for CI)
./bin/readme-bot check

# Lint human-written prose for broken links, stale paths, and removed scripts/env vars
./bin/readme-bot lint --strict
```

### GitHub Action

Drop `.github/workflows/readme-bot.yml` into any repo:

```yaml
name: readme-bot

on:
  push:
    branches: [main, staging]
    paths-ignore:
      - "README.md"
  pull_request:
    branches: [main, staging]

permissions:
  contents: write
  pull-requests: write

jobs:
  sync:
    runs-on: ubuntu-latest
    steps:
      - uses: actions/checkout@v4
        with:
          fetch-depth: 0
          ref: ${{ github.event_name == 'pull_request' && github.head_ref || github.ref_name }}
      - uses: Shashank0701-byte/readme-bot@main
        with:
          token: ${{ secrets.GITHUB_TOKEN }}
```

## Workflow Modes

Configure `mode` in `.readme-bot.yml` (or let `auto` detect it):

| Mode | Behavior |
| :--- | :--- |
| `auto` | Detects `pull_request`, integration branch (`staging`/`develop`), and GitHub branch protection automatically. |
| `direct` | Commits updated README straight to the default branch (with bot-actor and `[skip ci]` loop protection). |
| `rolling-pr` | Maintains one single PR branch (`chore/readme-bot`) — updates in place and auto-closes when drift disappears. |
| `promotion-aware` | For `feat/* -> staging -> main`: checks PRs targeting `staging`/`main` (or commits straight to non-fork PR branches when `auto_commit_pr: true`). On direct hotfixes to `main`, opens a rolling PR targeting `staging` (or back-syncs both). |
| `check-only` | Never writes or pushes; exits `1` with a unified diff if any marker section is stale. |

## Available Marker Sections

| Section | Aliases | Source |
| :--- | :--- | :--- |
| `badges` | — | `.github/workflows/*.yml`, `LICENSE`, latest git tag, runtime versions |
| `toc` | — | Headings in `README.md` (ignores code fences and self-references) |
| `structure` | `tree` | `.gitignore`-aware directory tree (supports inline `depth=N`) |
| `languages` | `langs` | Byte/file breakdown by extension with bar chart |
| `stack` | — | Auto-detected ecosystems, managers, Docker, CI, license |
| `modules` | `packages`, `pkgs` | 1-line module/package descriptions from Go/Python/JS/Rust docs & sub-READMEs |
| `routes` | `endpoints`, `api` | OpenAPI/Swagger, Next.js App Router & Pages API, Express/Fastify/Hono, FastAPI/Flask, Go `net/http`/`gin`/`chi` |
| `cli` | `flags`, `usage` | Subcommands and flags from Go `flag`/`cobra`, Python `argparse`/`click`, and Node `commander` |
| `scripts` | `commands` | Unified table from `Makefile`, `package.json`, `pyproject.toml`, `go.mod`, `Cargo.toml` |
| `node` | — | `package.json` + lockfile detection (`npm`/`pnpm`/`yarn`/`bun`) |
| `python` | — | `pyproject.toml` (`uv`/`poetry`/`pipenv`/`pip`) |
| `go` | — | `go.mod` + `cmd/*` binaries |
| `rust` | — | `Cargo.toml` + workspace members + features + binaries |
| `docker` | — | `Dockerfile` (`FROM`, `EXPOSE`) + `docker-compose.yml` services/ports |
| `env` | `envs` | `.env.example` / `.env.sample` / `.env.template` variable table |
| `makefile` | `make` | Self-documented `target: ## description` targets |
| `changelog` | `recent_changes`, `changes` | Conventional commits grouped since latest git tag |

## Commands & Scripts

<!-- readme-bot:start:scripts -->

| Command | Description | Source |
| :--- | :--- | :--- |
| `make build` | Build the readme-bot CLI binary | `Makefile` |
| `make test` | Run all unit tests | `Makefile` |
| `make vet` | Run go vet across all packages | `Makefile` |
| `make init` | Scan the repo and write .readme-bot.yml | `Makefile` |
| `make run` | Update README.md marker sections in place | `Makefile` |
| `make check` | Fail if README.md marker sections are out of date | `Makefile` |
| `make lint` | Check human-written README prose for stale references | `Makefile` |
| `make clean` | Remove built binaries | `Makefile` |
| `go run ./cmd/readme-bot` | Run readme-bot binary | `go.mod` |

<!-- readme-bot:end:scripts -->

## CLI Reference

<!-- readme-bot:start:cli -->

| Command | Flag | Type | Default | Description |
| :--- | :--- | :--- | :--- | :--- |
| `check` | `--config` | `string` | — | Path to .readme-bot.yml |
| `check` | `--root` | `string` | `.` | Repository root directory |
| `check` | `--strict` | `bool` | `false` | Fail if no markers are found |
| `check` | `--strict-lint` | `bool` | `false` | Fail on stale references in human-written README prose |
| `init` | `--apply` | `bool` | `false` | Insert starter markers into README.md (always creates README.md if missing) |
| `init` | `--force` | `bool` | `false` | Overwrite existing .readme-bot.yml |
| `init` | `--integration` | `string` | — | Integration branch name (e.g. staging) |
| `init` | `--mode` | `string` | `auto` | Workflow mode (auto\|direct\|rolling-pr\|promotion-aware\|check-only) |
| `init` | `--root` | `string` | `.` | Repository root directory |
| `lint` | `--before` | `string` | — | Optional git ref to detect removed .env.example vars |
| `lint` | `--config` | `string` | — | Path to .readme-bot.yml |
| `lint` | `--root` | `string` | `.` | Repository root directory |
| `lint` | `--strict` | `bool` | `false` | Exit 1 when stale references are found |
| `run` | `--config` | `string` | — | Path to .readme-bot.yml |
| `run` | `--create` | `bool` | `false` | Create starter README if missing |
| `run` | `--dry-run` | `bool` | `false` | Print diff without modifying README |
| `run` | `--root` | `string` | `.` | Repository root directory |
| `sync` | `--auto-commit-pr` | `bool` | `false` | Commit updated README directly to non-fork PR branches |
| `sync` | `--config` | `string` | — | Path to .readme-bot.yml |
| `sync` | `--dry-run` | `bool` | `false` | Plan action without committing, pushing, or opening PRs |
| `sync` | `--mode` | `string` | — | Override workflow mode |
| `sync` | `--no-lint` | `bool` | `false` | Disable stale-reference linting during sync |
| `sync` | `--onboard` | `bool` | `false` | Open one-time onboarding PR when README has no markers |
| `sync` | `--root` | `string` | `.` | Repository root directory |
| `sync` | `--strict-lint` | `bool` | `false` | Fail sync when stale references are found in human prose |

<!-- readme-bot:end:cli -->

## Recent Changes

<!-- readme-bot:start:changelog -->

### Features

- full promotion-aware flow for feat/* -> staging -> main (`ae2c878`)
- stale README catch-up on every push to main (`266c0f9`)
- add routes and cli surface extractor plugins (`6b6d26b`)
- add stale-reference linter, modules plugin, and step summaries (`86bbdb7`)
- initial readme-bot CLI and GitHub Action (`a27edad`)

<!-- readme-bot:end:changelog -->

## License

MIT — see [LICENSE](LICENSE).
