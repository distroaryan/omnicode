# ROADMAP.md

Phase-by-phase implementation plan for **OrbitalCode** (`orbitalcode`), a provider-agnostic agentic coding harness in Go.

This is the durable, tracked view of *what order we build in* and *what "done" means*. [ARCHITECTURE.md](ARCHITECTURE.md) holds the spec for the agent entities; [CONTEXT.md](CONTEXT.md) records where we are; [PLAN.md](PLAN.md) holds the long-form design, trade-offs and the competitive capability baseline.

## How to read this roadmap

- Phases are ordered by **capability and risk**, not by UI polish.
- A phase ships only when its **exit criteria** are demonstrable and its tests/evals pass.
- Every phase adds tests for what it claims. A tool without a test is not done.
- **Release engineering is a parallel track (R0–R6)**, not a phase at the end.
- The module is `github.com/distroaryan/orbitalcode`; the binary is `orbitalcode`; user config is `~/.config/orbitalcode`; project config is `.orbitalcode/`; state is `~/.local/state/orbitalcode`. The repository folder name is independent of all of these.

## Status legend

| Mark | Meaning |
|---|---|
| `[x]` | Done and verified (`go build ./...` passes, works in a real run) |
| `[~]` | Partial / exists but incomplete or uncommitted |
| `[ ]` | Not started |
| `[!]` | Blocked on a decision (see [PLAN.md](PLAN.md)) |

**Current phase: Phase 1 leftovers → Phase 2 — Runtime core → Phase 3 — Inspect & edit core (next capability)**

### Coverage at a glance

| Area | Today | Target phase |
|---|---|---|
| Loop, provider seam, events, cancel, budgets | chat loop only | 2 |
| Read / edit / search / list tools | whole-file read+write only | 3 |
| Shell, approvals, audit | none | 4 |
| OS sandbox, network policy, credential hygiene | none | 5 |
| Durable sessions, resume, fork, revert, worktrees | none | 6 |
| Token accounting, truncation, compaction, instructions | none | 7 |
| Multi-provider, model registry, auth, routing, retries | one Groq client | 8 |
| Non-interactive CLI, TUI, streaming, server, SDK | REPL prints blobs | 9 |
| Config layering, MCP, plugins, skills, commands, agents, hooks, LSP | none | 10 |
| Plan mode, todos, subagents, background jobs, git/PR | none | 11 |
| Evals, record/replay, security tests, telemetry, performance | none | 12 |
| Binaries, installers, signing, docs, self-update | none | R0–R6 |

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

**Exit:** an operator can ask the agent to read and write a file and it does.

---

## Phase 1 — Tooling & safety basics 🚧

Make the existing surface honest before adding more.

- [x] `write_file` committed and registered
- [x] `go vet ./...` clean
- [x] Tool errors stay conversational — unknown tool names and failed `Execute` calls return an error string to the model instead of aborting the run
- [ ] `resp.Choices[0]` length-guarded; empty choices become a retryable provider error, not a panic
- [ ] Decide `outputSchema`: implement structured results in Phase 3 or delete it from the spec
- [ ] Add `.gitattributes` and settle the line-ending policy
- [ ] `go mod tidy` after the module rename (deps are still marked `// indirect`)

**Exit:** tools behave predictably and a malformed provider response cannot crash the process.

---

## Phase 2 — Runtime core (slim) 🚧

The unglamorous seam everything later attaches to. Deliberately small: no token budgets, no flags, no rendering.

- [ ] **2.1 Message + provider types** — provider-neutral `Message`, `ContentBlock`, `Usage`, `StopReason`, `CompletionRequest/Response`; `Provider` interface with `Complete` and capability metadata (D1)
- [ ] **2.2 Provider adapter** — move `*openai.Client` and `ToOpenAITool` into `internal/provider/openai`; no `openai` type outside it
- [ ] **2.3 Events** — `internal/event`: typed `AgentEvent`, in-memory bus/sink, run/step/tool/text/turn/run-end/error events; one emitter, many consumers (D8, D12)
- [ ] **2.4 Split the loops** — `Agent.Run(ctx, task)` performs one run; the CLI owns the REPL. Inner loop shape unchanged.
- [ ] **2.5 Cancellation** — `signal.NotifyContext`; `ctx` through every blocking call; `run.ended{aborted}`; partial transcript valid
- [ ] **2.6 Hard stops** — `maxTurns`, `maxSeconds`; `StopReason` gains `budget_exceeded`; clean `run.ended`
- [ ] **2.7 Stub provider + loop tests** — fake provider drives text, tool calls, unknown tool, provider error, cancellation, budget
- [ ] **2.8 Panic hygiene** — recover only at run boundaries; emit `error`; never leave a half-written tool-call pair

