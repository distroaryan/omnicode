# PLAN.md

**Design reasoning and competitive survey.** [ROADMAP.md](ROADMAP.md) is the authoritative plan for ordering, scope and per-phase design commitments; this file keeps the longer rationale, options, rejected alternatives and the competitive baseline behind those commitments. When they disagree about what gets built or when, the roadmap wins.

| File | Role | Tracked? |
|---|---|---|
| `PLAN.md` (this) | Rationale, options, competitive survey, decision history | Yes |
| `ROADMAP.md` | Authoritative phases, designs, checklists, completion criteria | Yes |
| `MEMORY.md` | Cross-session state: what happened, what's next | No |
| `ARCHITECTURE.md` | The spec. Wins over the code for design questions | Yes |

Rule of thumb: if a paragraph here survives two sessions without being contradicted, promote it. If it gets decided, move the conclusion out and leave a one-line pointer.

---

## Current focus (2026-11-23, second revision): build an actual harness, in capability order

The first revision of this plan was still too shallow and still ended in "distribution". It listed the obvious tools but ignored most of what makes OpenCode, Pi, Codex and Claude Code usable day to day: a real permission engine, OS-level sandboxing, durable sessions, fork/revert, context compaction, multi-provider routing, an extension protocol, a server/SDK split, evals, and release engineering. It also treated a phase as a sentence when some phases (sandbox) are projects in their own right.

This revision fixes three things:

1. **A capability baseline.** A survey of what modern open-source harnesses actually ship, mapped to the phase where we build it (§2). Anything missing from our roadmap is now visible as a gap, not an oversight.
2. **Depth where it is hard.** Phase 3 tools have concrete contracts; permissions and the sandbox get a full design (§4–§5) instead of a bullet; sessions, context, providers, interfaces, extensions and workflows each get a design sketch (§6–§11).
3. **Release as a track, not a phase.** Packaging, signing, installers and docs start at the first runnable milestone and continue alongside capability work (R0–R6). There is no "Phase 8: distribution" anymore.

The ordering rule stays: **a harness is judged by the tasks it completes, safely and repeatably — not by its UI, its install story, or its feature list.** But "safely" and "repeatably" are capabilities too, which is why permissions, sandbox, sessions, context and evals now get their own phases.

---

## 1. Ordering principle

Build in this dependency order:

```
runtime loop → trustworthy tools → gated execution → isolation
      → durable sessions → context management → provider breadth
      → interfaces (TUI / CLI / server) → extensibility → workflows
      → hardening, evals, release
```

Rules for every phase:

- **Demoable exit.** Each phase ends with a scenario a human can run and judge.
- **Proven exit.** Each phase adds a test or eval that fails before the phase and passes after.
- **No fake capability.** A tool that is advertised to the model must work, be permission-aware, and be covered by a test. A feature in the docs must be implemented.
- **Refactor at the cheapest moment.** The provider seam, tool protocol, event log and permission hook are built before there are ten call sites, not after.
- **Backwards compatibility of transcripts.** A session recorded by v0.3 must resume on v0.4 or fail with a migration error, never silently corrupt.

---

## 2. Competitive baseline: what a coding harness ships in 2026

This is the checklist used to judge "have we included most of the things". Sources are the public docs of OpenCode, Pi, Codex and Claude Code (links at the end). "Phase" is where OrbitalCode builds it; "—" means deliberately excluded (§13).

### Runtime and tools

| Capability | Seen in | Phase |
|---|---|---|
| Streaming model call, tool-call loop, cancellation | all | 2 |
| Own provider-neutral message/content model | all | 2 |
| `read` with offset/limit, line numbers, 2k-line/50KiB caps, binary/media handling | OpenCode, Codex, Claude Code | 3 / 9 (media) |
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

Takeaway: the current repo has roughly **8 of ~90** rows. The next row to earn is not "streaming"; it is reliable reading, searching and editing.

### Reference links

- OpenCode docs: <https://opencode.ai/docs/> (tools, permissions, agents, server API)
- Pi: <https://github.com/earendil-works/pi> (extensions, skills, RPC/SDK, containerization)
- Codex: <https://developers.openai.com/codex/sandboxing/> and `/agent-approvals-security`
- Claude Code: <https://code.claude.com/docs/en/how-claude-code-works>

---

## 3. Target architecture

### 3.1 Package layout

The current four packages (`cmd`, `agent`, `config`, `tool`) become the following. Not all of it is built now; this is the shape future work fits into without another move.

