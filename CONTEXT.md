# CONTEXT.md

Project context for humans and agents: what this is, where it stands, and what comes next.

## What this project is

**OrbitalCode** (Go module `github.com/distroaryan/orbitalcode`, binary `orbitalcode`) is a hand-built agentic coding harness in Go — the same category as Claude Code or Codex: a CLI that talks to an LLM, hands it a small set of local tools, and runs a loop until the model stops asking for tools.

Two goals drive the design:

1. **Provider-agnostic.** The model is reachable through any OpenAI-compatible endpoint. Today it runs against Groq (`api.groq.com/openai/v1`) with `openai/gpt-oss-120b`; the code should not care.
2. **Understandable internals.** Built from scratch, one layer at a time, rather than wrapping an existing SDK's agent framework. The learner-facing spec is [ARCHITECTURE.md](ARCHITECTURE.md), derived from Claude Code's public docs (see [docs/architecture/01_agentic_loops.md](docs/architecture/01_agentic_loops.md)).

## Current state (Phase 1 + Phase 3 tools implemented; Phase 2 provider abstraction next)

What actually works today:

| Capability | Status |
|---|---|
| Config from env / `.env` (`GROQ_API_KEY`, `MODEL`, `GROQ_BASE_URL` validated `https`) | Done |
| Chat completion against an OpenAI-compatible endpoint (Groq) | Done |
| Structured `slog` logging (`internal/logging`) | Done |
| Interactive REPL (`You:` prompt, `exit`/`quit`, `SIGINT`/`SIGTERM` cancel) | Done |
| Multi-step agentic loop: model → tool calls → results → model (max 25 turns) | Done |
| Workspace containment & approval hook (`tool.Env`, symlink-safe `ResolvePath`, `Approve`) | Done |
| `read_file` tool (`offset`/`limit` pagination, line numbers, binary/dir checks, 64 KiB cap) | Done |
| `write_file` tool (creates parent dirs, preserves mode, workspace-contained) | Done |
| `edit_file`, `list_dir`, `glob`, `grep` tools | Done |
| `run_shell` tool (confirmation gate, destructive-command block, timeout, process-group kill) | Done |
| Tool unit tests (`internal/tool/tool_test.go`) | Done |
| System prompt describing the agent and its tool use | Done |

What the spec requires but does **not** exist yet (the full ordered list is in [ROADMAP.md](ROADMAP.md)):

- **Streaming** — output arrives as one blob per turn (`CreateChatCompletion`), not delta-by-delta.
- **`Ctrl-C` mid-turn** — `SIGINT`/`SIGTERM` cancels `ctx` via `signal.NotifyContext`, though mid-stream partial output is not emitted because responses are non-streaming.
- **Budgets** — `defaultMaxTurns` (25) caps tool turns per prompt, but there are no `maxTokens` / `maxSeconds` / `maxUsd` limits or per-model pricing.
- **Event stream** — `AgentEvent` (text_delta, tool_call, tool_result, turn_end, run_end, error) is spec-only; the current code prints with `fmt.Printf`.
- **`Provider` interface** — `internal/agent` is coupled to `*openai.Client`.
- **Remaining tools & write hardening** — `webfetch`, plus atomic writes / diff preview on `write_file` and `edit_file`.
- **Sessions** — no persistence, resume, fork or undo; every process start is a blank transcript.
- **Context management** — no token accounting or compaction; long runs fail at the provider limit.
- **Additional safety layers** — workspace containment and `run_shell` confirmation exist, but there is no protected-path denylist (`.env`, `.git`, credentials) or OS-level shell sandbox yet.
- **CLI ergonomics** — the spec's `orbitalcode run <task>` non-interactive form; today it is REPL-only, with no flags and no `--model`/`--tools` selection.
- **Agent & provider tests** — `internal/tool` has unit tests, while `cmd`, `internal/agent`, `internal/config`, and `internal/logging` have no tests yet.

For the ordered list of implemented and planned capabilities, see [ROADMAP.md](ROADMAP.md).

## How a request flows today