**Exit:** `go test ./internal/...` is green with no network; `Ctrl-C` mid-run exits cleanly; REPL behavior is unchanged; no provider SDK type leaks outside its adapter; a single run can be driven by a test without stdin.

---

## Phase 3 — Inspect & edit core ⬅️ NEXT

The capability a coding harness exists for: locate code, read it precisely, change it in place, with proof it did not rewrite everything.

- [ ] **3.0 Stable tool protocol** — `Tool` interface with `Result{Content, IsError, Metadata}`, `ReadOnly`, `Destructive`, `Execute(ctx, input, *Env)`; `Env{WorkDir, SessionID, Log}`; path resolver that rejects `..`/symlink escapes; update `read_file`/`write_file`
- [ ] **3.1 `read_file`** — `offset`/`limit`, 5-digit line numbers, 2000-line/50 KiB page cap, 2000-char line clip, binary/media detection, directory hint, file hash recorded for staleness checks
- [ ] **3.2 `edit_file`** — exact `old_string` → `new_string`; unique match required; 0/N matches error with count and "re-read" guidance; `replace_all`; staleness guard (mtime+size+hash); atomic temp-file+rename; preserve mode, EOL style, BOM, trailing newline; return line number + diff metadata (D6)
- [ ] **3.3 `list_dir`** — non-recursive, dirs first, sizes, skips `.git`/ignored, cap + truncation marker
- [ ] **3.4 `grep`** — regex/literal, `path`, `glob`, `case_insensitive`, `context`, `limit` (100), `file:line:text`, `.gitignore`-aware walk, binary/size skips, 30 s timeout; `rg --json` fast path behind `internal/search`, pure-Go fallback
- [ ] **3.5 `glob`** — pattern/path/hidden/limit, sorted, cap
- [ ] **3.6 Tests** — happy path, bad JSON, missing file, directory-as-file, 0/1/N matches, `replace_all`, CRLF/BOM/unicode preservation, path and symlink escape, read pagination, grep caps/timeout, binary rejection
- [ ] **3.7 Eval fixtures** — one-line fix in a 400-line file; failing test in a 3-file package; symbol rename across 4 files; runner records turns, calls, bytes rewritten
- [ ] **3.8 Parallel reads** — execute read-only calls concurrently with a bounded pool; results ordered to match tool calls

**Exit:** on a fixture repo, the agent fixes a failing test via `grep` → `read` → `edit`, the transcript shows no whole-file `write_file` of an existing file, and a one-line fix changes only the intended lines.

---

## Phase 4 — Execution & approvals 🚧

The biggest capability jump and the biggest risk jump, with a real gate in front of it.

- [ ] **4.1 Permission engine** — ordered `(action, resource, effect)` rules, last-match-wins; actions for read/edit/glob/grep/shell/webfetch/websearch/skill/subagent/question/external_directory/MCP tool; `*`/`?` wildcards; `~`/`$HOME` expansion for paths; path normalization
- [ ] **4.2 Defaults + layering** — default allow for in-workdir read/edit; `.env*` ask/deny; external dirs ask; unknown → ask, never allow; global/project/agent rule merge; org/system hard-deny policy that project config cannot override
- [ ] **4.3 Shell scanner** — split `;`, `&&`, `||`, pipes, subshells, `env`, `cd`, `xargs`; evaluate each segment; unparseable commands need whole-command approval; with a possible deny rule, fail closed
- [ ] **4.4 Approval UX** — once / always / reject+feedback; saved project-scoped approvals; diff preview before file mutation; non-interactive `ask` = deny
- [ ] **4.5 `run_shell`** — `bash -lc`, `workdir` under the work dir, `timeout_ms` with a hard cap, output byte cap + managed full output, exit code, process-group kill on cancel/timeout, explicit "runs arbitrary commands" description (D2)
- [ ] **4.6 `webfetch`** — http/https only, markdown/text/html, 120 s cap, size cap, non-2xx as tool output, redirect limit, no binary
- [ ] **4.7 Protected paths** — `.git`, `.env*`, `.ssh`, `.aws`, cloud credential dirs, harness state; read-only or denied by default
- [ ] **4.8 Audit log** — every request/decision/command with source, resource, timestamp; secret redaction; `orbitalcode audit` to inspect
- [ ] **4.9 Eval #2** — run the suite, read the failure, patch, re-run until green, with command approvals