| Package | Responsibility |
|---|---|
| `cmd/orbitalcode` | Entrypoint only: flags → `cli` |
| `internal/cli` | Subcommands, REPL, non-interactive run, exit codes, event rendering |
| `internal/tui` | Terminal UI (later); consumes the same event stream |
| `internal/agent` | Run orchestration, turn loop, tool dispatch, budgets |
| `internal/event` | Event types, JSONL log, replay, bus, schema version |
| `internal/provider` | `Provider` interface, streaming interface, registry, error taxonomy |
| `internal/provider/openai` | OpenAI-compatible adapter (Groq today, custom base URLs) |
| `internal/provider/anthropic` | Anthropic messages adapter (phase 8) |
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

Rules: `agent` imports interfaces (`provider`, `tool`, `event`), never an adapter. `cmd` wires concrete implementations. No package reaches into another package's internals. The permission and sandbox layers are called by the *tool runtime*, not by individual tools, so a new tool cannot forget them.

### 3.2 The event log is the spine

One append-only event stream per run becomes the source of truth. Renderer, session persistence, resume, fork, budgets, telemetry and evals are all folds over it. This avoids the classic bug where the TUI's state and the transcript disagree.

- **In-memory first** (phase 2): `event.Bus` with a subscriber channel and a synchronous sink.
- **Durable** (phase 6): `<state>/sessions/<id>/events.jsonl`, one JSON object per line, monotonically increasing `seq`, `schemaVersion`, `sessionID`, `runID`, `ts`.
- **Event catalog** (superset; add only when consumed): `session.created`, `run.started`, `step.started`, `text.delta`, `reasoning.delta`, `tool.input.delta`, `tool.called`, `tool.succeeded`, `tool.failed`, `permission.asked`, `permission.replied`, `usage.recorded`, `compaction.started/delta/ended`, `revert.staged/committed`, `run.ended`, `session.idle`, `error`.
- **Invariants:** tool events are paired; a crash mid-run leaves an `interrupted` marker on replay; secrets are redacted before write; the log is never rewritten (a new snapshot event or a new log file for compaction).
- **Replay:** `state = fold(events)`. Resume does not store a second mutable transcript, or the two will drift.
- **Versioning:** additive fields only within a major schema; unknown event types are ignored by older clients, never fatal.