```
cmd/main.go
  config.Load()                      -> BaseURL, APIKey, Model from env/.env
  openai.NewClientWithConfig(...)    -> OpenAI-compatible client pointed at Groq
  tool.NewEnv(cwd) + env.Approve     -> workspace-contained Env & stdin confirmation hook
  tools := []ToolDefinition{ReadFile, WriteFile, EditFile, ListDir, Glob, Grep, RunShell}
  agent.New(client, model, getUserMessage, tools, env, logger)
  agent.Run(ctx)
        |
        |  outer loop: read line from stdin (bufio.Scanner)
        |    append {role: user}
        |  inner loop (up to defaultMaxTurns = 25):
        |    client.CreateChatCompletion(ctx, messages, tools)
        |    if ToolCalls present:
        |      append assistant msg (carries ToolCallID)
        |      for each call: findTool -> Execute(ctx, env, json args)
        |      append one {role: tool, tool_call_id} per call
        |      continue inner loop
        |    else: append assistant msg, print "Assistant: ...", break
        v
      next user turn
```

Key types: `tool.Env` (`WorkDir`, `Approve`), `tool.ToolDefinition` (`Name`, `Description`, `Parameters jsonschema.Definition`, `Execute func(context.Context, Env, json.RawMessage) (string, error)`), and `agent.Agent` (client, model, input callback, tools, env, message history, logger).

## Design decisions worth knowing

- **OpenAI SDK as transport, not architecture.** `sashabaranov/go-openai` is convenient for Groq's OpenAI-compatible API, but it is not meant to shape the core. `ARCHITECTURE.md` defines its own `Message`, `ContentBlock`, `CompletionRequest`/`Response`. Migrating to those types is the natural next refactor — the OpenAI types should end up isolated in one adapter package.
- **Tools carry their own schema.** Co-locating JSON Schema with the Go closure makes adding tools mechanical and keeps the model's view and the implementation in sync.
- **Tool errors are conversational.** A failed tool returns an error string that is fed back to the model as a `tool` message, so the model can recover. Only LLM call failures abort the run (and currently return out of `Run` entirely).
- **Input is injected, not hardcoded.** `getUserMessage func() (string, bool)` is passed into `agent.New`, which is what will later allow a non-interactive `run <task>` mode or a TUI without touching the loop.
- **Confirmation gate for shell execution.** `run_shell` requires `env.Approve(ctx, "run_shell", cmd)` before executing and blocks destructive command patterns upfront. File writes/edits (`write_file`, `edit_file`) execute immediately within `env.WorkDir`.
- **Workspace path containment.** All file/directory tools resolve paths through `env.ResolvePath`, rejecting `..` traversal and symlinks escaping `env.WorkDir`. Protected-path denylisting (`.env`, `.git`, credential files) and OS-level shell sandboxing are not implemented yet.

## Known rough edges / inconsistencies

- **Naming:** resolved on 2026-11-23 — product and binary are **OrbitalCode** / `orbitalcode`, module is `github.com/distroaryan/orbitalcode`, project config will live in `.orbitalcode/`. The repository folder name is independent and may still change.
- **`index.html`** at the repo root is a standalone calculator demo, apparently produced by testing the agent's `write_file` tool. It is untracked and not part of the program.
- **`.env` is now ignored and untracked** (`git rm --cached .env` + [.gitignore](.gitignore)). If the key was ever committed, treat it as leaked and rotate it.
- **One tool call per result message ordering** is correct today (assistant message first, then all tool results), and unknown tool names return a conversational error string.
- **`max_tokens` and temperature** are unset; defaults from the provider apply. HTTP requests use a 2-minute timeout, but there is no retry/backoff for rate limits or transient 5xx.
- **`go.mod` pins `go 1.27.4`**.
- **Line endings:** `.gitattributes` enforces LF (`* text=auto eol=lf`).

## Suggested next steps

See [ROADMAP.md](ROADMAP.md) for the authoritative checklist:

1. **Core runtime & provider abstraction (Next)** — provider-neutral types + `Provider` interface, isolate `go-openai` in an adapter, decouple `Agent.Run(ctx, task)` from the REPL, add unit tests for `internal/agent` with a stub provider.
2. **Remaining tool hardening & safety** — atomic writes + diff preview for `write_file`/`edit_file`, `webfetch`, protected paths (`.env`, `.git`), and OS-level shell sandboxing.
3. **Sessions, context & CLI polish** — streaming output, non-interactive `run` mode, session persistence, context compaction, additional providers.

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
