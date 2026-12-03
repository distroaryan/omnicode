# PLAN.md — Roadmap Phase 3: Inspect & Edit Tools + Tool Environment

This plan covers **Roadmap Phase 3** on top of the current codebase (`cmd/main.go`, `internal/agent/agent.go`, `internal/tool/`). No provider abstraction or REPL refactor is included in this scope; tools continue to use `tool.ToolDefinition` and `jsonschema.Definition`.

---

## 1. Tool Execution Context & Workspace Containment (`internal/tool/tool.go`)

### 1.1 `tool.Env` and `ResolvePath`
- Add an `Env` struct in `internal/tool/tool.go`:
  - `WorkDir string` — cleaned, symlink-resolved root directory for all file operations.
- Add `NewEnv(workDir string) (Env, error)` (resolves `filepath.Abs` and `filepath.EvalSymlinks` on `workDir` and verifies it is a directory).
- Add `(e Env) ResolvePath(p string) (string, error)`:
  - Reject empty paths.
  - Join relative paths with `e.WorkDir`; clean absolute paths with `filepath.Clean`.
  - Resolve symlinks safely so symlinks cannot escape `e.WorkDir`:
    - If the target exists, call `filepath.EvalSymlinks`.
    - If the target does not exist yet (e.g., `write_file` creating a new file/dir), walk up to the deepest existing ancestor, call `filepath.EvalSymlinks` on it, and re-append the remaining path segments.
  - Verify the resolved path equals `e.WorkDir` or lies inside it (`filepath.Rel(e.WorkDir, resolved)` is `"."` or does not start with `".."`). Return a clear error if it escapes.

### 1.2 Update `ToolDefinition.Execute` & Call Sites
- Change `ToolDefinition.Execute` signature from:
  `func(args json.RawMessage) (string, error)`
  to:
  `func(ctx context.Context, env Env, args json.RawMessage) (string, error)`
- Update `internal/agent/agent.go`:
  - Add `env tool.Env` field to `Agent` and accept `env tool.Env` in `agent.New(...)`.
  - Check `ctx.Err()` before each tool call inside the tool-execution loop so `Ctrl-C` interrupts multi-tool turns promptly.
  - Call `t.Execute(ctx, a.env, json.RawMessage(tc.Function.Arguments))`.
- Update `cmd/main.go`:
  - Resolve working directory (`os.Getwd()`), build `env, err := tool.NewEnv(cwd)`, pass `env` to `agent.New(...)`.
  - Register all Phase 3 tools in the `tools` slice: `ReadFileTool`, `WriteFileTool`, `EditFileTool`, `ListDirTool`, `GlobTool`, `GrepTool`.

---

## 2. Shared Tool Helpers (`internal/tool/helpers.go`)

To avoid duplicating logic across tools:
- `isBinaryData(sample []byte) bool`:
  - Checks for NUL (`\x00`) bytes or invalid UTF-8 (ignoring an incomplete trailing rune at the sample boundary) on an initial read buffer (e.g., up to 8 KiB).

---

## 3. Harden Existing Tools

### 3.1 `read_file` (`internal/tool/read_file.go`)
- **Parameters**:
  - `path` (string, required): relative or absolute path within the workspace.
  - `offset` (integer, optional): 1-based starting line number (default `1`; must be `>= 1`).
  - `limit` (integer, optional): maximum lines to return (default `200`, capped at `1000`; must be `>= 1`).
- **Behavior**:
  - Resolve path via `env.ResolvePath`.
  - `os.Stat` the target: reject directories with an error suggesting `list_dir`.
  - Read initial chunk to reject binary files via `isBinaryData`.
  - Stream lines with `bufio.Reader` (handles lines > 64 KiB without `bufio.Scanner` token-limit errors), collect `[offset : offset+limit]`.
  - Format output with 1-based line numbers (`  12 | <line>`).
  - Enforce a per-call output byte cap (e.g., `64 KiB`) so single huge lines cannot blow up the context window.
  - Append a concise footer when truncated (e.g., `[showing lines 1-200 of 540; pass offset/limit to read more]`).

### 3.2 `write_file` (`internal/tool/write_file.go`)
- **Behavior**:
  - Resolve path via `env.ResolvePath`.
  - Reject if target exists and is a directory.
  - Preserve existing file mode if overwriting; default to `0644` for new files.
  - Create parent directories (`os.MkdirAll`) when needed.
  - Write using `os.WriteFile`.
  - Return a concise message stating bytes written, path, and whether the file was created or overwritten.

---

## 4. New Inspect & Edit Tools

### 4.1 `edit_file` (`internal/tool/edit_file.go`)
- **Description**: Explicitly state that it mutates the file in place via exact string replacement, and that `old_string` must match uniquely.
- **Parameters**:
  - `path` (string, required)
  - `old_string` (string, required)
  - `new_string` (string, required)