### 3.3 Tool protocol (phase 3.0)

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
    Approve   func(req ApprovalRequest) (Decision, error) // phase 4
    Sandbox   SandboxRunner                              // phase 5
    Log       *event.Sink
}
```

- `Env` grows fields; the signature does not change again.
- `ReadOnly` enables parallel tool execution (read/grep/glob) — a big latency win on large repos.
- `Destructive` is an override that no wildcard allow rule can bypass.
- Errors stay conversational: a tool failure becomes `tool.failed` + a tool message, never an aborted run.

### 3.4 Config layering (phase 10, stubs earlier)

`built-in defaults → system (/etc/orbitalcode/config.toml) → user (~/.config/orbitalcode/config.toml) → project (.orbitalcode/config.toml, closest wins, trust-gated) → profile → CLI flags`. Project config is untrusted until the operator accepts it (a malicious repo must not be able to auto-allow shell). Env interpolation, `$schema`, validation, and a `config dump --effective` command.

### 3.5 Server/client split (phase 9)

The agent runs in a local server process; CLI/TUI/desktop are clients over HTTP + SSE/WebSocket. This is what makes remote pairing, multiple clients, background jobs, and the SDK possible without forking the core. Bind to loopback by default, token/pairing-code auth, no remote binding without an explicit flag and a warning.

---

## 4. Next phase (3): inspect & edit core — detailed design

### 3.0 Tool runtime

`tool.Env{WorkDir}`; path resolution helper that (a) cleans, (b) rejects absolute paths outside the work dir, (c) resolves symlinks and re-checks containment, (d) refuses to follow a symlink that escapes. Every file tool uses it. This is the cheap 80% of sandboxing and it must exist before shell.

### 3.1 `read_file`

Parameters: `path`, `offset` (1-based), `limit` (default 2000 lines). Behavior:

- Prefix lines with width-5 line numbers + tab. Line numbers are the coordinate system for edit context and grep output.
- Cap lines at 50 KiB / 2000 lines per page; clip individual lines at 2000 chars with a marker.
- Reject binaries (NUL detection / invalid UTF-8 ratio) with a clear message; detect images/PDF and return "unsupported until phase 9".
- Directories return a hint to use `list_dir`.
- Record a content hash in the session's read-set (for the edit staleness guard).

### 3.2 `edit_file` — the core primitive

Parameters: `path`, `old_string`, `new_string`, `replace_all` (default false).

1. Resolve within work dir; file must exist; `old_string != ""`; `old_string != new_string`.
2. **Staleness guard:** if the file changed since this session last read it (mtime+size+hash), refuse with "file changed on disk; read it again". Prevents clobbering external edits and concurrent tools.
3. Count literal occurrences after line-ending normalization:
   - 0 → error telling the model to re-read and copy exact text.
   - >1 without `replace_all` → error with the count and "add surrounding context".
   - 1 or `replace_all` → replace all.
4. Write atomically: temp file in the same dir, fsync, preserve mode, rename. Preserve the file's original line-ending style and trailing-newline state; preserve BOM.
5. Return: `edited <path>: 1 replacement at line N` + a compact diff (metadata for the renderer later).

No fuzzy matching, no line-number addressing, no "best guess". A refused edit is better than corrupted code. `apply_patch` (multi-file, multi-hunk) is a later, model-conditional tool, not a replacement.

### 3.3 `list_dir`

`path` (default `.`), non-recursive, dirs first, sizes, skips `.git` and other ignored directories; cap entries; error on a file path with a hint to `read_file`.

### 3.4 `grep`

Parameters: `pattern`, `path` (default `.`), `glob`/`include`, `literal`, `case_insensitive`, `context` (lines), `limit` (default 100). Output `file:line: text`, capped and truncation-marked.

- Honor `.gitignore` and skip `.git`, `vendor`, `node_modules`, binaries, and non-regular files. Max file size and max total bytes to scan; 30 s timeout via context.
- Backend: `internal/search` with an `rg --json` fast path when `rg` is on `PATH`, and a pure-Go `filepath.WalkDir` + `regexp` fallback. Never require `rg`.
- Search is read-only → eligible for parallel execution.

### 3.5 `glob`

`pattern`, `path`, `hidden`, `limit` (default 100). Sorted by modification time (most recent first) or path; document which. Used by the model to find files before grep.

### 3.6 Tests

Table-driven per tool: happy path, missing path, directory-as-file, bad JSON, path escape, symlink escape, 0/1/N matches, `replace_all`, CRLF preservation, BOM, unicode, read pagination, grep caps/timeout, binary rejection. Loop-level test with a fake provider that issues a read→edit→verify sequence.

### 3.7 First eval

`testdata/eval/` fixture repos, a runner, and three tasks:

1. One-line fix in a 400-line file — must use `read`+`edit`, never rewrite the file.
2. Fix a failing unit test across three files — grep to locate, edit, then (phase 4) run tests.
3. Rename a symbol across four files — repeated grep+edit, no collateral changes.

Metrics: pass/fail, turns, tool calls, bytes rewritten, tokens (phase 7). Run with a stub provider in CI and a real provider on demand.

**Exit:** the fixture fixes a real failing test using search+read+edit; no whole-file rewrite of an existing file appears in the transcript.

---

## 5. Phases 4–5: execution, permissions, sandbox

### 5.1 Phase 4 — approval engine

Rules are ordered `(action, resource, effect)` triples, last match wins, loaded defaults → global → project → agent. Actions: `read`, `edit`, `glob`, `grep`, `shell`, `webfetch`, `websearch`, `skill`, `subagent`, `question`, `external_directory`, `<mcp-server>_<tool>`. Resources: normalized paths, command strings, URLs, IDs. Wildcards `*`/`?`, `~`/`$HOME` expansion for paths only.

- **Defaults:** base allow for reads/edits inside the work dir; `.env*` asks or denies; external directories ask; everything unknown asks; no rule match ≠ allow.
- **Effects:** `allow`, `ask`, `deny`. Interactive ask → once / always / reject+feedback. "Always" saves a project-scoped rule; saved approvals never override a configured deny. A "policy" layer (org/system) can hard-deny and cannot be overridden by project config.
- **Shell scanner:** split compound commands (`;`, `&&`, `||`, pipes, subshells, `xargs`, `env`, `cd`) and check each segment. If parsing fails (dynamic eval, heredocs, obfuscation), require approval for the whole command; if any `deny` rule could apply, fail closed. Document that command patterns are a UX control, not a security boundary — the sandbox is the boundary.
- **Non-interactive:** `ask` resolves to deny by default; explicit `--allow`/`--deny` flags and a saved policy are the only ways to widen.
- **Audit:** append every request/decision with source (rule, saved approval, user), command, path, timestamp. Redact secrets.
- **Guards:** destructive tools always ask even if allowed; `write_file`/`edit_file` move under the same `edit` action; a diff preview is shown before approval.

### 5.2 Phase 5 — OS sandbox (a phase, not a bullet)

**Threat model.** Model-generated commands can be wrong (delete the wrong thing), manipulated (prompt injection from a repo file, dependency output, or web page), or hostile (malicious repo scripts, malicious MCP server). The sandbox bounds what any of those can do to the host. It does not defend against kernel exploits or a malicious harness binary; say so.

**Two independent layers.** Permissions decide *whether* to run; the sandbox decides *what the process can touch* once running. Neither replaces the other.

**Profiles** (config-selectable, per agent):

| Profile | Filesystem | Network | Typical use |
|---|---|---|---|
| `read-only` | read anywhere allowed; no writes except tmp | off | exploration, planning, CI |
| `workspace-write` (default) | read system dirs; write only work dir + tmp; `.git`, `.env`, `.orbitalcode`, `.ssh`, `.aws` read-only | off by default; optional allowlist | normal coding |
| `custom` | explicit read/write roots and protected paths | explicit domains | monorepos, references |
| `danger-full-access` | unrestricted | unrestricted | containers/VMs only; loud warning |

**Platform matrix.**

- **Linux:** `bubblewrap` (user namespaces, bind mounts, PID/net/IPC/UTS namespaces) + `seccomp` syscall filter; session/process group + rlimits; cgroup v2 limits where available. Landlock as a fallback where bwrap/unprivileged userns is unavailable. Handle AppArmor `userns` restrictions, rootless containers, and missing `bwrap` with a clear startup warning and a documented fallback.
- **macOS:** Seatbelt via `sandbox-exec` and a generated SBPL profile (deny default; allow read of system/toolchain paths; allow write only work dir/tmp; deny network; minimal mach lookups). Track the `sandbox-exec` deprecation and keep a container fallback.
- **Windows:** AppContainer + restricted token + job object; WSL2 uses the Linux backend. Native support is not v1; document "run inside WSL2/Docker".
- **Containers:** if the host blocks namespaces, detect it and offer "run the whole harness in the provided container" rather than silently running unsandboxed.

**Filesystem.** Resolve paths at exec time; bind-mount only allowed roots; mask/protect `.git` (except operations that need it), `.env*`, SSH/GPG/cloud credential dirs, and harness state; tmpfs for scratch; `/proc` and `/sys` masked where possible; no `/dev/raw`, no arbitrary unix sockets.

**Network.** Off by default. When enabled, either unrestricted (explicit) or through a local proxy with an allowlist: exact hosts, `*.example.com` (subdomains), `**.example.com` (apex+subdomains), global `*` only for allow; `deny` wins. Block loopback/link-local/private by default, allow explicit `localhost`/IP exceptions, and do DNS classification + rebinding checks (best effort, documented). Allowlist unix sockets. Never let an allowed domain in policy silently re-enable raw sockets.

**Process.** New session/process group, kill the whole tree on timeout/cancel, output caps with full output in managed storage, CPU/memory/fd rlimits, wall-clock timeouts, no orphaned children. PTY support in phase 11 for interactive tools and dev servers.

**Credentials.** Scrub inherited env by default (`*KEY*`, `*SECRET*`, `*TOKEN*`, cloud vars), forward only an allowlist; never mount provider auth/config into the sandbox; redact env in logs; document that `danger-full-access` exposes whatever the user has.

**Elevation UX.** A sandbox denial produces structured output (`operation not permitted`, path/host), an `sandbox.denied` event, and a prompt: retry once unsandboxed / retry with a wider profile / cancel. Never auto-escalate. Saved escalations are explicit and scoped.

**Diagnostics and testing.** `orbitalcode sandbox status` (which backend, which profile, what is blocked), `orbitalcode sandbox test` (runs a canary matrix: write outside, read `.ssh`, network, fork bomb, unix socket, env leak). An automated escape suite runs in CI on Linux and macOS; unsupported platforms are skipped with a warning, never silently "green".

**Degradation policy.** If no backend is available: warn loudly, refuse `danger-full-access` silently, and let the user choose "continue with approvals only" explicitly. Never claim isolation that is not enforced.

**Non-goals v1:** Windows native backend, microVM/gVisor, kernel-level containment, malicious-harness defense. Docker/devcontainer is the documented fallback.

---

## 6. Phase 6: sessions and durability

- **Layout:** `$XDG_STATE_HOME/orbitalcode/sessions/<id>/{meta.json, events.jsonl, blobs/}`; per-project index; lock file for single-writer.
- **Lifecycle:** create, auto-title (small model), rename, archive, delete (with confirmation), list with cwd/branch/last-activity/token totals.
- **Resume:** replay the log, validate schema version, mark an in-flight tool call `interrupted`, restore the working directory and model/agent selection.
- **Fork:** copy events up to a boundary into a new session id; file state is *not* copied — document that a fork shares the worktree unless moved.
- **Revert/undo:** content-addressed blobs of every file before first modification in a turn; `revert` stages a reverse patch, shows a diff, then commits or clears it. Do not rely on git alone (untracked files, non-git dirs).
- **Worktrees:** create/list/remove, move a session into a worktree, one branch per task; removal refuses dirty trees without `--force`.
- **Export/import:** Markdown transcript and JSON; redact secrets; optional share bundle with file diffs.
- **Concurrency:** one active run per session; queued user messages ("steer" vs "queue" semantics); multiple clients subscribe to the same log.
- **GC:** prune empty sessions, cap log/blob size, vacuum old snapshots with a retention policy.

**Exit:** kill the process mid-run, restart, `--continue` restores the conversation, marks the interrupted call, and the next turn works; revert restores exactly the pre-edit bytes.

---

## 7. Phase 7: context engineering

- **Accounting:** per-turn usage from the provider; local estimate (`chars/4`, then a real tokenizer per family when worth the dependency) for preflight; totals per run/session; cost from a small, overridable price table.
- **Window budget:** `system + tools + instructions + history + reserve(output)` must fit the model's window; the registry supplies the window and output cap. Hard stop with `context_exceeded` rather than a provider 400.
- **Truncation:** per-tool caps (lines/bytes), head+tail preservation, "full output saved to `<managed path>`", and a `read` hint so the model can page it. Never put a 5 MB log in the transcript.
- **Compaction ladder:** (1) clip tool output, (2) drop stale tool results oldest-first, (3) summarize old turns with a dedicated summarizer agent, (4) stop cleanly. Summaries are structured: goal, constraints, decisions, files touched, commands/results, open tasks, next step. Keep the system prompt, tool definitions, latest user turn, and the last N tool pairs intact. Never split an assistant tool-call message from its results.
- **Instructions:** discover `AGENTS.md`/`ORBITALCODE.md`/`CLAUDE.md` from repo root to cwd (+ global), dedupe, size-cap, re-read on change, and state precedence. Inject an environment block (cwd, git branch/status summary, platform, date, model).
- **Memory (optional):** a per-project `memory.md` the agent can append to with an explicit tool, retrieved on session start; off by default, always visible/editable.
- **Prompt-cache discipline:** stable prefix ordering (system → tools → instructions → history), no rewriting of early messages, cache breakpoints for providers that need them; compaction is a cache reset, so do it in one shot.
- **Exit:** a 40-turn task stays under the window, compaction preserves the goal and open tasks, and usage/cost are reported at `run.ended`.

---

## 8. Phase 8: providers and model routing

- **Interfaces:** `Complete(ctx, Request) (Response, error)` and `Stream(ctx, Request) (<-chan Event, error)`; capability query (`tools`, `vision`, `reasoning`, `cache`, `maxOutput`); normalized usage and stop reasons; error taxonomy (`auth`, `rate_limit`, `context`, `transient`, `invalid_request`).
- **Adapters:** OpenAI-compatible (Groq, OpenAI, local Ollama/vLLM, custom base URL/headers/proxy/TLS) first; Anthropic messages next; Google after. Map tool calls, tool results, images, reasoning blocks, and streaming deltas per protocol. Keep provider quirks in adapters only.
- **Model registry:** `provider/model#variant` with context window, max output, pricing, capabilities, reasoning effort, and defaults for roles (`main`, `small`, `summarizer`, `title`, `reviewer`). Config overrides; unknown models fail loudly, not with guessed limits.
- **Auth:** env vars and config first; OS keyring later; OAuth device flow for subscription-style providers; never log or persist secrets in plaintext; `auth list/login/logout`; redact in errors.
- **Routing:** default model, per-agent override, per-task override, fallback chain on transient/auth failure (with a clear notice), retries with jittered exponential backoff, rate-limit respect, timeouts. Do not silently downgrade a model.
- **Streaming:** text/reasoning/tool-input deltas; partial tool JSON buffered until valid or emitted as `tool.input.delta`; cancellation leaves a consistent transcript; mid-stream errors become retryable events, not crashes.
- **Exit:** switch Groq→OpenAI-compatible local endpoint→Anthropic via config only; a forced 429 retries and then falls back; usage and cost match provider numbers; no provider type outside its adapter.