**Exit:** the agent fixes a failing test with no human input beyond approving commands; an `ask` command cannot run unapproved; a path outside the work dir cannot be read or written; every executed command is in the audit log.

---

## Phase 5 — Sandbox & isolation 🚧

A phase in its own right. Permissions decide *whether*; the sandbox enforces *what the process can touch* once running. Neither is sufficient alone. Threat model: model error, prompt injection from repo/web content, malicious repo scripts, malicious MCP servers. Out of scope: kernel exploits, a malicious harness binary.

- [ ] **5.1 Sandbox interface + profiles** — `read-only`, `workspace-write` (default), `custom`, `danger-full-access`; backend detection; per-agent profile; explicit "no backend available" warning
- [ ] **5.2 Linux backend** — bubblewrap namespaces + seccomp; session/process group; rlimits/cgroup v2; landlock fallback; handle unprivileged-userns/AppArmor restrictions; document missing-`bwrap` fallback
- [ ] **5.3 macOS backend** — Seatbelt/SBPL via `sandbox-exec`: deny default, allow system/toolchain reads, write only work dir+tmp, deny network, minimal mach lookups; track `sandbox-exec` deprecation
- [ ] **5.4 Windows/WSL** — detect WSL2 and use the Linux backend; native Windows not v1 (document AppContainer path); container fallback
- [ ] **5.5 Filesystem enforcement** — bind-mount allowed roots; protect `.git`, `.env*`, SSH/GPG/cloud configs, harness state; tmpfs scratch; mask `/proc`/`/sys` surfaces; no raw devices/arbitrary sockets
- [ ] **5.6 Network policy** — off by default; unrestricted only with an explicit flag; allowlist proxy with exact host, `*.` subdomain, `**.` apex+subdomain rules, deny-wins, global `*` allow only; block loopback/private/link-local unless explicit; unix-socket allowlist; DNS classification + rebinding best effort
- [ ] **5.7 Credential hygiene** — scrub `*KEY*`/`*SECRET*`/`*TOKEN*` and cloud vars; forward only an allowlist; never mount provider auth into the sandbox; redact env in logs/events
- [ ] **5.8 Process control** — kill whole process tree on cancel/timeout; CPU/memory/fd limits; no orphaned children; bounded output; PTY deferred to Phase 11
- [ ] **5.9 Elevation UX** — sandbox denial emits a structured event and offers retry-once / widen-profile / cancel; never auto-escalate; saved escalations explicit and scoped
- [ ] **5.10 Diagnostics + escape suite** — `orbitalcode sandbox status` and `sandbox test` canaries (write outside, read `.ssh`, network, fork bomb, socket, env leak); automated suite in CI on Linux+macOS
- [ ] **5.11 Docs** — threat model, platform matrix, degradation policy, container/devcontainer fallback; never claim isolation that is not enforced
- [ ] **5.12 (optional) Auto-review** — route eligible approval requests to a reviewer model with a documented fail-closed policy; never a substitute for the sandbox

**Exit:** under `workspace-write`, a command cannot write outside the work dir, reach the network, or read SSH/cloud credentials; the escape suite passes on Linux and macOS; denial surfaces a clear escalation prompt; unsupported platforms warn instead of pretending.

---

## Phase 6 — Sessions & durability 🚧

