# CONTEXT.md

Project context for humans and agents: what this is, where it stands, and what comes next.

## What this project is

**OrbitalCode** (Go module `github.com/distroaryan/orbitalcode`, binary `orbitalcode`) is a hand-built agentic coding harness in Go — the same category as Claude Code or Codex: a CLI that talks to an LLM, hands it a small set of local tools, and runs a loop until the model stops asking for tools.

Two goals drive the design:

1. **Provider-agnostic.** The model is reachable through any OpenAI-compatible endpoint. Today it runs against Groq (`api.groq.com/openai/v1`) with `openai/gpt-oss-120b`; the code should not care.
2. **Understandable internals.** Built from scratch, one layer at a time, rather than wrapping an existing SDK's agent framework. The learner-facing spec is [ARCHITECTURE.md](ARCHITECTURE.md), derived from Claude Code's public docs (see [docs/architecture/01_agentic_loops.md](docs/architecture/01_agentic_loops.md)).

## Current state (Phase 1, in progress)

What actually works today:

| Capability | Status |
|---|---|
| Config from env / `.env` (`GROQ_API_KEY`, `MODEL`, `GROQ_BASE_URL`) | Done |
| Chat completion against an OpenAI-compatible endpoint (Groq) | Done |
| Interactive REPL (`You:` prompt, `exit`/`quit`) | Done |
| Multi-step agentic loop: model → tool calls → results → model | Done |
| `read_file` tool | Done |
| `write_file` tool (creates parent dirs) | Done |
| System prompt describing the agent and its tool use | Done |

What the spec requires but does **not** exist yet (the full ordered list is in [ROADMAP.md](ROADMAP.md)):

- **Streaming** — output arrives as one blob per turn (`CreateChatCompletion`), not delta-by-delta.
- **`Ctrl-C` → cancel** — the loop ignores SIGINT; there is no signal handling, and `context.Background()` is never cancelled.
- **Budgets** — no `maxTurns` / `maxTokens` / `maxSeconds` / `maxUsd`, no per-model pricing, no `budget_exceeded` stop reason.
- **Event stream** — `AgentEvent` (text_delta, tool_call, tool_result, turn_end, run_end, error) is spec-only; the current code prints with `fmt.Printf`.
- **`Provider` interface** — `internal/agent` is coupled to `*openai.Client`.
- **Editing and search** — no `edit_file`, `grep`, `glob` or `list_dir`; whole-file `write_file` is the only way to change code.
- **Remaining core tools** — `edit_file`, `list_dir`, `grep`, `glob`, `run_shell` (with confirmation), `webfetch`.
- **Sessions** — no persistence, resume, fork or undo; every process start is a blank transcript.
- **Context management** — no token accounting, tool-output truncation or compaction; long runs fail at the provider limit.
- **Safety layers** — no permission engine and no OS sandbox; paths and shell (when added) are unguarded.
- **CLI ergonomics** — the spec's `orbitalcode run <task>` non-interactive form; today it is REPL-only, with no flags and no `--model`/`--tools` selection.
- **Tests** — none. `go test ./...` passes vacuously.

For the full capability inventory against OpenCode/Pi/Codex/Claude Code, see the coverage table in [ROADMAP.md](ROADMAP.md) and the survey in [PLAN.md](PLAN.md) §2.

## How a request flows today

```
cmd/main.go
  config.Load()                      -> BaseURL, APIKey, Model from env/.env
  openai.NewClientWithConfig(...)    -> OpenAI-compatible client pointed at Groq
  tools := []ToolDefinition{ReadFileTool, WriteFileTool}
  agent.New(client, model, getUserMessage, tools)
  agent.Run(context.Background())
        |
        |  outer loop: read line from stdin (bufio.Scanner)
        |    append {role: user}
        |  inner loop:
        |    client.CreateChatCompletion(messages, tools)
        |    if ToolCalls present:
        |      append assistant msg (carries ToolCallID)
        |      for each call: findTool -> Execute(json args)
        |      append one {role: tool, tool_call_id} per call
        |      continue inner loop
        |    else: append assistant msg, print "Assistant: ...", break
        v
      next user turn
```

Key types: `tool.ToolDefinition` (`Name`, `Description`, `Parameters jsonschema.Definition`, `Execute func(json.RawMessage) (string, error)`) and `agent.Agent` (client, model, input callback, tools, message history).

## Design decisions worth knowing