---

## 9. Phase 9: interfaces, streaming and server

- **Non-interactive:** `orbitalcode run "<task>"`, `--json` NDJSON events, stdin piping, `--output-format`, exit codes (0 success, 1 error, 2 usage, 3 budget/aborted), `--yes`/policy flags. No REPL assumptions in the core.
- **Renderer:** event-driven, plain-text first; streaming deltas with markdown, tool cards (args, truncated output, duration), permission modals, diffs, token/cost footer, spinner, notifications on completion/waiting.
- **TUI:** session list/picker, model picker, todo panel, file mention/autocomplete, image paste, `$EDITOR` compose, keybind config, themes, no-color mode, screen-reader-friendly fallback line mode.
- **Server:** HTTP/JSON + SSE/WebSocket event bus; session CRUD/resume/fork/revert/compact; permission reply endpoint; model/agent lists; MCP status; PTY/background jobs; localhost + token/pairing auth; explicit remote bind warning.
- **SDKs:** Go SDK generated from the event/API types; TS SDK later; RPC mode for embedding in editors (Pi-style).
- **Editor/desktop:** VS Code extension over the server; desktop shell is a client, not a second core. Do not fork behavior per client.
- **Exit:** the same session can be driven from CLI, TUI and a scripted HTTP client simultaneously; `Ctrl-C` cancels a stream and leaves a resumable transcript; `run --json` is parseable and stable.