- [ ] **6.1 Event log store** — `events.jsonl` with `schemaVersion`, `seq`, `sessionID`, `runID`, `ts`; append-only; redaction before write; atomic append/fsync policy
- [ ] **6.2 Replay + resume** — `state = fold(events)`; validate schema; mark interrupted tool calls; restore cwd/model/agent; `--continue`, `--session <id>`
- [ ] **6.3 Session lifecycle** — create, auto-title (small model), rename, archive, delete with confirmation, list with cwd/branch/activity/token totals; project index
- [ ] **6.4 Fork** — copy events to a boundary into a new session; document shared worktree; optional "fork into new worktree"
- [ ] **6.5 Checkpoints + revert** — content-addressed blobs before first file mutation per turn; staged revert with diff; commit/clear; works for untracked files and non-git dirs; size caps
- [ ] **6.6 Worktrees** — create/list/remove; move session into worktree; one branch per task; refuse dirty removal without `--force`
- [ ] **6.7 Export/import/share** — Markdown transcript + JSON; redact secrets; optional bundle with diffs
- [ ] **6.8 Concurrency** — one active run per session; queue vs steer semantics; multi-client subscription via the event bus; lock file for single writer
- [ ] **6.9 GC** — prune empty/old sessions, cap log/blob size, retention policy, `sessions prune`
- [ ] **6.10 Crash test** — kill -9 mid-run, restart, resume, verify transcript and file state

**Exit:** kill the process mid-run; `--continue` restores the conversation, marks the interrupted call, and the next turn works; revert restores exact pre-edit bytes; a fork does not mutate the original.

---

## Phase 7 — Context engineering 🚧

Long tasks currently die silently at the context limit.

- [ ] **7.1 Usage + cost** — normalize provider usage per turn/run/session; small overridable price table; cost in `run.ended` and `sessions list`
- [ ] **7.2 Window budget** — model context window + output reserve; preflight estimate; `context_exceeded` stop instead of a provider 400
- [ ] **7.3 Truncation** — per-tool line/byte caps; head+tail; full output in managed storage with a path the `read` tool can page; explicit truncation markers
- [ ] **7.4 Compaction ladder** — clip tool output → drop stale tool results → summarize old turns with a dedicated summarizer agent → stop cleanly; structured summary (goal, constraints, decisions, files, commands, open tasks, next step); keep system/tools/latest user/last tool pairs; never split tool-call pairs
- [ ] **7.5 Instructions hierarchy** — `AGENTS.md`/`ORBITALCODE.md`/`CLAUDE.md` global → repo root → cwd; dedupe, size cap, precedence, re-read on change
- [ ] **7.6 Environment block** — cwd, git branch + status summary, platform, date, model, tool list; stable ordering for prompt caching
- [ ] **7.7 Memory (optional, off by default)** — visible per-project `memory.md`; explicit tool to append; loaded on start; user-editable
- [ ] **7.8 Cache discipline** — stable prefix ordering, no rewriting early messages, provider cache breakpoints where needed
- [ ] **7.9 Tests** — synthetic long transcript compacts under a stub; budget stops cleanly; instructions precedence; truncation/page round-trip

**Exit:** a 40+ turn task stays under the window, compaction preserves goal/open tasks, usage and cost are reported, and repo instructions are followed without restating them.

---

## Phase 8 — Providers & model routing 🚧

- [ ] **8.1 Provider contract** — `Complete` + `Stream`, capabilities (`tools`, `vision`, `reasoning`, `cache`, `maxOutput`), normalized stop reasons/usage, error taxonomy (`auth`, `rate_limit`, `context`, `transient`, `invalid`)
- [ ] **8.2 OpenAI-compatible hardening** — base URL, headers, proxy, TLS, custom body overlays, local Ollama/vLLM; conformance tests
- [ ] **8.3 Anthropic adapter** — messages/tool_use/tool_result, thinking blocks preserved across turns, cache control, images/PDF
- [ ] **8.4 Optional Google adapter** — after the first two are stable
- [ ] **8.5 Model registry** — `provider/model#variant`: context window, output cap, pricing, capabilities, reasoning effort; roles `main`, `small`, `summarizer`, `title`, `reviewer`; unknown model fails loudly
- [ ] **8.6 Auth** — env/config keys first, OS keyring later, OAuth device flow for eligible providers; `auth list/login/logout`; no plaintext secret persistence; redaction
- [ ] **8.7 Routing + resilience** — default/per-agent/per-task model; fallback chain on transient/auth failure with notice; jittered exponential backoff; rate-limit respect; timeouts; never silently downgrade
- [ ] **8.8 Streaming semantics** — text/reasoning/tool-input deltas; buffer partial tool JSON; cancel leaves consistent transcript; mid-stream error is retryable
- [ ] **8.9 Conformance suite** — fake provider + recorded fixtures; switch Groq → local OpenAI-compatible → Anthropic by config only

