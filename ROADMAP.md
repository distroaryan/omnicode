# ROADMAP.md

Tracks implemented features and planned future changes for **OrbitalCode**.

## Status Legend

- `[x]` Implemented and verified in the current codebase
- `[ ]` Planned / not yet implemented

---

## Implemented So Far

- [x] **Config loading** (`internal/config`): loads `.env` (optional) via `godotenv`, requires `GROQ_API_KEY`, defaults `MODEL` (`openai/gpt-oss-120b`) and `GROQ_BASE_URL` (`https://api.groq.com/openai/v1`).
- [x] **OpenAI-compatible client** (`cmd/main.go`): initializes `*openai.Client` via `sashabaranov/go-openai`.
- [x] **Interactive REPL** (`cmd/main.go`, `internal/agent`): reads user prompts from `stdin` (`You:`), exits on `exit`, `quit`, or EOF.
- [x] **Agentic tool loop** (`internal/agent`): sends conversation history + tool schemas, executes requested tool calls, appends `role: tool` results with matching `ToolCallID`, and loops until the model responds without tool calls.
- [x] **Conversational tool errors** (`internal/agent`): unknown tool names and tool execution errors are returned to the model as tool output strings rather than crashing the loop.
- [x] **Tool registry shape** (`internal/tool`): `ToolDefinition` bundling `Name`, `Description`, `Parameters` (`jsonschema.Definition`), and `Execute`.
- [x] **`read_file` tool** (`internal/tool/read_file.go`): reads a file's full contents from disk.
- [x] **`write_file` tool** (`internal/tool/write_file.go`): creates parent directories if needed and writes/overwrites a file.

---

## Future Changes

### 1. Stability & Safety Fixes
- [x] Guard `resp.Choices[0]` against empty provider responses.
- [x] Skip empty user input in the REPL instead of sending blank prompts to the LLM.
- [x] Check `scanner.Err()` in `cmd/main.go` and increase the scanner buffer size beyond 64 KiB.
- [x] Wire `signal.NotifyContext` for `SIGINT`/`SIGTERM` cancellation and add HTTP request timeouts.
- [x] Add a max-turns guard to the inner agentic loop to prevent infinite tool-call loops.
- [x] Report LLM call errors in the REPL instead of exiting `Run`.
- [x] Validate `BaseURL` in `internal/config`.
- [x] Add `.gitattributes` to enforce LF line endings.

### 2. Core Runtime & Provider Abstraction (Next)
- [ ] Define provider-neutral message/content types and a `Provider` interface (`Complete` and `Stream`).
- [ ] Move `go-openai` and `ToOpenAITool()` out of `internal/agent` and `internal/tool` into an OpenAI-compatible provider adapter.
- [ ] Generalize `GROQ_API_KEY` and `GROQ_BASE_URL` env vars in `internal/config` for provider-agnostic use.
- [ ] Decouple single-turn `Agent.Run(ctx, task)` from the outer REPL loop and introduce a structured event stream (`text_delta`, `tool_call`, `tool_result`, `error`, `run_end`).
- [ ] Add unit tests for the agent loop and tools using a stub/fake provider (no network required).

### 3. Inspect & Edit Tools
- [x] Pass `context.Context` and a tool `Env` (`WorkDir`, path containment) into `Execute`.
- [x] Upgrade `read_file` with `offset`/`limit` line pagination, line numbers, size caps, and binary/directory checks.
- [x] Add `edit_file` (exact-match replacement with uniqueness check).
- [ ] Use atomic writes for `write_file`/`edit_file` and surface a diff preview when overwriting existing files.
- [x] Add `list_dir`, `grep`, and `glob` tools.

### 4. Execution, Approvals & Sandboxing
- [x] Add an approval/confirmation gate (`Env.Approve`) before shell commands.
- [x] Add `run_shell` (with working directory, timeout, output cap, destructive-command block, and process-group kill).
- [ ] Add `webfetch`.
- [ ] Enforce protected paths (e.g., `.env`, `.git`, credential directories) on top of workspace path containment.
- [ ] Add OS-level sandboxing for shell execution.

### 5. Sessions, Context & CLI Polish
- [ ] Add streaming terminal output (token deltas, tool call status, diffs).
- [ ] Add non-interactive CLI mode (`orbitalcode run "<task>"`) and CLI flags (`--model`, `--help`, `--version`).
- [ ] Add session persistence (save/resume conversations) and token/context-window management (truncation and compaction).
- [ ] Support additional providers (Anthropic, Google, local Ollama/vLLM) and retry/backoff handling.