- **Behavior**:
  - Resolve path via `env.ResolvePath`; reject directories, missing files, and binary files (using `isBinaryData`).
  - Reject empty `old_string` or `old_string == new_string`.
  - Count occurrences of `old_string`:
    - `0`: return error (`old_string not found in <path>`).
    - `> 1`: return error (`old_string matched N times in <path>; include more surrounding context to make it unique`).
    - `1`: replace once and write via `os.WriteFile`, preserving existing file permissions.
  - Return a concise confirmation (path and line/byte summary).

### 4.2 `list_dir` (`internal/tool/list_dir.go`)
- **Parameters**:
  - `path` (string, optional, defaults to `"."`)
  - `max_entries` (integer, optional, default `200`)
- **Behavior**:
  - Resolve path via `env.ResolvePath`; verify it is a directory.
  - Read sorted entries via `os.ReadDir`.
  - Format directories as `<name>/` and files as `<name> (<size> B)`.
  - Cap at `max_entries` with a truncation notice if more entries exist.

### 4.3 `glob` (`internal/tool/glob.go`)
- **Parameters**:
  - `pattern` (string, required): glob pattern relative to `path` (supporting `*`, `?`, and `**` recursive directory matching).
  - `path` (string, optional, defaults to `"."`): subdirectory within workspace to search.
  - `max_results` (integer, optional, default `200`)
- **Behavior**:
  - Resolve base `path` via `env.ResolvePath`.
  - Walk with `filepath.WalkDir`, checking `ctx.Err()` for cancellation and skipping `.git`.
  - Match workspace-relative paths against `pattern` (including `**` support, since `filepath.Match` only matches single segments).
  - Return sorted matching relative paths, capped at `max_results` with a truncation notice.

### 4.4 `grep` (`internal/tool/grep.go`)
- **Parameters**:
  - `pattern` (string, required): Go regex (or literal substring if `fixed_strings` is true).
  - `path` (string, optional, defaults to `"."`): file or directory to search.
  - `include` (string, optional): filename glob filter (e.g., `*.go`).
  - `fixed_strings` (boolean, optional, default `false`)
  - `max_results` (integer, optional, default `100`)
- **Behavior**:
  - Resolve `path` via `env.ResolvePath`.
  - Compile regex (or literal matcher); return `invalid pattern: %w` on invalid regex.
  - Walk files (skipping `.git` and binary files, checking `ctx.Err()`).
  - Scan line by line, format matches as `<relpath>:<line>: <text>` (truncating very long lines to e.g. 200 chars).
  - Stop at `max_results` and append a truncation notice.

### 4.5 `run_shell` (`internal/tool/run_shell.go`)
- **Description**: Explicitly state that it executes a shell command inside `env.WorkDir` with side effects, requires user confirmation, and blocks destructive delete operations.
- **Parameters**:
  - `command` (string, required): shell command to run (via `sh -c` or `bash -c`).
  - `timeout_seconds` (integer, optional, default `30`, capped at e.g. `120`).
- **Behavior & Safety**:
  - Reject empty commands and block destructive delete patterns (e.g., `rm -rf`, `rm -fr`, `rm -r /`, `mkfs`, `dd if=`, etc.) before prompting.
  - Require explicit user confirmation (via an approval hook on `tool.Env` or `stdin` prompt) before executing.
  - Set `cmd.Dir = env.WorkDir`, enforce `timeout_seconds` via `context.WithTimeout`, and kill the full process group on timeout or `ctx` cancellation.
  - Capture combined stdout/stderr capped at e.g. `64 KiB` and return exit code + output.

---

## 5. Verification & Docs

- **Unit tests (`internal/tool/tool_test.go`)**:
  - `Env.ResolvePath`: relative paths, absolute inside workspace, `..` traversal rejection, symlink escape rejection, non-existent nested target paths.
  - `read_file`: full read, `offset`/`limit`, out-of-bounds offset, directory rejection, binary rejection, line-length / byte-cap truncation.
  - `write_file`: new file + parent dirs, overwrite preserving mode, directory rejection, workspace escape rejection.
  - `edit_file`: unique match replacement, 0-match error, multi-match error, empty `old_string` error, binary rejection.
  - `list_dir`, `glob` (including `**`), `grep` (regex, `fixed_strings`, `include`, binary skip, `max_results` cap).
  - `run_shell`: destructive command rejection (`rm -rf`, etc.), approval denial, timeout, and basic command execution.
- **Checks**:
  - `go build ./...`
  - `go vet ./...`
  - `go test ./...`
  - `gofmt -d` on changed files
  - Manual REPL smoke test (`go run ./cmd`)
- **Docs**:
  - Update [ARCHITECTURE.md](ARCHITECTURE.md), [CONTEXT.md](CONTEXT.md), and check off Phase 3 items in [ROADMAP.md](ROADMAP.md) when implemented.