**Exit:** the same task runs on two providers with no core changes; a forced 429 retries then falls back with a visible notice; usage/cost match provider numbers; no provider type outside its adapter.

---

## Phase 9 — Interfaces, streaming & server 🚧

- [ ] **9.1 Non-interactive CLI** — `orbitalcode run "<task>"`, stdin piping, `--json` NDJSON events, output formats, exit codes (0 success, 1 error, 2 usage, 3 aborted/budget), policy flags
- [ ] **9.2 Renderer** — event-driven; streaming markdown, tool cards (args/duration/truncated output), permission modal, diff view, token/cost footer, spinner, completion/approval notifications
- [ ] **9.3 TUI** — session list/picker, model picker, todo panel, file mentions, image paste, `$EDITOR` compose, keybinds, themes, no-color/screen-reader line mode
- [ ] **9.4 Server** — local HTTP/JSON + SSE/WebSocket bus; session CRUD/resume/fork/revert/compact; permission replies; model/agent/MCP status; localhost + token/pairing auth; explicit remote-bind warning
- [ ] **9.5 SDK / RPC** — Go SDK first, TS SDK later; embedding/RPC mode for editors
- [ ] **9.6 Background/PTY API** — job list/cancel/output; PTY create/attach for interactive commands
- [ ] **9.7 Editor integration** — VS Code extension over the server; desktop/web as clients of the same core
- [ ] **9.8 Interaction** — attachments, `@file` mentions, clipboard, notifications
- [ ] **9.9 Tests** — CLI/TUI/server share one event log; `run --json` schema is stable and parseable

**Exit:** the same session is driven from CLI, TUI and a scripted HTTP client; `Ctrl-C` during a stream stops promptly with a resumable transcript; `run --json` is stable.

---

## Phase 10 — Extensibility 🚧

- [ ] **10.1 Config** — layered TOML/JSONC: system → user → project → profile → flags; `$schema`, validation, env interpolation, `config dump --effective`; trust gate for project config/hooks
- [ ] **10.2 MCP stdio** — discovery, namespaced tools, timeouts, reconnect, status events, permission mapping
- [ ] **10.3 MCP HTTP/SSE** — resources, prompts, OAuth, server auth, untrusted descriptions handled as data
- [ ] **10.4 Plugins** — subprocess JSON-RPC host (language-agnostic, crash-isolated); lifecycle hooks, custom tools/commands; versioned protocol; timeouts; explicit permissions
- [ ] **10.5 Skills** — `SKILL.md` frontmatter, progressive disclosure, bundled resources, global/project discovery, per-skill permissions
- [ ] **10.6 Commands / prompt templates** — Markdown with `$ARGUMENTS`, `@file`, namespaced discovery, argument validation; shell interpolation off by default
- [ ] **10.7 Custom agents** — markdown/JSON: mode, model, prompt, tools, permissions, steps, color/description; built-ins `build`, `plan`, `explore`, `general`, `reviewer`; documented merge order
- [ ] **10.8 Hooks** — session start/stop, prompt submit, pre/post tool, pre-compact; command/HTTP handlers; timeouts; fail-open/closed policy
- [ ] **10.9 LSP** — per-project servers, diagnostics fed back after edits, cancellable, degraded mode when absent
- [ ] **10.10 Formatters** — run configured formatter after write/edit; failures surfaced, edit not failed
- [ ] **10.11 Web search** — pluggable search provider behind a permission action; results treated as untrusted data; off unless configured
- [ ] **10.12 Tests** — broken plugin/MCP server cannot crash the harness; config precedence; skill loading; agent merge order

**Exit:** a third-party MCP server, a user command, a custom read-only reviewer agent and a formatter all work from config alone.

---

## Phase 11 — Agent workflows 🚧

