# jsmon-cli

Go command-line client for [Jsmon](https://jsmon.sh): it submits JavaScript URL, domain, source-file
and URL-list scans to the Jsmon API and prints workspace data (URLs, secrets, recon, issues) as JSON.
Module `github.com/jsmonhq/jsmon-cli/v2`, Go 1.21 (`go.mod`), standard library only.

User-facing usage, flags and examples live in [README.md](README.md); read it before changing CLI
behaviour. This file covers what an agent needs to work on the code.

## Commands

| Task | Command |
| --- | --- |
| Install (released) | `go install github.com/jsmonhq/jsmon-cli/v2/cmd/jsmon@latest` |
| Build | `go build -o jsmon ./cmd/jsmon` |
| Format check | `gofmt -l .` (must print nothing) |
| Lint | `go vet ./...` |
| Test | `go test ./...` (no `_test.go` files exist yet; it reports `[no test files]`) |
| Run locally | `./jsmon -h -duc` |

- The built `jsmon` binary is git-ignored (`/jsmon*` in `.gitignore`).
- There is no Makefile, CI workflow, golangci-lint config or Markdown formatter in the repo.
- Running `./jsmon` with no arguments prints usage and exits 1; `-h` exits 0.
- Commands that hit the API need an API key and usually a workspace ID (see Gotchas).

## Structure

- `cmd/jsmon/main.go` — binary entry point; only calls `jsmoncli.Main()`.
- `main.go` (package `jsmoncli`) — all flag parsing, API key / workspace resolution, validation,
  `showUsage()` help text, and dispatch to `handlers`.
- `update.go` — `Version` constant, startup update check, `-up` self-update.
- `logo.go` — ASCII logo printed to stderr.
- `api/client.go` — `Client`, `NewClient`, `APIError`, request/response types and one method per
  Jsmon endpoint; `APIBaseURL` constant.
- `config/credentials.go` — `ReadCredentials()` for `~/.jsmon/credentials`.
- `handlers/` — one file per command (`url.go`, `domain.go`, `code.go`, `file.go`, `secrets.go`,
  `issues.go`, `reconnaissance.go`, `filter.go`, `reversesearch.go`, `count.go`, `jsurls.go`,
  `domains.go`, `filescans.go`, `workspace.go`, `workspaces.go`); `scan_submit.go` prints queued
  scan results; `colors.go` holds ANSI color constants.
- `docs/screenshots/` — images referenced by the README.

## Interfaces

The CLI is the only interface (no server, no library API beyond `jsmoncli.Main`). Flag groups,
as defined in `main.go`:

- Scans: `-u` URL, `-d` domain, `-cs`/`-code-scan` local source file, `-f` URL-list file.
  Scan options: `-depth`/`-scan-depth` (1–4, domain only), `-keywords`/`-scan-keywords`,
  `-extensions`/`-scan-extensions` (domain only), `-wafbypass`/`-waf-bypass`, `-runId`.
- Workspaces: `-cw`/`--create-workspace <name>`, `-workspaces`.
- Read data: `--urls`, `--domains`, `--files`, `-secrets`, `-recon`, `-rsearch`, `-filters`,
  `-issues`, `-count`. Most take a quoted `key=value` string, e.g. `-recon "field=emails page=1"`.
- Global: `-key`, `-wksp`, `-H "Name: value"` (repeatable), `-silent`, `-up`/`--update`,
  `-duc`/`--disable-update-check`, `-h`/`-help`.

Scans are asynchronous: the CLI prints the queued `runId` and `version`, which read commands
accept (`runId=`, `version=`) for run-scoped results.

## Dependencies

- Jsmon API at `https://api.jsmon.sh/api/v2` (`APIBaseURL` in `api/client.go`). The API key is
  sent in the `X-Jsmon-Key` header. `-H` headers are sent as HTTP headers on read and workspace
  calls, but scan calls put them in the request body (`headers` field) for Jsmon to use on the target.
- GitHub releases API (`api.github.com/repos/jsmonhq/jsmon-cli/releases/latest`) for update checks.
- The `go` toolchain at runtime, only for `-up` (it runs `go install …@latest`).
- No third-party Go modules; keep it that way unless there is a strong reason.

## Conventions

- New endpoint: add a method on `*api.Client` in `api/client.go` building the URL as
  `APIBaseURL + "/path?wkspId=..."`, setting `X-Jsmon-Key` and applying `c.Headers`.
- New command: add `handlers/<name>.go` with a `HandleX(workspaceID, apiKey string, headers
  map[string]string, ...)` function that calls `api.NewClient(apiKey, headers)`, then wire it
  into the dispatch chain in `main.go` and document it in `showUsage()` and `README.md`.
- Handlers print results with `json.MarshalIndent(..., "", "  ")` to stdout; errors go to stderr
  (wrapped in `ColorRed`/`ColorReset`) followed by `os.Exit(1)`.
- Detect bad keys with `err.(*api.APIError)` and `IsAuthError()`, and print the standard
  "API key is invalid or not configured…" message used by the other handlers.
- Logo, warnings and update notices go to stderr so stdout stays pipeable JSON.
- Wrap errors with `fmt.Errorf("...: %w", err)` in the `api` package.
- Never print or log the API key, and keep it out of URLs (it travels only in the header).
- Run `gofmt` and `go vet ./...` before committing.

## Gotchas

- `main.go` pulls `-H`, `--urls`, `--domains`, `--files`, `-secrets`, `-recon`, `-rsearch`,
  `-filters` and `-issues` (and their values) out of `os.Args` before `flag.Parse()`; a new flag
  of that kind must be handled in that pre-parse loop too, or its value stops `flag.Parse()` and
  later flags such as `-wksp` are silently ignored.
- API key order: `-key`, then `~/.jsmon/credentials` (first non-empty, non-`#` line), then
  `JSMON_API_KEY`.
- Workspace ID comes only from `-wksp` or `JSMON_WORKSPACE_ID`; the `-wksp` flag description in
  `main.go` mentions `~/.jsmon/credentials`, which is wrong.
- `Version` in `update.go` must match the latest release tag; the startup check compares them.
- Every run calls the GitHub API unless `-duc` is passed; use `-duc` when testing locally.
- `-up` and `-duc` are detected by scanning raw args before any other parsing.
- `-h` output comes from `showUsage()`, not the `flag` descriptions; update both when adding flags.
- `-extensions` values are checked against `allowedScanExtensions` in `main.go`.

## Last verified

`67b6ca5` (origin/main), 2026-12-12.
