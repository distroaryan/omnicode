# ROADMAP.md

Phase-by-phase implementation plan for **Orbital Code** (Omnicode).

This is the durable, tracked view of *what order we build in*. [ARCHITECTURE.md](ARCHITECTURE.md) defines *what* gets built; [CONTEXT.md](CONTEXT.md) records *where we are*. Update this file when a phase ships or the order changes.

## Status legend

| Mark | Meaning |
|---|---|
| `[x]` | Done and verified (`go build ./...` passes, works in a real run) |
| `[~]` | Partial / exists but incomplete or uncommitted |
| `[ ]` | Not started |
| `[!]` | Blocked on a decision (see [PLAN.md](PLAN.md)) |

**Current phase: Phase 1 leftovers → Phase 2 — Loop core**

---

## Phase 0 — Foundation ✅

Minimal working harness: one model call, two tools, a REPL.

- [x] `internal/config` — load `GROQ_API_KEY`, `MODEL`, `GROQ_BASE_URL` from env / `.env`
- [x] OpenAI-compatible client pointed at Groq
- [x] Interactive REPL (`You:`, `exit` / `quit`)
- [x] `tool.ToolDefinition` (name + description + JSON Schema + `Execute`)
- [x] `read_file`
- [x] `write_file` (with parent-dir creation), registered in `cmd/main.go`
- [x] Inner agentic loop: model → tool calls → tool results → model, until no tool calls
- [x] System prompt describing the agent and its tool use
- [x] Git hygiene: `.env` untracked + ignored, and purged from `master` history, `index.html` ignored

**Exit:** an operator can ask the agent to read and write a file and it does.

---

## Phase 1 — Tooling & safety basics 🚧

Make the tool surface honest before making the loop fancy.

- [x] `write_file` committed and registered
- [x] `go vet ./...` clean (`fmt.Println` redundant-newline fix)
- [ ] `resp.Choices[0]` length-guarded (panics on a provider returning zero choices)
- [ ] Tool errors never abort the run — verify unknown-tool-name path returns a string to the model
- [ ] Decide `outputSchema`: implement it or drop it from the spec (see `PLAN.md` Q-note)
- [ ] Confirm repo line-ending policy (see note below)

**Line-ending note:** `AGENTS.md` claims tracked `.go` files are CRLF, but `HEAD` blobs are **LF**. Working-tree files had drifted to CRLF and were normalized back to LF before this commit. Settle the policy in an `.gitattributes` before it causes a whole-repo whitespace commit.

**Exit:** tools behave predictably and a malformed provider response can't crash the process.

---

## Phase 2 — Loop core 🚧

The refactor that everything else hangs off. Order within the phase matters.

- [ ] **2.1 `Provider` interface** — `complete(ctx, CompletionRequest) (CompletionResponse, error)`; own `Message` / `ContentBlock` / `Usage` types; OpenAI translation isolated in one adapter package
- [ ] **2.2 `AgentEvent` stream** — `text_delta`, `tool_call`, `tool_result`, `turn_end`, `run_end`, `error`; `Run` emits, a text renderer prints
- [ ] **2.3 Cancellation** — `signal.NotifyContext(context.Background(), os.Interrupt)` in `cmd/main.go`; `ctx` threaded through every blocking call; emit `run_end{aborted}`
- [ ] **2.4 `Budget`** — `maxTurns`, `maxSeconds`, `maxTokens`; `StopReason` gains `budget_exceeded`; clean `run_end` on exceed
- [ ] **2.5 Stub provider test** — a fake `Provider` driving the loop with no network

**Exit:** loop tests pass against a stub, `Ctrl-C` mid-run exits cleanly with partial output, and no `openai` types leak outside the adapter. `maxUsd` deliberately deferred — pricing tables rot.

---

## Phase 3 — Tool surface 🚧

- [ ] **3.1 `env: {cwd, confirm()}`** — settlement of `PLAN.md` Q4; changes `Execute`'s signature, so do it before adding tools that need it
- [ ] `list_dir`
- [ ] `run_shell` — **gated on `confirm()`; not shipped without it** (D2)
- [ ] `http_get`
- [ ] Per-tool tests: happy path, bad JSON, missing file, nested dir creation, non-zero exit

**Exit:** all five spec tools exist; nothing executes shell or network without consent.

---

## Phase 4 — CLI 🚧

- [ ] `agent run "<task>"` non-interactive mode (no stdin, prints events, meaningful exit code)
- [ ] Flags: `--model`, `--tools`, `--budget-*`
- [ ] Keep the REPL as the default when no task is given

**Exit:** `go run ./cmd run "read go.mod and summarize it"` works unattended and exits non-zero on failure.

---

## Phase 5 — Streaming 🚧

- [ ] Provider streaming adapter (SSE deltas → `text_delta` events)
- [ ] Renderer prints deltas instead of one blob per turn
- [ ] Streaming + cancellation interaction tested (interrupt mid-stream)

**Exit:** output appears token-by-token; `Ctrl-C` during a stream stops promptly and leaves the transcript valid.

---

## Phase 6 — Hardening & distribution 🚧

- [ ] Retry/backoff on rate limits and transient 5xx
- [ ] Timeouts on model calls
- [ ] Real `README.md` — what it is, install, usage, provider config
- [ ] `Dockerfile` and/or build script
- [ ] Resolve the product-name mismatch (module `omniroute` / "Orbital Code" / "Omnicode")
- [ ] Decide on path sandboxing before any unattended usage (D3)

**Exit:** a newcomer clones, builds, and runs a task in under a minute.

---

## Change log

| Date | Change |
|---|---|
| 2026-11-23 | File created. Phases 0–1 backfilled from actual repo state; spec's monolithic "Phase 1" split into loop core / tools / CLI / streaming / hardening. |
| 2026-11-23 | `write_file` committed and registered; `go vet` now clean. `AGENTS.md`, `CONTEXT.md`, `ROADMAP.md` brought under version control. Line-ending drift (worktree CRLF vs `HEAD` LF) normalized back to LF. |
