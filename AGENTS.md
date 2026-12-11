# AGENTS.md

Instructions for AI coding agents working in this repository.

## Project in one line

**OrbitalCode** is a from-scratch, provider-agnostic agentic coding harness written in Go — a small Claude Code / Codex-style CLI that talks to an LLM, executes local tools, and loops until the task is done.

## Documentation guide

Read this file first. Other project docs serve specific roles:

- [ARCHITECTURE.md](ARCHITECTURE.md) — **current architecture** (package layout, execution flow, components, and current constraints).
- [ROADMAP.md](ROADMAP.md) — **past implemented features** and **planned future changes**.
- [PLAN.md](PLAN.md) — planning notes for the **next feature** (currently empty when no feature is being planned).
- [CONTEXT.md](CONTEXT.md) — current project status, design decisions, and known rough edges.

When documentation disagrees with the code, the code wins for facts about current behavior.

## Quick commands

```bash
# build (from repo root)
go build ./...

# run the agent (interactive REPL)
go run ./cmd

# vet / format
go vet ./...            # currently clean; keep it that way
gofmt -d <file>         # inspect real formatting diffs
```

> Line endings: `HEAD` currently stores **LF**, but working-tree files have drifted to CRLF at least once. Do not mass-convert line endings as a drive-by change — check with `git diff --ignore-cr-at-eol` to separate real edits from `\r` churn, and settle the policy with a `.gitattributes` before committing a whole-file rewrite.

There is no Makefile, linter config, or CI. Do not invent commands that assume them. There are also no tests: `go test ./...` passes vacuously.

## Repository layout

```
cmd/main.go              entrypoint: load config, build OpenAI-compatible client, register tools, run REPL
internal/config/         env loading (.env via godotenv) -> Config{BaseURL, APIKey, Model}
internal/agent/          the agent loop (LLM call <-> tool execution) and conversation state
internal/tool/           tool registry type + one file per tool (read_file.go, write_file.go)
docs/architecture/       design notes taken from Claude Code's published docs
ARCHITECTURE.md          current architecture with diagrams
ROADMAP.md               implemented features and planned future changes
PLAN.md                  next feature plan (empty when none is active)
CONTEXT.md               project status, decisions, gaps, next steps
```

Planned but **not yet present**: `internal/provider/` (LLM abstraction), `internal/cli/` (flag parsing, event rendering), a `Budget` type, and an event stream.

## Architecture rules to preserve

1. **Provider-agnostic core.** The target is a `Provider` interface with `complete(ctx, request) -> response`. Today `internal/agent` calls `*openai.Client` directly, and `tool.ToOpenAITool` leaks the SDK type into `internal/tool` — that conversion belongs in a provider adapter when one exists. When adding a provider abstraction, keep `agent` depending on the interface, not on `go-openai`.
2. **Tools are self-describing.** Every tool is a `tool.ToolDefinition`: `Name`, `Description`, `Parameters` (JSON Schema), `Execute`. The schema sent to the model and the Go implementation live in the same value for a reason — never add one without the other.
3. **Tool output is text in, text out.** `Execute(args json.RawMessage) (string, error)`; errors are returned to the model as text, not fatal. Only `Execute` failures inside `Run` are wrapped and fed back to the loop.
4. **Two nested loops.** Outer REPL reads user input; inner agentic loop calls the model and executes tool calls until the model replies with no tool calls. Preserve this shape.
5. **Context everywhere.** `Run` takes a `context.Context`; new blocking work must accept it so `Ctrl-C` / cancellation can propagate.
6. **Conversation is append-only.** `Agent.messages` is the transcript. Append the assistant tool-call message *before* appending corresponding `role: tool` results, and keep `ToolCallID` matched — OpenAI-compatible APIs reject mismatched or out-of-order tool messages.
7. **No global state.** Tools are package-level values passed in explicitly (see `cmd/main.go`). Config comes from `config.Load()`.

## Adding a new tool

Follow `internal/tool/write_file.go` exactly:

1. New file `internal/tool/<name>.go` in `package tool`.
2. Declare `var <Name>Tool = ToolDefinition{...}` with a specific description (the model reads it), a `jsonschema.Definition` for parameters with `Required` set, and an `Execute` closure.
3. Unmarshal args into a local anonymous struct with `json` tags; wrap failures as `invalid arguments: %w`.
4. Create parent dirs only when a path implies them; return a short human/model-readable success string including a fact (bytes written, line count, exit code).
5. Register it in the slice in `cmd/main.go`.
6. Tools that mutate the filesystem or run anything must be explicit about side effects in `Description`.

Planned tools from the roadmap: `edit_file`, `list_dir`, `grep`, `glob`, `run_shell` (**must** require confirmation before executing), `webfetch`.

## Config and secrets

- Env vars: `GROQ_API_KEY` (required), `MODEL` (default `openai/gpt-oss-120b`), `GROQ_BASE_URL` (default `https://api.groq.com/openai/v1`).
- `.env` is loaded from the working directory if present; the program also works with real environment variables.
- `.env` is git-ignored and untracked. It holds the real key — never re-add it, and never print `cfg.APIKey` in logs, errors, or test fixtures.
- Error messages must name the missing variable, not echo its value.

## Code style

- Standard `gofmt`; tabs for indentation, Go naming (`ReadFileTool`, not `readFileTool`).
- Wrapped errors with `%w`; agent-facing strings are plain English and safe to show the model.
- Keep packages small and single-purpose. `internal/agent` owns orchestration only — no file I/O, no HTTP.
- No new dependencies without need. Current deps are `sashabaranov/go-openai` (client) and `joho/godotenv`. The OpenAI SDK is used as a *transport* for OpenAI-compatible endpoints (Groq), not as a design constraint.

## Working agreement for agents

- **Do not commit** scratch or demo artifacts. `index.html` (a calculator demo) and uncommitted `cmd/main.go` edits are local experiments; leave them alone unless the task is about them.
- **Small, reviewable commits** with conventional prefixes (`feat:`, `fix:`, `chore:`, `docs:`), matching existing history.
- **Keep naming consistent:** the module is `github.com/distroaryan/orbitalcode`; the product and binary are **OrbitalCode** / `orbitalcode`. Project config is `.orbitalcode/`. Do not rename the module or move `internal/*` to a new import path as a drive-by change; the repository folder name is independent of the module path.
- If you change behavior described in `ARCHITECTURE.md`, update that file and `CONTEXT.md` in the same change.
- Do not claim streaming, budgets, cancellation, or confirmation prompts work until they are actually implemented — they are **not** implemented today.
- When you finish, report: what changed, how you verified it (`go build`, `go vet`, manual REPL run), and any spec gaps you left behind.

## Pull request descriptions

Follow this structure and rules for every GitHub PR:

- **Concise, concrete points only** — no verbose prose.
- **No tables** in PR descriptions (use bullet lists instead).
- **Do not delete the `dev` branch** when merging PRs from `dev`.

Template:

```markdown
## Changes & Why
- **<Change> (`<file>`):** <What problem it solves / why it was made.>

## Before vs After

### Before
- <Previous behavior or limitation.>

### After
- <New behavior after this PR.>
```

## Definition of done

1. `go build ./...` passes.
2. `go vet ./...` reports no new findings (currently clean).
3. Your own changes are `gofmt`-clean when checked with `gofmt -d` (ignore `\r`-only diffs).
4. The agent still starts (`go run ./cmd`) and, with a valid `GROQ_API_KEY`, completes a basic prompt.
5. Docs touched by the change are updated.