- **OpenAI SDK as transport, not architecture.** `sashabaranov/go-openai` is convenient for Groq's OpenAI-compatible API, but it is not meant to shape the core. `ARCHITECTURE.md` defines its own `Message`, `ContentBlock`, `CompletionRequest`/`Response`. Migrating to those types is the natural next refactor — the OpenAI types should end up isolated in one adapter package.
- **Tools carry their own schema.** Co-locating JSON Schema with the Go closure makes adding tools mechanical and keeps the model's view and the implementation in sync.
- **Tool errors are conversational.** A failed tool returns an error string that is fed back to the model as a `tool` message, so the model can recover. Only LLM call failures abort the run (and currently return out of `Run` entirely).
- **Input is injected, not hardcoded.** `getUserMessage func() (string, bool)` is passed into `agent.New`, which is what will later allow a non-interactive `run <task>` mode or a TUI without touching the loop.
- **No confirmation layer yet.** `write_file` executes immediately. The spec requires confirmation for `run_shell`; the `env: {cwd, confirm()}` hook from the spec does not exist, so nothing can be gated. This is a safety gap to close before adding shell execution or broader write access.
- **No path sandboxing.** `read_file`/`write_file` accept any relative or absolute path, including outside the repo. Fine while the operator is the only user; a real risk once the agent is run unattended.

## Known rough edges / inconsistencies

- **Naming:** resolved on 2026-11-23 — product and binary are **OrbitalCode** / `orbitalcode`, module is `github.com/distroaryan/orbitalcode`, project config will live in `.orbitalcode/`. The repository folder name is independent and may still change.
- **`index.html`** at the repo root is a standalone calculator demo, apparently produced by testing the agent's `write_file` tool. It is untracked and not part of the program.
- **`.env` is now ignored and untracked** (`git rm --cached .env` + [.gitignore](.gitignore)). If the key was ever committed, treat it as leaked and rotate it.
- **One tool call per result message ordering** is correct today (assistant message first, then all tool results), but there is no guard against a provider returning a tool call for an unknown tool name — handled as an error string, which is adequate.
- **`resp.Choices[0]`** is indexed without a length check; a provider returning zero choices panics.
- **`max_tokens`, temperature, timeouts** are unset; defaults from the provider apply. There is no retry/backoff for rate limits or transient 5xx.
- **`go.mod` pins `go 1.27.4`** and both deps are marked `// indirect` despite being direct imports.
- **Line endings:** tracked `.go` files are LF in `HEAD`; working-tree drift to CRLF has happened before. Add `.gitattributes` before the folder move.
- **`outputSchema`** exists in the spec but not in `tool.ToolDefinition`; either implement structured results in Phase 3 or remove it from the spec.

## Suggested next steps

Ordering follows **capability and risk**, not surface area. See [ROADMAP.md](ROADMAP.md) for the authoritative checklists and [PLAN.md](PLAN.md) for the design reasoning and the competitive capability baseline.

1. **Phase 1 leftovers** — guard `resp.Choices[0]`, settle `outputSchema`, add `.gitattributes`, `go mod tidy`.
2. **Phase 2 — Runtime core (slim).** Provider seam + neutral message types, `Run(ctx, task)` decoupled from the REPL, event bus, cancellation, turn/time stops, stub-provider tests.
3. **Phase 3 — Inspect & edit core (next capability).** `tool.Env`, ranged `read_file`, exact-match `edit_file` with staleness checks, `list_dir`, `grep`, `glob`, parallel reads, first eval fixtures. The agent currently cannot edit an existing file without rewriting all of it.
4. **Phase 4 — Execution & approvals.** Rule engine, shell scanner, saved approvals, `run_shell`, `webfetch`, protected paths, audit log.
5. **Phase 5 — Sandbox & isolation.** Linux bwrap+seccomp, macOS Seatbelt, profiles, network policy, credential scrubbing, process control, escape suite.
6. **Phase 6 — Sessions & durability.** JSONL event log, resume, fork, checkpoint/revert, worktrees, export.
7. **Phase 7 — Context engineering.** Usage/cost, window budgets, truncation, compaction, `AGENTS.md` hierarchy.
8. **Phase 8 — Providers & routing.** Anthropic adapter, model registry, auth, fallback, retries.
9. **Phase 9 — Interfaces.** Non-interactive `run`, streaming renderer, TUI, server + SDK.
10. **Phase 10 — Extensibility.** Config layering, MCP, plugins, skills, commands, custom agents, hooks, LSP.
11. **Phase 11 — Workflows.** Plan mode, todos, subagents, background jobs, git/commit/PR.
12. **Phase 12 — Quality.** Evals, record/replay, security suite, telemetry, performance, docs.
13. **Release track R0–R6** runs in parallel — dev build, binaries, installers, supply chain, updates, docs, package managers.

## Glossary

- **Agentic loop / inner loop** — model call → tool calls → tool results → model call, repeating until the model answers without tools.
- **Turn** — one model response; **run** — everything from one user message to `end_turn` (or budget/abort).
- **ToolDefinition** — schema + implementation pair exposed to the model.
- **Budget** — caps on turns/tokens/time/cost that terminate a run cleanly.
- **Harness** — the plumbing around the model: tools, loop, prompts, permissions, rendering.

## Related files

- [ARCHITECTURE.md](ARCHITECTURE.md) — Phase-1 spec: entities, contracts, event model, loop pseudocode.
- [AGENTS.md](AGENTS.md) — instructions, conventions, and commands for agents working here.
- [docs/architecture/01_agentic_loops.md](docs/architecture/01_agentic_loops.md) — reference links for the loop design.