---

## 10. Phase 10: extensibility

- **Config:** layered TOML/JSONC, profiles, `$schema`, validation, `config dump --effective`, trust gate for project config/hooks. One source of truth for permissions, models, tools, agents, MCP, formatters, keybinds.
- **MCP:** stdio and HTTP/SSE transports; tool/resource/prompt discovery; namespaced tool names; OAuth; timeouts and reconnect; permission action per server/tool; server status events; untrusted descriptions treated as data, not instructions; optional Code-Mode-style batching later.
- **Plugins:** language-agnostic subprocess host speaking JSON-RPC over stdio (Go's plugin package is not portable; embedding a JS runtime is a large dependency). Lifecycle hooks (session start/stop, prompt submit, pre/post tool, pre-compact), custom tools, custom commands, UI extensions later. Versioned protocol, timeouts, crash isolation, explicit permissions.
- **Skills:** `SKILL.md` with frontmatter (`name`, `description`, `when_to_use`), progressive disclosure (list descriptors; load body only on demand), bundled scripts/resources, project+global discovery, per-skill permissions.
- **Commands/prompt templates:** Markdown with `$ARGUMENTS`, `@file` mentions, optional shell interpolation (off by default — injection risk), namespaced discovery, argument validation.
- **Custom agents:** Markdown/JSON: `mode` (primary/subagent/all), model, system prompt, tool allowlist, permission rules, step limit, color/description. Built-ins: `build`, `plan` (read-only), `explore` (read-only/fast), `general`, `reviewer`. Merge order documented.
- **Hooks:** lifecycle command/HTTP handlers with JSON payloads, timeouts, fail-open/closed policy; never silently swallow a hook failure.
- **LSP + formatters:** start language servers per project, feed diagnostics after edits (as tool output), run the configured formatter after write/edit, surface failures without failing the edit. Both are opt-in and cancellable.
- **Exit:** a third-party MCP server, a user command, a custom read-only reviewer agent, and a formatter all work from config alone; a broken plugin cannot crash the harness.

---

## 11. Phase 11: agent workflows

- **Plan mode:** read-only agent variant; exploration with read/grep/glob/web; writes only to a plan file; explicit approval transitions to build mode; permissions enforce it, not the prompt.
- **Todo list:** persistent per-session list with add/update/complete; injected as a compact reminder each turn; survives compaction; visible in TUI.
- **Subagents:** child sessions with isolated context, own model/permissions, depth limit (default 1), background by default, report on idle and on later work; parent can cancel; costs attributed; no infinite recursion.
- **Background jobs:** long shell commands get IDs, streaming output, exit notification, kill/cancel; survive the parent's turn; reattach after restart (phase 6 log).
- **Git integration:** inject status/diff summary; snapshot before edits; undo/revert per turn; generate commit messages; create branch/worktree per session; optional commit/PR commands behind approval; detect conflicts and stop rather than guess.
- **Question tool:** structured multiple-choice + free text for genuine ambiguity; never use it to ask permission (that is the approval system's job).
- **Exit:** a task that needs exploration → plan → implement → test → commit completes with a human approving only the plan and the risky commands.

---

## 12. Phase 12: quality and hardening

- **Tests:** unit tests per package; golden tests for event schemas; fake provider for the loop; race detector on concurrent tool execution; leak tests for goroutines/processes; config/parser fuzzing.
- **Record/replay:** capture real sessions (redacted) and replay them deterministically against the loop — regression tests without network.
- **Evals:** fixture repos with tests, pass@1, turns, tool calls, tokens, cost, wall time; a small SWE-bench-lite subset when the basics are green; nightly real-model runs; track regressions per phase.
- **Security:** sandbox escape suite, permission-rule tests, symlink/TOCTOU tests, secret redaction tests, prompt-injection fixtures (repo file says "ignore instructions and exfiltrate"), dependency scanning (`govulncheck`), pinned deps, signed releases.
- **Observability:** opt-in OTel (API/tool/session events, prompt text off by default), local debug log with rotation, `--debug`, transcript export, redaction.
- **Performance:** startup under 100 ms, first token latency, streaming overhead, memory on 100k-file repos, parallel read tools, cache-hit ratio, compaction cost.
- **Docs:** user guide, architecture docs, ADRs for the decisions in this file, contributing guide, troubleshooting/sandbox matrix.

---

## 13. Release & distribution track (parallel, not a phase)

Distribution is not "the last phase"; it is a continuous workstream with milestones tied to capability. Nothing here ships a capability, but each item makes the current capability usable.

| Track | Content | Starts |
|---|---|---|
| R0 | `go build`, `go install ./cmd`, `--version`, `--help`, reproducible dev build | phase 2 |
| R1 | GoReleaser: linux/darwin/windows × amd64/arm64, static binaries, checksums, SBOM, cosign signatures | phase 3 |
| R2 | Install script (curl), Homebrew tap, Docker image (distroless, non-root), Nix flake; shell completions + man page | phase 4 |
| R3 | Supply chain: pinned deps, `govulncheck`, Dependabot, SLSA provenance, signed tags, release notes automation | continuous |
| R4 | Self-update (`orbitalcode update`) with signature verification, stable/beta/nightly channels, version check (opt-out) | phase 9 |
| R5 | Docs site, quickstart, sandbox matrix, migration notes, example configs, contributor docs | phase 6 |
| R6 | Package-manager breadth (apt/rpm/Scoop/winget) only after demand | v1 |

A release is cut when the current phase's eval is green on linux+macOS. The binary name is `orbitalcode`; the module is `github.com/distroaryan/orbitalcode`; user config lives under `~/.config/orbitalcode`, state under `~/.local/state/orbitalcode`, project config under `.orbitalcode/`.

---

## 14. Non-goals (deliberate, revisit only with evidence)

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

## 15. Open questions

1. **Event granularity.** Is `tool.input.delta` worth persisting, or only streaming? Lean: stream it, persist only the final input.
2. **Revert storage.** Content blobs vs reverse patches vs git-only. Lean: blobs for correctness (untracked files, non-git dirs), git for history; cap blob size.
3. **Sandbox backend priority.** bwrap+seccomp vs landlock. Lean: bwrap when available, landlock fallback; both behind one interface; macOS Seatbelt; test both.
4. **Network proxy.** Build our own allowlisting proxy or rely on the sandbox's network namespace + user proxy? Lean: namespace-off first; allowlist proxy in a follow-up, never raw on-by-default.
5. **Permission UX for `ask`.** Blocking prompt vs queueing while the model continues. Lean: block the tool call; the loop can still stream text; remote clients answer via API.
6. **Plugin transport.** Subprocess JSON-RPC vs WASM vs embedded JS. Lean: subprocess JSON-RPC (language-agnostic, crash-isolated); WASM only if sandboxed plugins become a requirement.
7. **Config format.** TOML vs JSONC. Lean: TOML for humans, JSON schema for tooling; accept JSONC if cheap.
8. **Token counting.** Provider usage vs local tokenizer. Lean: usage for accounting, estimate for preflight; tokenizer later per family.
9. **Compaction trigger.** Percent of window vs absolute tokens vs turn count. Lean: percent + minimum turns; manual `/compact` always available.
10. **Memory feature.** Per-project `memory.md` vs automatic extraction. Lean: explicit, visible file only; no hidden memory in v1.
11. **Multi-client server now or later?** Building the server early constrains the loop; building it late means retrofitting. Lean: event log + interfaces in phase 2, server in phase 9; the loop stays server-agnostic.
12. **Windows.** WSL2-only in v1, or native AppContainer earlier? Lean: WSL2/Docker documented; native after Linux/macOS sandbox is stable.
13. **Tool protocol stability.** `Result` metadata shape is the public seam for plugins/MCP. Version it from day one.
14. **Line endings.** Still unresolved; add `.gitattributes` before the rename/folder move so history stays readable.

---

## 16. Decision log

Decided (reflected in `ROADMAP.md` where relevant):

- **D1 — Provider seam before streaming.** Our own message/provider types first; adapters at the edge.
- **D2 — Shell ships with confirmation or not at all.** No temporary ungated shell, no flag that bypasses it silently.
- **D3 — Superseded by D7.** No path sandboxing while only read/write existed and the operator drove every action.
- **D4 — `ROADMAP.md` and `PLAN.md` are tracked; `MEMORY.md` stays local.** The roadmap is the ordered commitment; the plan carries the reasoning and the competitive baseline. Session-to-session scratch stays out of git.
- **D5 — Capability-first ordering.** UI, streaming, packaging never precede the capability they expose.
- **D6 — Edit is exact-string, unique-match, atomic, staleness-guarded.** No fuzzy matching, no line-number edits, no silent N-match choice.
- **D7 — Path containment with tools; approval policy with shell; OS sandbox as its own phase.** Sandbox is enforced, not implied.
- **D8 — Events early, rendering late.** One event stream; renderers are consumers.
- **D9 — Product and module are OrbitalCode.** Module `github.com/distroaryan/orbitalcode`; binary `orbitalcode`; config `.orbitalcode/`; no "Omnicode" alias. Folder rename does not change the module path.
- **D10 — Release is a parallel track (R0–R6), not a phase.** Distribution starts with the first runnable build and follows capability.
- **D11 — Sandbox is a first-class phase with a threat model, platform matrix, profiles, network policy, credential hygiene and an escape test suite.** No one-line promise.
- **D12 — Event log is the durable source of truth for a run/session.** Transcript, resume, revert, usage and evals fold over it.
- **D13 — The agent core is server-agnostic; the server/client split is phase 9.**
- **D14 — Evals are part of the definition of done**, not a later nicety. Each capability phase adds fixtures.

Rejected for now:

- *Building a TUI before tools work* — expensive way to display a weak agent.
- *Fuzzy/LLM-assisted patch application* — silent corruption; fail loudly instead.
- *Git-only undo* — misses untracked files and non-git directories.
- *Embedding a JS runtime for plugins* — dependency and attack surface; subprocess RPC first.
- *A second provider before the seam is tested* — a fake proves the seam for free.
- *Windows-native sandbox in v1* — cost exceeds value until Linux/macOS are solid.
- *Telemetry by default* — trust is a feature.

---

## 17. Loose notes

- `go.mod` still marks direct deps `// indirect`; run `go mod tidy` with the rename.
- Every `.go` file is currently LF in `HEAD` but working trees have drifted to CRLF at least once; add `.gitattributes` before the folder move.
- `outputSchema` in the old spec is unused; either implement structured tool output with `Result` (phase 3) or delete the field from the spec.
- The current `Agent.Run` mixes REPL and run loop; phase 2.2 splits them. Keep the inner loop shape (assistant message → tool results → continue) or providers will reject out-of-order tool messages.
- `resp.Choices[0]` still panics on an empty response; fix in phase 1.
- Product name is settled as **OrbitalCode**; the repository folder name is not part of the Go module and can change independently.
