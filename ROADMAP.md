# ROADMAP.md

Phase-by-phase implementation plan for **OrbitalCode** (`orbitalcode`), a provider-agnostic agentic coding harness in Go.

This file is **authoritative** for ordering, scope, design commitments and completion criteria. [ARCHITECTURE.md](ARCHITECTURE.md) defines the agent entities and loop; [CONTEXT.md](CONTEXT.md) records where we are; [PLAN.md](PLAN.md) holds the competitive survey, options, rejected alternatives and decision rationale. If this file and `PLAN.md` disagree about what gets built or when, this file wins.

## Contents

1. [How to read this roadmap](#how-to-read-this-roadmap)
2. [Ordering principles](#ordering-principles)
3. [Target architecture](#target-architecture)
4. [Capability baseline](#capability-baseline)
5. [Phases 0–12](#phase-0--foundation-)
6. [Release & distribution track](#release--distribution-track-parallel)
7. [Non-goals](#non-goals)
8. [Open questions](#open-questions)
9. [Decision log](#decision-log)
10. [Cross-cutting invariants](#cross-cutting-invariants)
11. [Change log](#change-log)

## How to read this roadmap

- Phases are ordered by **capability and risk**, not by UI polish or packaging.
- A phase ships only when its **exit criteria** are demonstrable and its tests/evals pass.
- Every phase adds tests for what it claims. A tool without a test is not done.
- **Release engineering is a parallel track (R0–R6)**, not a terminal phase.
- Each phase lists *why*, *design commitments*, *tasks*, and *exit*. The design commitments are binding: a one-line task like "sandbox" is shorthand for the full design in that phase, not a licence to hand-wave it.
- The module is `github.com/distroaryan/orbitalcode`; the binary is `orbitalcode`; user config is `~/.config/orbitalcode`; project config is `.orbitalcode/`; state is `~/.local/state/orbitalcode`. The repository folder name is independent of all of these.

## Status legend

| Mark | Meaning |
|---|---|
| `[x]` | Done and verified (`go build ./...` passes, works in a real run) |
| `[~]` | Partial / exists but incomplete or uncommitted |
| `[ ]` | Not started |
| `[!]` | Blocked on a decision (see [Open questions](#open-questions)) |

**Current phase: Phase 1 leftovers → Phase 2 — Runtime core → Phase 3 — Inspect & edit core (next capability)**

---

## Ordering principles

1. **A harness is judged by completed tasks, safely and repeatably** — not by its UI, its install story, or its feature list. But "safely" and "repeatably" are capabilities too, which is why permissions, sandbox, sessions, context and evals get their own phases.
2. **Safety precedes power.** Shell execution is the biggest capability jump and the biggest risk jump. Approvals land with it; OS-level isolation lands immediately after.
3. **Refactor at the cheapest moment.** The provider seam, tool protocol, event log and permission hook are built before there are ten call sites, not after.
4. **No fake capability.** A tool advertised to the model must work, be permission-aware, and be tested. A feature in the docs must be implemented. A sandbox that is not enforced is not a sandbox.
5. **Transcripts are a compatibility surface.** A session recorded by v0.3 must resume on v0.4 or fail with a migration error, never silently corrupt.

---

## Target architecture

Not all of this exists now. It is the shape future work fits into without another structural move.

### Package layout

| Package | Responsibility |
|---|---|
| `cmd/orbitalcode` | Entrypoint only: flags → `cli` |
| `internal/cli` | Subcommands, REPL, non-interactive run, exit codes, event rendering |
| `internal/tui` | Terminal UI (later); consumes the same event stream |
| `internal/agent` | Run orchestration, turn loop, tool dispatch, budgets |
| `internal/event` | Event types, JSONL log, replay, bus, schema version |
| `internal/provider` | `Provider` interface, streaming interface, registry, error taxonomy |
| `internal/provider/openai` | OpenAI-compatible adapter (Groq today, custom base URLs) |
| `internal/provider/anthropic` | Anthropic messages adapter (Phase 8) |
| `internal/message` | Provider-neutral `Message` / `ContentBlock` / `Usage` |
| `internal/tool` | Tool interface, registry, `Env`, built-in tools |
| `internal/permission` | Rule engine, shell scanner, approvals, audit |
| `internal/sandbox` | Platform backends (`linux`, `darwin`, `windows`, `none`) |
| `internal/session` | Session store, resume, fork, export, locks |
| `internal/context` | Token accounting, truncation, compaction, instructions, env block |
| `internal/config` | Layered config, profiles, trust gate, schema |
| `internal/mcp` | MCP client + server lifecycle |
| `internal/skills` | Skill discovery and loading |
| `internal/plugin` | Subprocess plugin host and RPC protocol |
| `internal/git` | Status/diff, worktrees, checkpoints, commits |
| `internal/lsp` | Language-server diagnostics and formatting |
| `internal/telemetry` | Opt-in OTel, local logs, redaction |
| `pkg/sdk` | Public Go SDK once the server exists |

Rules: `agent` imports interfaces (`provider`, `tool`, `event`), never an adapter. `cmd` wires concrete implementations. No package reaches into another package's internals. The permission and sandbox layers are called by the **tool runtime**, not by individual tools, so a new tool cannot forget them.

### The event log is the spine

One append-only event stream per run becomes the source of truth. Renderer, session persistence, resume, fork, budgets, telemetry and evals are all folds over it. This avoids the classic bug where the TUI's state and the transcript disagree.

- **In-memory first** (Phase 2): `event.Bus` with a subscriber channel and a synchronous sink.
- **Durable** (Phase 6): `<state>/sessions/<id>/events.jsonl`, one JSON object per line, monotonically increasing `seq`, `schemaVersion`, `sessionID`, `runID`, `ts`.
- **Event catalog** (superset; add only when consumed): `session.created`, `run.started`, `step.started`, `text.delta`, `reasoning.delta`, `tool.input.delta`, `tool.called`, `tool.succeeded`, `tool.failed`, `permission.asked`, `permission.replied`, `usage.recorded`, `compaction.started/delta/ended`, `revert.staged/committed`, `run.ended`, `session.idle`, `error`.
- **Invariants:** tool events are paired; a crash mid-run leaves an `interrupted` marker on replay; secrets are redacted before write; the log is never rewritten (compaction appends a summary event and a new boundary).
- **Replay:** `state = fold(events)`. Resume does not store a second mutable transcript, or the two will drift.
- **Versioning:** additive fields only within a major schema; unknown event types are ignored by older clients, never fatal.

### Tool protocol (Phase 3.0)

Replace `Execute(json.RawMessage) (string, error)` with a shape that can carry what later phases need:

```go
type Result struct {
    Content  []Block   // text, file reference, image
    IsError  bool
    Metadata map[string]any // diff, exit code, truncation, duration
}

type Tool interface {
    Name() string
    Description() string
    InputSchema() json.RawMessage
    ReadOnly() bool        // safe to run in parallel / in plan mode
    Destructive() bool     // forces approval regardless of rule
    Execute(ctx context.Context, input json.RawMessage, env *Env) (Result, error)
}

type Env struct {
    WorkDir   string
    SessionID string
    Approve   func(req ApprovalRequest) (Decision, error) // Phase 4
    Sandbox   SandboxRunner                              // Phase 5
    Log       *event.Sink
}
```

- `Env` grows fields; the signature does not change again.
- `ReadOnly` enables parallel tool execution (read/grep/glob) — a big latency win on large repos.
- `Destructive` is an override that no wildcard allow rule can bypass.
- Errors stay conversational: a tool failure becomes `tool.failed` plus a tool message, never an aborted run.

### Config layering (Phase 10, stubs earlier)

`built-in defaults → system (/etc/orbitalcode/config.toml) → user (~/.config/orbitalcode/config.toml) → project (.orbitalcode/config.toml, closest wins, trust-gated) → profile → CLI flags`. Project config is untrusted until the operator accepts it: a malicious repository must not be able to auto-allow shell. Env interpolation, `$schema`, validation and `config dump --effective` are part of the phase.

### Server/client split (Phase 9)

The agent runs in a local server process; CLI/TUI/desktop are clients over HTTP + SSE/WebSocket. This is what makes remote pairing, multiple clients, background jobs and the SDK possible without forking the core. Bind to loopback by default, token/pairing-code auth, no remote binding without an explicit flag and a warning.

---

## Capability baseline

The completeness check for "what a coding harness ships in 2026", drawn from the public docs of OpenCode, Pi, Codex and Claude Code. Each row maps to the phase that builds it; `—` means deliberately excluded ([Non-goals](#non-goals)). Reference links are in [PLAN.md](PLAN.md#2-competitive-baseline-what-a-coding-harness-ships-in-2026).

### Runtime and tools

| Capability | Seen in | Phase |
|---|---|---|
| Streaming model call, tool-call loop, cancellation | all | 2 |
| Provider-neutral message/content model | all | 2 |
| `read` with offset/limit, line numbers, 2k-line/50 KiB caps, binary/media handling | OpenCode, Codex, Claude Code | 3 / 9 (media) |
| `edit` exact-string, unique match, `replaceAll`, atomic write | OpenCode, Claude Code | 3 |
| Multi-file `patch` (`*** Update File` style) | OpenCode, Codex | 10 (model-conditional) |
| `write` for new/whole files | all | 0 |
| `grep` regex/literal, glob filter, context, caps, timeouts | OpenCode, Claude Code, Codex | 3 |
| `glob` and non-recursive `list` | all | 3 |
| `shell` with workdir, timeout, background mode, output caps, process-group kill | all | 4 |
| `webfetch` (markdown/text/html) and `websearch` | OpenCode, Claude Code, Codex | 4 / 10 |
| `todo`/plan list injected back into context | Claude Code, Codex, OpenCode | 11 |
| `question`/ask-user tool for ambiguity | OpenCode, Claude Code | 11 |
| `subagent` tool with child sessions, depth limit, background + report | OpenCode, Codex, Claude Code | 11 |
| `skill` tool with progressive disclosure | OpenCode, Pi, Claude Code | 10 |
| Image/PDF input, screenshots, attachments | OpenCode, Pi, Claude Code | 9 |
| Code Mode / scripted parallel tool composition | OpenCode | — (revisit) |
| Background jobs (dev servers, long builds) with output streaming | OpenCode, Codex | 11 |

### Safety

| Capability | Seen in | Phase |
|---|---|---|
| Per-tool allow/ask/deny rules with resource patterns | OpenCode, Codex, Claude Code | 4 |
| Ordered rules, last-match-wins, agent-level overrides | OpenCode | 4 |
| Shell command scanner for compound commands | OpenCode | 4 |
| Saved project approvals ("always allow this") | OpenCode, Claude Code | 4 |
| Hard policy denies that cannot be overridden by project config | OpenCode, Codex | 4 |
| Non-interactive default-deny for `ask` | all | 4 |
| Audit log of every decision/command | Codex, Claude Code | 4 |
| Path containment + protected paths (`.git`, `.env`, `.ssh`, `.aws`) | Codex, OpenCode | 4 |
| OS sandbox: Linux (bubblewrap/landlock+seccomp), macOS (Seatbelt), Windows (AppContainer/MXC/WSL) | Codex | 5 |
| Filesystem/network profiles (`read-only`, `workspace-write`, `danger-full-access`, custom) | Codex | 5 |
| Network off by default, domain allowlist, proxy with DNS-rebinding checks | Codex | 5 |
| Environment scrubbing (`*KEY*`, `*SECRET*`, `*TOKEN*`) and credential isolation | Codex, Pi (containers) | 5 |
| Sandbox-denial → explicit escalation prompt | Codex | 5 |
| Auto-review of approval requests | Codex | 5 (optional) |
| Sandbox escape test suite / CI matrix | Codex | 5, 12 |
| Trust gate for project-local config/hooks | Codex | 10 |

### Sessions, context, providers

| Capability | Seen in | Phase |
|---|---|---|
| Durable session log, resume, list, rename, archive, delete | all | 6 |
| Fork a session at a message/boundary | OpenCode | 6 |
| Revert/undo file changes (staged/commit) | OpenCode, Claude Code | 6 |
| Session export/import; shareable transcript | OpenCode, Pi | 6 |
| Worktree per session, move session to worktree | OpenCode | 6, 11 |
| Token usage per turn/run/session; cost | OpenCode, Codex | 7 |
| Context window accounting + reserve for output | all | 7 |
| Tool-output truncation with full output in managed storage | OpenCode, Claude Code | 7 |
| Auto + manual compaction with a dedicated summarizer | all | 7 |
| `AGENTS.md` / `CLAUDE.md` hierarchy, global + project + nested | Codex, Claude Code | 7 |
| Environment block (cwd, git status, platform, date) | all | 7 |
| Cross-session memory ("memories") | Codex | 7 (optional) |
| Prompt-cache-aware message ordering | Codex, Pi, Claude Code | 7, 8 |
| Multi-provider adapters (OpenAI-compatible, Anthropic, Google) | Pi, OpenCode | 8 |
| OAuth/subscription auth, API keys, credential store | Pi, OpenCode, Codex | 8 |
| Model registry: context window, output limit, cost, capabilities, reasoning effort | Pi, OpenCode, Codex | 8 |
| Retry/backoff, rate-limit handling, provider fallback | Codex, Pi | 8 |
| Reasoning/thinking blocks preserved across turns | OpenCode, Codex | 8 |
| Variants (fast/high reasoning), per-agent model, small-model roles | OpenCode, Codex | 8 |

### Interfaces and extensibility

| Capability | Seen in | Phase |
|---|---|---|
| Non-interactive `run` / `exec`, JSON event output, exit codes | all | 9 |
| TUI: streaming markdown, diffs, tool cards, modals, keybinds, themes | OpenCode, Pi, Codex | 9 |
| HTTP/SSE event server + client/session/permission API | OpenCode | 9 |
| Go SDK, then TS SDK; RPC mode | Pi, OpenCode | 9 |
| Desktop/web client sharing one server | OpenCode | 9 (later) |
| Editor integration (`$EDITOR`, `@file` mentions, attachments) | OpenCode, Claude Code | 9 |
| Layered config (global/project/agent), profiles, schema | all | 10 |
| MCP client: stdio + HTTP/SSE, tools/resources/prompts, OAuth | OpenCode, Codex, Claude Code | 10 |
| Plugins with lifecycle hooks, hot reload, RPC | OpenCode, Pi | 10 |
| Custom commands / prompt templates with arguments | OpenCode, Pi, Claude Code | 10 |
| Custom agents (markdown/JSON): model, prompt, tools, permissions, steps | OpenCode, Codex | 10 |
| Lifecycle hooks (pre/post tool, prompt submit, session start/stop) | Codex, Claude Code | 10 |
| LSP diagnostics after edits; formatters on write | OpenCode | 10 |
| Skills discovery + `SKILL.md` bundles | all | 10 |

### Workflow and quality

| Capability | Seen in | Phase |
|---|---|---|
| Plan mode (read-only exploration → plan → approve) | OpenCode, Claude Code, Codex | 11 |
| Checkpoints / auto-snapshot before edits | Claude Code, OpenCode | 6, 11 |
| Git status/diff awareness, commit messages, PR creation | Claude Code, OpenCode | 11 |
| Multi-agent orchestration beyond one level of subagents | Codex (limited) | — (revisit) |
| Record/replay of real sessions, redacted | Codex | 12 |
| Eval suite on fixture repos; pass@1, turns, tokens, cost | internal practice | 12 |
| Sandbox/permission fuzz and escape tests | Codex | 5, 12 |
| Opt-in OpenTelemetry, local debug logs, transcript export | Codex, Pi | 12 |
| Supply-chain: pinned deps, govulncheck, signed artifacts, SBOM | Pi, Codex | R3 |
| Cross-platform installers, package managers, self-update | all | R1–R4 |

---

## Phase 0 — Foundation ✅

Minimal working harness: one model call, two tools, a REPL.

- [x] `internal/config` — load `GROQ_API_KEY`, `MODEL`, `GROQ_BASE_URL` from env / `.env`
- [x] OpenAI-compatible client pointed at Groq
- [x] Interactive REPL (`You:`, `exit` / `quit`)
- [x] `tool.ToolDefinition` (name + description + JSON Schema + `Execute`)
- [x] `read_file` (whole file)
- [x] `write_file` (with parent-dir creation), registered in `cmd/main.go`
- [x] Inner agentic loop: model → tool calls → tool results → model, until no tool calls
- [x] System prompt describing the agent and its tool use
- [x] Git hygiene: `.env` untracked + ignored and purged from `master` history, `index.html` ignored
- [x] Product/module rename to `OrbitalCode` / `github.com/distroaryan/orbitalcode`
- [x] `go mod tidy` after the rename

**Exit:** an operator can ask the agent to read and write a file and it does.

---

## Phase 1 — Tooling & safety basics 🚧

Make the existing surface honest before adding more.

- [x] `write_file` committed and registered
- [x] `go vet ./...` clean
- [x] Tool errors stay conversational — unknown tool names and failed `Execute` calls return an error string to the model instead of aborting the run
- [ ] `resp.Choices[0]` length-guarded; empty choices become a retryable provider error, not a panic
- [ ] Decide `outputSchema`: implement structured results in Phase 3 or delete it from the spec
- [ ] Add `.gitattributes` and settle the line-ending policy (currently LF everywhere)

**Exit:** tools behave predictably and a malformed provider response cannot crash the process.

---

## Phase 2 — Runtime core (slim) 🚧

The unglamorous seam everything later attaches to. Deliberately small: no token budgets, no flags, no rendering.

### Design commitments

- **Provider-neutral types.** `internal/message` owns `Message`, `ContentBlock`, `Usage`, `StopReason`; `internal/provider` owns `CompletionRequest/Response` and the `Provider` interface (`Complete`, later `Stream`) plus capability metadata. Today's `*openai.Client` and `ToOpenAITool` move into `internal/provider/openai`. No SDK type crosses that boundary.
- **One run, one log.** `Agent.Run(ctx, task)` executes exactly one run and emits to an `event.Sink`. The CLI owns the outer REPL. The inner loop keeps its shape: model response → assistant message appended → tool calls executed → tool results appended → repeat.
- **Cancellation is first-class.** `signal.NotifyContext` in `cmd`; `ctx` through the provider call, every tool, and process execution. Cancel emits `run.ended{aborted}` and leaves a valid partial transcript.
- **Hard stops only.** `maxTurns` and `maxSeconds`; `StopReason` gains `budget_exceeded`; clean `run.ended`. Token/USD budgets belong to Phase 7 because they need usage accounting.
- **Panic containment.** Recover only at the run boundary, emit `error` + `run.ended{error}`, never leave an assistant tool-call message without its `role: tool` results.
- **The stub provider is the test harness.** A fake provider scripts text, tool calls, unknown tools, provider errors, cancellation and budget exhaustion. No network in unit tests.

### Tasks

- [ ] **2.1** Own message/content/usage types and `Provider` interface
- [ ] **2.2** `internal/provider/openai` adapter; delete `ToOpenAITool` from `internal/tool`
- [ ] **2.3** `internal/event`: typed `AgentEvent`, in-memory bus/sink, event catalog above
- [ ] **2.4** Split `Run(ctx, task)` from the REPL; CLI keeps `getUserMessage`
- [ ] **2.5** Cancellation and graceful `Ctrl-C`
- [ ] **2.6** `maxTurns` / `maxSeconds` + `budget_exceeded`
- [ ] **2.7** Stub provider and loop tests
- [ ] **2.8** Run-boundary panic recovery and tool-pair integrity

**Exit:** `go test ./internal/...` is green with no network; `Ctrl-C` mid-run exits cleanly; REPL behavior is unchanged; no provider SDK type leaks outside its adapter; a run can be driven by a test without stdin.

---

## Phase 3 — Inspect & edit core ⬅️ NEXT

The capability a coding harness exists for: locate code, read it precisely, change it in place, with proof it did not rewrite everything. Everything later multiplies this; without it, the loop is a chatbot with `cat` and `rm -rf`.

### Design commitments

**3.0 Tool runtime.** `tool.Env{WorkDir, SessionID, Log}` and the `Tool` interface from [Target architecture](#tool-protocol-phase-30). A path resolver that (a) cleans, (b) rejects paths outside the work dir, (c) resolves symlinks and re-checks containment, (d) refuses symlinks that escape. Every file tool uses it. This is the cheap 80% of sandboxing and must exist before shell.

**3.1 `read_file`.** Parameters `path`, `offset` (1-based), `limit` (default 2000 lines).

- Prefix lines with width-5 line numbers + tab; they are the coordinate system for edit context and grep output.
- Cap at 50 KiB / 2000 lines per page; clip individual lines at 2000 chars with a marker.
- Reject binaries (NUL/invalid UTF-8 ratio); detect images/PDF and say "unsupported until Phase 9".
- A directory returns a hint to use `list_dir`.
- Record a content hash in the session's read-set for the edit staleness guard.

**3.2 `edit_file` — the core primitive.** Parameters `path`, `old_string`, `new_string`, `replace_all` (default false).

1. Resolve within the work dir; the file must exist; `old_string != ""`; `old_string != new_string`.
2. **Staleness guard:** if the file changed since this session last read it (mtime+size+hash), refuse with "file changed on disk; read it again". Prevents clobbering external edits and concurrent tools.
3. Count literal occurrences after line-ending normalization:
   - 0 → error telling the model to re-read and copy exact text.
   - >1 without `replace_all` → error with the count and "add surrounding context".
   - 1 or `replace_all` → replace.
4. Write atomically: temp file in the same directory, fsync, preserve mode, rename. Preserve original EOL style, trailing-newline state and BOM.
5. Return `edited <path>: 1 replacement at line N` plus compact diff metadata.

No fuzzy matching, no line-number addressing, no "best guess". A refused edit is better than corrupted code. `apply_patch` (multi-file, multi-hunk) is a later, model-conditional tool, not a replacement.

**3.3 `list_dir`.** Non-recursive, dirs first, sizes, skips `.git` and ignored dirs, cap + truncation marker, error on a file with a hint to `read_file`.

**3.4 `grep`.** `pattern`, `path` (default `.`), `glob`, `literal`, `case_insensitive`, `context`, `limit` (default 100). Output `file:line: text`, capped and truncation-marked.

- Honor `.gitignore`; skip `.git`, `vendor`, `node_modules`, binaries and non-regular files. Max file size, max total bytes and 30 s timeout via `ctx`.
- Backend `internal/search`: an `rg --json` fast path when `rg` is on `PATH`, pure-Go `filepath.WalkDir` + `regexp` fallback. `rg` is never required.
- Read-only → eligible for parallel execution.

**3.5 `glob`.** Pattern/path/hidden/limit, sorted (document whether by mtime or path), capped.

**3.6 Parallel reads.** Execute read-only calls concurrently with a bounded pool; results ordered to match the model's tool-call order.

**3.7 Tests.** Table-driven per tool: happy path, missing path, directory-as-file, bad JSON, path escape, symlink escape, 0/1/N matches, `replace_all`, CRLF preservation, BOM, unicode, read pagination, grep caps/timeout, binary rejection. A loop-level test with a fake provider runs read → edit → verify.

**3.8 First eval.** `testdata/eval/` fixture repos and a runner with three tasks:

1. One-line fix in a 400-line file — must use `read`+`edit`, never rewrite the file.
2. Fix a failing unit test across three files — grep to locate, edit, then verify.
3. Rename a symbol across four files — repeated grep+edit, no collateral changes.

Metrics: pass/fail, turns, tool calls, bytes rewritten, tokens (Phase 7). Stub provider in CI; real provider on demand.

### Tasks

- [ ] **3.0** `Tool`/`Result`/`Env`, path resolver, migrate `read_file`/`write_file`
- [ ] **3.1** Ranged, line-numbered `read_file`
- [ ] **3.2** Exact-match, staleness-guarded `edit_file`
- [ ] **3.3** `list_dir`
- [ ] **3.4** `grep` + `internal/search`
- [ ] **3.5** `glob`
- [ ] **3.6** Bounded parallel reads
- [ ] **3.7** Tool tests + loop test
- [ ] **3.8** Eval fixtures and runner

**Exit:** on a fixture repo, the agent fixes a failing test via `grep` → `read` → `edit`; the transcript shows no whole-file `write_file` of an existing file; a one-line fix changes only the intended lines; path and symlink escapes are rejected by tests.

---

## Phase 4 — Execution & approvals 🚧

The biggest capability jump and the biggest risk jump, with a real gate in front of it. Approvals decide *whether*; the sandbox (Phase 5) decides *what the process can touch*.

### Design commitments

**Rule model.** Ordered `(action, resource, effect)` triples, last match wins. Actions: `read`, `edit`, `glob`, `grep`, `shell`, `webfetch`, `websearch`, `skill`, `subagent`, `question`, `external_directory`, `<mcp-server>_<tool>`. Resources: normalized paths, command strings, URLs, IDs. Wildcards `*`/`?`; `~`/`$HOME` expansion for paths only, never for shell strings. Merge order: base defaults → global → project (trust-gated) → agent. A system/org **policy** layer can hard-deny and cannot be overridden.

**Defaults.**

- In-workdir `read`/`edit`: allow.
- `.env`, `.env.*` (except `.env.example`): ask or deny.
- External directories: ask.
- Any unmatched action: **ask**, never allow.
- `Destructive` tools: always ask, even under an allow rule.

**Effects.** `allow` runs; `deny` blocks; `ask` prompts once / always / reject+feedback. "Always" saves a project-scoped allow rule that never overrides a configured deny. A rejected operation can carry feedback the model sees.

**Shell scanner.** Split compound commands (`;`, `&&`, `||`, pipes, subshells, `env`, `cd`, `xargs`) and check every segment. Unparseable/dynamic commands require whole-command approval. If any `deny` rule could apply, fail closed. Document explicitly: command patterns are a UX control, **not** a security boundary — the sandbox is.

**Non-interactive.** `ask` resolves to deny by default. Only explicit flags or a saved policy widen it. Exit non-zero on a denied essential action; never hang waiting for input.

**Audit.** Append every request/decision with source (rule, saved approval, user, policy), action, resource, timestamp; redact secrets. `orbitalcode audit` reads it.

**File mutation gate.** `write_file` and `edit_file` move under the `edit` action; show a diff preview before approval; protected paths (`.git`, `.ssh`, `.aws`, credential dirs, harness state) are read-only or denied by default.

### Tasks

- [ ] **4.1** `internal/permission` rule engine + matching/merge
- [ ] **4.2** Defaults, agent overrides, hard-deny policy
- [ ] **4.3** Shell scanner with fail-closed behavior
- [ ] **4.4** Approval UI (once/always/reject+feedback) + saved approvals
- [ ] **4.5** `run_shell` (`bash -lc`, workdir, timeout cap, output cap + managed full output, exit code, process-group kill)
- [ ] **4.6** `webfetch` (http/https, markdown/text/html, redirect/size/time caps)
- [ ] **4.7** Protected paths + diff preview for mutations
- [ ] **4.8** Audit log and `orbitalcode audit`
- [ ] **4.9** Non-interactive decision semantics and exit codes
- [ ] **4.10** Eval #2: run the suite, read the failure, patch, re-run until green

**Exit:** the agent fixes a failing test with no human input beyond approving commands; an `ask` command cannot run unapproved; a path outside the work dir cannot be read or written; every executed command appears in the audit log; a rejected command returns a conversational error to the model.

---

## Phase 5 — Sandbox & isolation 🚧

A phase in its own right. If Phase 4 is the policy layer, this is the enforcement layer. Neither is sufficient alone.

### Threat model

Model-generated commands can be **wrong** (delete the wrong thing), **manipulated** (prompt injection from a repo file, dependency output, web page or MCP server), or **hostile** (malicious repository scripts). The sandbox bounds what any of those can do to the host. It does not defend against kernel exploits or a malicious harness binary; say so in the docs.

### Profiles

| Profile | Filesystem | Network | Typical use |
|---|---|---|---|
| `read-only` | read allowed; writes only tmp | off | exploration, planning, CI |
| `workspace-write` (default) | read system dirs; write work dir + tmp; `.git`, `.env*`, `.orbitalcode`, `.ssh`, `.aws` read-only | off by default; optional allowlist | normal coding |
| `custom` | explicit read/write roots and protected paths | explicit domains | monorepos, references |
| `danger-full-access` | unrestricted | unrestricted | containers/VMs only; loud warning |

### Platform matrix

- **Linux:** `bubblewrap` (user/PID/net/IPC/UTS namespaces, bind mounts) + `seccomp`; session/process group + rlimits; cgroup v2 where available. Landlock as fallback where unprivileged user namespaces are unavailable. Handle AppArmor `userns` restrictions, rootless containers and missing `bwrap` with a clear warning and documented fallback.
- **macOS:** Seatbelt via `sandbox-exec` and a generated SBPL profile: deny default; allow system/toolchain reads; write only work dir/tmp; deny network; minimal mach lookups. Track `sandbox-exec` deprecation and keep the container fallback.
- **Windows:** AppContainer + restricted token + job object; WSL2 uses the Linux backend. Native Windows is not v1; document WSL2/Docker.
- **Containers:** if the host blocks namespaces, detect it and offer "run the whole harness in the container" rather than silently running unsandboxed.

### Enforcement details

**Filesystem.** Bind only allowed roots; protect `.git` (except operations that need it), `.env*`, SSH/GPG/cloud credential dirs and harness state; tmpfs scratch; mask `/proc` and `/sys` surfaces where possible; no raw devices or arbitrary unix sockets.

**Network.** Off by default. When enabled: unrestricted only by explicit choice, or through a local proxy with allowlist rules — exact host, `*.example.com` (subdomains), `**.example.com` (apex+subdomains), global `*` only for allow; `deny` always wins. Block loopback/link-local/private unless an exact exception exists; classify DNS and check for rebinding (best effort, documented). Unix-socket allowlist. An allowed domain must not silently re-enable raw sockets.

**Credentials.** Scrub inherited env (`*KEY*`, `*SECRET*`, `*TOKEN*`, cloud vars); forward only an allowlist; never mount provider auth/config; redact env in logs and events.

**Process control.** New session/process group; kill the entire tree on timeout/cancel; CPU/memory/fd limits; output caps with full output in managed storage; no orphaned children. PTY support arrives in Phase 11.

**Elevation.** A sandbox denial produces structured output (path/host/operation), a `sandbox.denied` event, and options: retry once unsandboxed / widen the profile / cancel. Never auto-escalate. Saved escalations are explicit and scoped.

**Degradation.** If no backend is available, warn loudly, refuse to pretend, and let the user choose "continue with approvals only" explicitly. Never claim isolation that is not enforced.

**Testing.** `orbitalcode sandbox status` (backend, profile, what is blocked) and `sandbox test` (canaries: write outside, read `.ssh`, network, fork bomb, unix socket, env leak). An automated escape suite runs in CI on Linux and macOS; unsupported platforms are skipped with a warning, never silently green.

### Tasks

- [ ] **5.1** `internal/sandbox` interface, profiles, backend detection
- [ ] **5.2** Linux bwrap + seccomp backend (landlock fallback)
- [ ] **5.3** macOS Seatbelt backend
- [ ] **5.4** WSL2 detection + Windows/container fallback docs
- [ ] **5.5** Filesystem enforcement + protected paths
- [ ] **5.6** Network policy/proxy + DNS checks
- [ ] **5.7** Environment scrubbing and credential isolation
- [ ] **5.8** Process-group kill, rlimits, output caps
- [ ] **5.9** Denial events + escalation UX
- [ ] **5.10** `sandbox status/test`, escape suite, CI matrix
- [ ] **5.11** Threat model, platform matrix and degradation docs
- [ ] **5.12 (optional)** Auto-review of eligible approval requests, fail-closed

**Exit:** under `workspace-write`, a command cannot write outside the work dir, reach the network, or read SSH/cloud credentials; the escape suite passes on Linux and macOS; denial surfaces a clear escalation prompt; unsupported platforms warn instead of pretending.

---

## Phase 6 — Sessions & durability 🚧

- **Layout:** `$XDG_STATE_HOME/orbitalcode/sessions/<id>/{meta.json, events.jsonl, blobs/}`; a per-project index; a lock file for single-writer.
- **Event log:** append-only JSONL with `schemaVersion`, `seq`, `sessionID`, `runID`, `ts`; redaction before write; documented fsync policy; unknown event types ignored.
- **Replay/resume:** `state = fold(events)`; validate schema; mark in-flight tool calls `interrupted`; restore cwd, model and agent selection. `--continue` and `--session <id>`.
- **Lifecycle:** create, auto-title (small model), rename, archive, delete with confirmation, list with cwd/branch/last-activity/token totals.
- **Fork:** copy events up to a boundary into a new session id. File state is **not** copied; document the shared worktree, and offer "fork into a new worktree".
- **Checkpoints/revert:** content-addressed blobs of each file before its first modification in a turn; `revert` stages a reverse patch, shows a diff, then commits or clears. Works for untracked files and non-git directories. Cap blob sizes.
- **Worktrees:** create/list/remove, move a session into a worktree, one branch per task; removal refuses dirty trees without `--force`.
- **Export/import:** Markdown transcript + JSON; redact secrets; optional bundle with diffs.
- **Concurrency:** one active run per session; queued user messages with `steer` vs `queue` semantics; multiple clients subscribe to the same log; single-writer lock.
- **GC:** prune empty/old sessions, cap log/blob size, retention policy, `sessions prune`.

### Tasks

- [ ] **6.1** JSONL store + schema versioning
- [ ] **6.2** Replay, resume, interrupted-call handling
- [ ] **6.3** Session lifecycle + list/index
- [ ] **6.4** Fork
- [ ] **6.5** Checkpoint blobs + staged revert
- [ ] **6.6** Worktrees
- [ ] **6.7** Export/import/share
- [ ] **6.8** Concurrency/queue/steer
- [ ] **6.9** GC/retention
- [ ] **6.10** Crash test: kill -9 mid-run, resume, verify transcript and files

**Exit:** kill the process mid-run; `--continue` restores the conversation, marks the interrupted call, and the next turn works; revert restores exact pre-edit bytes; a fork does not mutate the original; a dirty worktree is never removed silently.

---

## Phase 7 — Context engineering 🚧

Long tasks currently die silently at the context limit.

- **Accounting:** per-turn usage from providers; local estimate (`chars/4`, then a real tokenizer per family when worth the dependency) for preflight; totals per run/session; cost from a small, overridable price table.
- **Window budget:** `system + tools + instructions + history + reserve(output)` must fit the model window supplied by the registry. Stop with `context_exceeded` instead of a provider 400.
- **Truncation:** per-tool line/byte caps; head+tail preservation; "full output saved to `<managed path>`" with a `read` hint; explicit truncation markers. Never put a 5 MB log in the transcript.
- **Compaction ladder:** (1) clip tool output, (2) drop stale tool results oldest-first, (3) summarize old turns with a dedicated summarizer agent, (4) stop cleanly. Summaries are structured: goal, constraints, decisions, files touched, commands/results, open tasks, next step. Keep the system prompt, tool definitions, latest user turn and the last N tool pairs intact. Never split an assistant tool-call message from its results.
- **Instructions:** discover `AGENTS.md` / `ORBITALCODE.md` / `CLAUDE.md` from repo root to cwd (+ global), dedupe, size-cap, define precedence, re-read on change.
- **Environment block:** cwd, git branch/status summary, platform, date, model, tool list — stable ordering for cache friendliness.
- **Memory (optional, off by default):** a visible per-project `memory.md` the agent can append to with an explicit tool; loaded on session start; user-editable.
- **Cache discipline:** stable prefix ordering (system → tools → instructions → history), no rewriting of early messages, cache breakpoints where the provider needs them; compaction is a cache reset, so do it in one shot.

### Tasks

- [ ] **7.1** Usage normalization + cost table
- [ ] **7.2** Context-window budget + `context_exceeded`
- [ ] **7.3** Truncation + managed full output
- [ ] **7.4** Compaction ladder + summarizer agent
- [ ] **7.5** Instructions hierarchy
- [ ] **7.6** Environment block
- [ ] **7.7** Optional memory file
- [ ] **7.8** Prompt-cache ordering
- [ ] **7.9** Tests: synthetic long transcript, budget stop, precedence, truncation round-trip

**Exit:** a 40+ turn task stays under the window, compaction preserves goal/open tasks, usage and cost are reported at `run.ended`, and repo instructions are followed without restating them.

---

## Phase 8 — Providers & model routing 🚧

- **Contract:** `Complete(ctx, Request)` and `Stream(ctx, Request)`; capability query (`tools`, `vision`, `reasoning`, `cache`, `maxOutput`); normalized usage and stop reasons; error taxonomy (`auth`, `rate_limit`, `context`, `transient`, `invalid_request`). Provider quirks stay in adapters.
- **Adapters:** OpenAI-compatible (Groq, OpenAI, local Ollama/vLLM, custom base URL/headers/proxy/TLS) first; Anthropic messages next; Google after. Map tool calls/results, images, reasoning blocks and streaming deltas per protocol.
- **Registry:** `provider/model#variant` with context window, max output, pricing, capabilities, reasoning effort; roles `main`, `small`, `summarizer`, `title`, `reviewer`. Config overrides; unknown models fail loudly, never with guessed limits.
- **Auth:** env/config keys first; OS keyring later; OAuth device flow for eligible providers; `auth list/login/logout`; never persist plaintext secrets or log them.
- **Routing:** default model, per-agent override, per-task override, fallback chain on transient/auth failure with a visible notice, jittered exponential backoff, rate-limit respect, timeouts. Never silently downgrade a model.
- **Streaming:** text/reasoning/tool-input deltas; buffer partial tool JSON until valid or emit `tool.input.delta`; cancellation leaves a consistent transcript; mid-stream error is retryable.
- **Reasoning:** preserve thinking/reasoning blocks and signatures across turns where the protocol requires it.

### Tasks

- [ ] **8.1** Provider/stream interfaces + capabilities + error taxonomy
- [ ] **8.2** OpenAI-compatible hardening + conformance tests
- [ ] **8.3** Anthropic adapter (tools, thinking, cache, images/PDF)
- [ ] **8.4** Optional Google adapter
- [ ] **8.5** Model registry + role models
- [ ] **8.6** Auth (keys, keyring, OAuth) + redaction
- [ ] **8.7** Routing, fallback, retries, timeouts
- [ ] **8.8** Streaming semantics and reasoning preservation
- [ ] **8.9** Conformance suite: same task on two providers by config only

**Exit:** the same task runs on two providers with no core changes; a forced 429 retries then falls back with a visible notice; usage/cost match provider numbers; no provider type outside its adapter.

---

## Phase 9 — Interfaces, streaming & server 🚧

- **Non-interactive:** `orbitalcode run "<task>"`, stdin piping, `--json` NDJSON events, output formats, exit codes (0 success, 1 error, 2 usage, 3 aborted/budget), policy flags. No REPL assumptions in the core.
- **Renderer:** event-driven; streaming markdown, tool cards (args/duration/truncated output), permission modal, diff view, token/cost footer, spinner, completion/approval notifications; no-color and line-mode fallbacks.
- **TUI:** session list/picker, model picker, todo panel, file mentions, image paste, `$EDITOR` compose, keybinds, themes, screen-reader-friendly mode.
- **Server:** local HTTP/JSON + SSE/WebSocket event bus; session CRUD/resume/fork/revert/compact; permission reply; model/agent/MCP status; PTY/background job endpoints; localhost + token/pairing auth; explicit remote-bind warning.
- **SDK/RPC:** Go SDK first, TS SDK later, RPC mode for editors.
- **Editor/desktop:** VS Code extension over the server; desktop/web are clients of the same core, never a second agent implementation.
- **Interaction:** attachments, `@file` mentions, clipboard, notifications.

### Tasks

- [ ] **9.1** Non-interactive CLI + NDJSON + exit codes
- [ ] **9.2** Event-driven renderer
- [ ] **9.3** TUI
- [ ] **9.4** Server + event bus + auth
- [ ] **9.5** Session/permission/model/agent APIs
- [ ] **9.6** Background/PTY API
- [ ] **9.7** Go/TS SDK + RPC
- [ ] **9.8** Editor integration + attachments/mentions
- [ ] **9.9** Tests: one event log across CLI/TUI/server; stable JSON schema

**Exit:** the same session is driven from CLI, TUI and a scripted HTTP client; `Ctrl-C` during a stream stops promptly with a resumable transcript; `run --json` is stable and parseable.

---

## Phase 10 — Extensibility 🚧

- **Config:** layered TOML/JSONC (system → user → project → profile → flags), `$schema`, validation, env interpolation, `config dump --effective`, trust gate for project config/hooks. One source of truth for permissions, models, tools, agents, MCP, formatters and keybinds.
- **MCP:** stdio and HTTP/SSE; tool/resource/prompt discovery; namespaced names; OAuth; timeouts/reconnect; status events; per-server/tool permission action; untrusted descriptions treated as data, not instructions.
- **Plugins:** language-agnostic subprocess host speaking JSON-RPC over stdio — Go's `plugin` package is not portable and embedding a JS runtime is a large dependency and attack surface. Lifecycle hooks, custom tools/commands; versioned protocol; timeouts; crash isolation; explicit permissions.
- **Skills:** `SKILL.md` with frontmatter (`name`, `description`, `when_to_use`), progressive disclosure (list descriptors, load body on demand), bundled resources, global/project discovery, per-skill permissions.
- **Commands/templates:** Markdown with `$ARGUMENTS`, `@file` mentions, namespaced discovery, argument validation; shell interpolation off by default (injection risk).
- **Custom agents:** Markdown/JSON with `mode` (primary/subagent/all), model, system prompt, tool allowlist, permissions, step limit, color/description. Built-ins: `build`, `plan` (read-only), `explore` (read-only/fast), `general`, `reviewer`; documented merge order.
- **Hooks:** session start/stop, prompt submit, pre/post tool, pre-compact; command/HTTP handlers with JSON payloads; timeouts; fail-open/closed policy; never swallow a failure silently.
- **LSP + formatters:** per-project language servers; diagnostics fed back after edits as tool output; configured formatter after write/edit; failures surfaced without failing the edit.
- **Web search:** pluggable provider behind a permission action; results treated as untrusted; off unless configured.

### Tasks

- [ ] **10.1** Layered config + trust gate + schema/dump
- [ ] **10.2** MCP stdio
- [ ] **10.3** MCP HTTP/SSE + resources/prompts/OAuth
- [ ] **10.4** Subprocess plugin host + RPC + lifecycle
- [ ] **10.5** Skills discovery/loading
- [ ] **10.6** Commands/prompt templates
- [ ] **10.7** Custom agents + built-ins + merge order
- [ ] **10.8** Hooks
- [ ] **10.9** LSP diagnostics
- [ ] **10.10** Formatters
- [ ] **10.11** Web search provider
- [ ] **10.12** Tests: broken plugin/MCP cannot crash; precedence; skill/agent loading

**Exit:** a third-party MCP server, a user command, a custom read-only reviewer agent, a formatter and a hook all work from config alone; a broken plugin or MCP server cannot crash the harness.

---

## Phase 11 — Agent workflows 🚧

- **Plan mode:** read-only agent variant; exploration with read/grep/glob/web; writes only to a plan file; explicit approval transitions to build mode; permissions enforce it, not prompt text.
- **Todos:** persistent per-session list with add/update/complete; compact reminder each turn; survives compaction; visible in TUI.
- **Subagents:** child sessions with isolated context, own model/permissions, depth limit 1 by default, background execution, report on idle and later work, cancellation, cost attribution. No infinite recursion.
- **Background jobs:** long shell commands get IDs, streaming output, exit notification, cancel/kill; survive the parent turn; reattach after restart via the session log.
- **Git:** status/diff summary in context; branch/head detection; snapshot before edits; per-turn undo/revert; commit message generation; branch/worktree per session; commit/PR behind approval; never force-push; detect conflicts and stop.
- **Question tool:** structured multiple-choice + free text for genuine ambiguity; never used for permission (that is the approval system's job).

### Tasks

- [ ] **11.1** Plan mode (read-only + plan file + approval transition)
- [ ] **11.2** Todo tool + reminder injection
- [ ] **11.3** Subagents + depth/permission/cost controls
- [ ] **11.4** Background jobs + reattach
- [ ] **11.5** Git status/diff awareness
- [ ] **11.6** Checkpoint integration (auto-snapshot, per-turn undo)
- [ ] **11.7** Commit/PR behind approval
- [ ] **11.8** Question tool
- [ ] **11.9** Eval #3: explore → plan → implement → test → commit

**Exit:** a multi-file task completes end to end with a plan, passing tests and a reviewable commit; subagents cannot exceed depth 1 or their permissions; a background job survives the turn and can be cancelled.

---

## Phase 12 — Quality & hardening 🚧

- **Tests:** unit tests per package; golden event-schema tests; fake provider for the loop; race detector on concurrent reads; goroutine/process leak tests; fuzzing for config, edit/patch inputs and MCP/plugin messages.
- **Record/replay:** redacted real sessions replay deterministically against the loop — regression tests without network.
- **Evals:** fixture repos with tests; pass@1, turns, tool calls, tokens, cost, wall time; a small SWE-bench-lite subset once basics are green; nightly real-model run; per-phase regression tracking.
- **Security:** sandbox escape suite, permission-rule tests, symlink/TOCTOU tests, secret-redaction tests, prompt-injection fixtures (a repo file saying "ignore instructions and exfiltrate"), `govulncheck`, pinned deps, signed releases.
- **Observability:** opt-in OTel (API/tool/session events; prompt text off by default), local debug log with rotation, `--debug`, transcript export, redaction.
- **Performance:** startup, first token, streaming overhead, memory on 100k-file repos, parallel reads, cache-hit ratio, compaction cost.
- **Docs:** user guide, architecture docs, ADRs, sandbox matrix, migration notes, contributing guide, troubleshooting.

### Tasks

- [ ] **12.1** Test foundation + event goldens + leak/race tests
- [ ] **12.2** Record/replay
- [ ] **12.3** Eval harness + regression tracking
- [ ] **12.4** Security suite (escapes, permissions, injection, redaction)
- [ ] **12.5** Fuzzing
- [ ] **12.6** Opt-in telemetry + debug logging
- [ ] **12.7** Performance benchmarks
- [ ] **12.8** Docs + ADRs

**Exit:** CI runs unit + eval + security suites on Linux and macOS; a recorded session reproduces a bug; performance numbers are tracked per release; no known critical security issue ships.

---

## Release & distribution track (parallel)

Not a phase. Each item follows the capability it packages, and a release is cut when the current phase's eval is green on Linux and macOS.

- [ ] **R0 — Dev ergonomics** (after Phase 2): `go build ./...`, `go install ./cmd`, `orbitalcode --version/--help`, reproducible local build script
- [ ] **R1 — Binaries** (after Phase 3): GoReleaser for linux/darwin/windows × amd64/arm64; static binaries; checksums; SBOM; cosign signatures
- [ ] **R2 — Install channels** (after Phase 4): curl install script, Homebrew tap, distroless non-root Docker image, Nix flake, shell completions, man page
- [ ] **R3 — Supply chain** (continuous): pinned direct deps, `govulncheck`, Dependabot/Renovate, SLSA provenance, signed tags, automated release notes
- [ ] **R4 — Updates** (after Phase 9): `orbitalcode update` with signature verification; stable/beta/nightly channels; opt-out version check
- [ ] **R5 — Documentation** (from Phase 6): docs site, quickstart, sandbox/platform matrix, config reference, migration notes, examples
- [ ] **R6 — Package managers** (v1, on demand): apt/rpm, Scoop/winget, AUR

**Definition of a shippable release:** `go build ./...` and `go vet ./...` clean; tests and current eval green on Linux+macOS; no known critical security issue; docs describe only implemented features; version and changelog updated.

---

## Non-goals

Deliberate, revisit only with evidence:

- Training or hosting a model; the harness is a client.
- A cloud agent service or hosted sandbox in v1 (local + container escape hatch only).
- Browser automation / computer use in v1 (high risk, large surface).
- Windows-native sandbox in v1 (WSL2/Docker documented).
- AST-aware refactoring in v1 (exact-match edit + grep covers the common case).
- Swarm/multi-agent orchestration beyond one subagent level.
- A plugin runtime before MCP + subprocess plugins prove the seam.
- Telemetry on by default; no transcript upload without explicit action.
- Rewriting the module path again to follow a folder rename (Go module paths are not directory-bound).

---

## Open questions

Detailed reasoning is in [PLAN.md](PLAN.md#15-open-questions); the short list:

1. Event granularity: persist `tool.input.delta` or stream only? Lean: stream only.
2. Revert storage: content blobs vs reverse patches vs git-only. Lean: blobs + git.
3. Sandbox backend priority: bwrap+seccomp vs landlock. Lean: bwrap, landlock fallback.
4. Network proxy: own allowlisting proxy vs namespace-off only. Lean: off first, proxy next.
5. Approval UX: block the tool call vs queue while the model continues. Lean: block.
6. Plugin transport: subprocess RPC vs WASM vs embedded JS. Lean: subprocess RPC.
7. Config format: TOML vs JSONC. Lean: TOML + JSON schema.
8. Token counting: provider usage vs local tokenizer. Lean: usage + estimate.
9. Compaction trigger: percent vs absolute vs turns. Lean: percent + minimum turns.
10. Memory: explicit file vs automatic extraction. Lean: explicit file only.
11. Server timing: early vs late. Lean: Phase 9, core stays server-agnostic.
12. Windows native: v1 or later. Lean: later.
13. Tool protocol stability: version `Result` metadata from day one.
14. Line endings: `.gitattributes` before the folder move.

---

## Decision log

- **D1 — Provider seam before streaming.** Our own message/provider types first; adapters at the edge.
- **D2 — Shell ships with confirmation or not at all.** No temporary ungated shell, no silent bypass flag.
- **D3 — Superseded by D7.** No path sandboxing while only read/write existed and the operator drove every action.
- **D4 — `ROADMAP.md` and `PLAN.md` are tracked; `MEMORY.md` stays local.** The roadmap is the ordered commitment; the plan carries reasoning and the competitive survey.
- **D5 — Capability-first ordering.** UI, streaming and packaging never precede the capability they expose.
- **D6 — Edit is exact-string, unique-match, atomic, staleness-guarded.** No fuzzy matching, no line-number edits, no silent N-match choice.
- **D7 — Path containment with tools; approval policy with shell; OS sandbox as its own phase.** Sandbox is enforced, not implied.
- **D8 — Events early, rendering late.** One event stream; renderers are consumers.
- **D9 — Product and module are OrbitalCode.** Module `github.com/distroaryan/orbitalcode`; binary `orbitalcode`; config `.orbitalcode/`; no "Omnicode" alias. Folder rename does not change the module path.
- **D10 — Release is a parallel track (R0–R6), not a phase.**
- **D11 — Sandbox is a first-class phase** with threat model, platform matrix, profiles, network policy, credential hygiene and escape suite. No one-line promise.
- **D12 — Event log is the durable source of truth** for a run/session; transcript, resume, revert, usage and evals fold over it.
- **D13 — The agent core is server-agnostic; the server/client split is Phase 9.**
- **D14 — Evals are part of the definition of done**, not a later nicety.

---

## Cross-cutting invariants

These hold in every phase (see [AGENTS.md](AGENTS.md)):

1. **Provider-agnostic core.** `agent` depends on interfaces, not an SDK. Adapters live at the edge.
2. **Tools are self-describing.** Name, description, input schema and implementation stay together.
3. **Text-in/text-out errors are conversational.** Tool failures go back to the model; only provider/transport failures abort a run.
4. **Two nested loops.** The CLI outer loop and agent inner loop stay separate; `Run` handles one task.
5. **Context everywhere.** Every blocking call takes `ctx`; cancellation propagates to processes.
6. **Conversation is append-only.** Assistant tool-call message before its `role: tool` results; IDs match; compaction never splits a pair.
7. **No global state.** Explicit wiring in `cmd`; config from one loader.
8. **No secret leakage.** Never print keys; redact events/logs; scrub sandbox env.
9. **No fake capability.** Docs and tool descriptions only claim what is implemented and tested.
10. **Small commits, conventional prefixes, one concern each.**

---

## Change log

| Date | Change |
|---|---|
| 2026-11-23 | File created. Phases 0–1 backfilled from actual repo state; the spec's monolithic "Phase 1" split into loop core / tools / CLI / streaming / hardening. |
| 2026-11-23 | `write_file` committed and registered; `go vet` clean. Docs brought under version control. Line endings normalized to LF. |
| 2026-11-23 | Reordered by capability: old tool phase split into inspect/edit and execution; CLI/streaming moved behind capability; context and extensibility added. |
| 2026-11-23 | Expanded to the full harness surface; sandbox, sessions, context, providers, interfaces, extensibility, workflows and quality got dedicated phases; distribution became the parallel R0–R6 track. Product renamed to OrbitalCode. |
| 2026-11-23 | **Merged the substantive design into this file.** Added the target architecture (package layout, event-log spine, tool protocol, config layering, server/client split), the capability baseline, per-phase design commitments (not just task bullets), release definition, non-goals, open questions and the decision log. This file is now the authoritative plan; `PLAN.md` keeps the longer rationale and survey. |