- [ ] **11.1 Plan mode** — read-only agent; exploration with read/grep/glob/web; writes only to a plan file; explicit approve → build; enforced by permissions, not prompt text
- [ ] **11.2 Todos** — persistent per-session list; add/update/complete; compact reminder each turn; survives compaction; visible in TUI
- [ ] **11.3 Subagents** — child sessions with isolated context, own model/permissions; depth limit 1; background; report on idle and later work; cancel; cost attribution
- [ ] **11.4 Background jobs** — IDs, streaming output, exit notification, cancel/kill; survive the parent turn; reattach after restart
- [ ] **11.5 Git awareness** — status/diff summary in context; branch/head detection
- [ ] **11.6 Checkpoint integration** — auto-snapshot before edits; per-turn undo/revert; conflict handling
- [ ] **11.7 Commit / PR** — message generation, commit and PR behind approval; never force-push; detect and stop on conflicts
- [ ] **11.8 Question tool** — structured multiple-choice + free text for ambiguity; never used for permission
- [ ] **11.9 Eval #3** — explore → plan → implement → test → commit with only plan/risky-command approvals

**Exit:** a multi-file task completes end to end with a plan, passing tests, and a reviewable commit; subagents cannot exceed depth 1 or their permissions.

---

## Phase 12 — Quality & hardening 🚧

- [ ] **12.1 Test foundation** — unit tests per package; golden event-schema tests; fake provider for the loop; race detector; goroutine/process leak tests
- [ ] **12.2 Record/replay** — redacted real sessions replay deterministically without network
- [ ] **12.3 Evals** — fixture repos + tests; pass@1, turns, tool calls, tokens, cost, wall time; nightly real-model run; per-phase regression tracking
- [ ] **12.4 Security suite** — sandbox escapes, permission rules, symlink/TOCTOU, secret redaction, prompt-injection fixtures, `govulncheck`
- [ ] **12.5 Fuzzing** — config parsers, patch/edit inputs, MCP/plugin messages
- [ ] **12.6 Observability** — opt-in OTel (prompt text off by default), debug log with rotation, `--debug`, transcript export
- [ ] **12.7 Performance** — startup, first token, streaming overhead, memory on large repos, parallel reads, cache-hit ratio, compaction cost
- [ ] **12.8 Docs + ADRs** — user guide, architecture, sandbox matrix, migration notes, contributing

**Exit:** CI runs unit+eval+security suites on Linux and macOS; a recorded session reproduces a bug; performance numbers are tracked per release.

---

## Release & distribution track (parallel)

Not a phase. Each item follows the capability it packages. A release is cut when the current phase's eval is green on Linux and macOS.

- [ ] **R0 — Dev ergonomics** (after Phase 2): `go build ./...`, `go install ./cmd`, `orbitalcode --version/--help`, reproducible local build script
- [ ] **R1 — Binaries** (after Phase 3): GoReleaser for linux/darwin/windows × amd64/arm64; static binaries; checksums; SBOM; cosign signatures
- [ ] **R2 — Install channels** (after Phase 4): curl install script, Homebrew tap, distroless non-root Docker image, Nix flake, shell completions, man page
- [ ] **R3 — Supply chain** (continuous): pinned direct deps, `govulncheck`, Dependabot/Renovate, SLSA provenance, signed tags, automated release notes
- [ ] **R4 — Updates** (after Phase 9): `orbitalcode update` with signature verification; stable/beta/nightly channels; opt-out version check
- [ ] **R5 — Documentation** (from Phase 6): docs site, quickstart, sandbox/platform matrix, config reference, migration notes, examples
- [ ] **R6 — Package managers** (v1, on demand): apt/rpm, Scoop/winget, AUR

**Definition of a shippable release:** `go build ./...` and `go vet ./...` clean; tests and current eval green on Linux+macOS; no known critical security issue; docs describe only implemented features; version and changelog updated.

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
| 2026-11-23 | **Expanded to the full harness surface.** Added Phase 5 (sandbox as a first-class phase: profiles, platform matrix, network policy, credential hygiene, escape suite), Phase 6 (sessions, resume, fork, revert, worktrees), Phase 7 (context/compaction/instructions), Phase 8 (providers/routing), Phase 9 (TUI/server/SDK), Phase 10 (MCP/plugins/skills/agents/hooks/LSP), Phase 11 (plan mode/subagents/git), Phase 12 (evals/security/telemetry). Distribution became a parallel R0–R6 track instead of a terminal phase. Added coverage table and invariants. Product renamed to OrbitalCode with module `github.com/distroaryan/orbitalcode`. |
