# OrbitalCode Architecture

## 1. Package Layout & Dependencies

OrbitalCode is a single-binary Go CLI organized into five packages:

```text
+-------------------------------------------------------------------+
|                           cmd/main.go                             |
|  - Loads Config                                                   |
|  - Builds *openai.Client (Groq / OpenAI-compatible)               |
|  - Creates stdin scanner callback & tool.Env (WorkDir + Approve)  |
|  - Registers tools: read/write/edit/list_dir/glob/grep/run_shell  |
|  - Calls agent.New(...).Run(ctx) (with SIGINT/SIGTERM & 2m timeout) |
+---------+-----------------------+-----------------------+---------+
          |                       |                       |
          v                       v                       v
+-------------------+   +-------------------+   +-------------------+
|  internal/config  |   |  internal/agent   |   |  internal/tool   |
|  - godotenv       |   |  - Agent struct   |   |  - Env, ResolvePath|
|  - Config{        |   |  - messages []    |   |  - ToolDefinition |
|      BaseURL,     |   |  - Outer REPL     |   |  - ToOpenAITool() |
|      APIKey,      |   |  - Inner loop     |   |  - 7 tools        |
|      Model        |   |                   |   |                   |
|    }              |   +---------+---------+   +---------+---------+
+-------------------+             |                       |
          ^                       v                       |
          |             +-------------------+             |
          +-------------|  internal/logging |             |
                        |  - slog helpers   |             |
                        +-------------------+             |
                                  |                       |
                                  +-----------+-----------+
                                              |
                                              v
                                +---------------------------+
                                | sashabaranov/go-openai    |
                                | (HTTP client & schemas)   |
                                +---------------------------+
```

```mermaid
flowchart LR
    main["cmd/main.go"] --> config["internal/config"]
    main --> agent["internal/agent"]
    main --> tool["internal/tool"]
    main --> logging["internal/logging"]
    agent --> tool
    agent --> logging
    agent --> openai["sashabaranov/go-openai"]
    tool --> openai
    config --> godotenv["joho/godotenv"]
```

## 2. Runtime Execution Flow (Two Nested Loops)

`Agent.Run(ctx)` runs two nested loops:

1. **Outer REPL loop:** Reads a line from `stdin` via `getUserMessage()`. Exits on EOF (`!ok`), `"exit"`, `"quit"`, or cancelled `ctx`. Skips empty lines. Otherwise appends a `user` message to `Agent.messages`.
2. **Inner agentic loop:** Runs up to `defaultMaxTurns` (25) iterations, sending `Agent.messages` and tool schemas to `CreateChatCompletion` (synchronous, non-streaming).
   - If the call fails (non-cancellation) or `resp.Choices` is empty: drops the trailing unanswered `user` message, reports the error to `stderr`, and returns to the outer REPL loop.
   - If the response contains `ToolCalls`: appends the `assistant` message first, executes each tool sequentially, appends a `tool` message with matching `ToolCallID` for each result (including errors as text), and repeats the inner loop.
   - If the response has no `ToolCalls`: appends the `assistant` message, prints `Assistant: <content>`, and breaks back to the outer REPL loop.

```text
Start
  |
  v
[Outer REPL Loop]
  |-- getUserMessage() == "exit" / "quit" / EOF --> Exit
  |
  v
Append {role: user, content: input}
  |
  v
[Inner Agentic Loop] <-----------------------------------+
  |                                                      |
  v                                                      |
client.CreateChatCompletion(ctx, model, messages, tools) |
  |-- err != nil --> return error (exits Run)            |
  |                                                      |
  v                                                      |
assistantMsg := resp.Choices[0].Message                  |
  |                                                      |
  +--[ len(ToolCalls) > 0 ]--+                           |
  |                          |                           |
  v (YES)                    v (NO)                      |
Append assistantMsg        Append assistantMsg           |
(must precede tool msgs)   Print "Assistant: <content>"  |
For each tc in ToolCalls:    |                           |
  findTool -> Execute        +--> Back to
  (ctx, env, args)                |
  Append role=tool                [Outer REPL Loop]      |
  (errors become text)                                   |
  |                                                      |
  +------------------------------------------------------+
```

```mermaid
sequenceDiagram
    participant User as User (stdin)
    participant Main as cmd/main.go
    participant Agent as internal/agent
    participant LLM as OpenAI-Compatible API
    participant Tool as internal/tool

    User->>Main: Enter prompt
    Main->>Agent: getUserMessage() -> input
    Agent->>Agent: Append role=user

    loop Inner Agentic Loop
        Agent->>LLM: CreateChatCompletion(messages, tools)
        LLM-->>Agent: resp.Choices[0].Message
        alt ToolCalls present
            Agent->>Agent: Append assistantMsg
            loop For each ToolCall
                Agent->>Tool: Execute(ctx, env, json.RawMessage)
                Tool-->>Agent: output (or error string)
                Agent->>Agent: Append role=tool (ToolCallID)
            end
        else No ToolCalls
            Agent->>Agent: Append assistantMsg
            Agent-->>User: Print Assistant response
        end
    end
```

## 3. Core Components

| Package | File(s) | Responsibility |
|---|---|---|
| `main` | [cmd/main.go](cmd/main.go) | Loads config, constructs `*openai.Client`, sets up `bufio.Scanner` and `tool.Env` (`WorkDir` + `Approve`), registers 7 tools, runs `Agent.Run`. |
| `config` | [internal/config/config.go](internal/config/config.go) | Loads `.env` (optional) and reads `GROQ_API_KEY` (required), `MODEL` (default `openai/gpt-oss-120b`), `GROQ_BASE_URL` (default `https://api.groq.com/openai/v1`, validated `https`). |
| `logging` | [internal/logging/logging.go](internal/logging/logging.go) | Provides `slog`-based structured logger constructors (`New`, `Nop`). |
| `agent` | [internal/agent/agent.go](internal/agent/agent.go) | Owns conversation `messages` (starting with a system prompt), tool lookup, and the REPL + tool-calling loop. |
| `tool` | [internal/tool/tool.go](internal/tool/tool.go) | Defines `Env` (`WorkDir`, symlink-safe `ResolvePath`, `Approve`), `ToolDefinition` (`Name`, `Description`, `Parameters`, `Execute`), and `ToOpenAITool()`. |
| `tool` | [internal/tool/helpers.go](internal/tool/helpers.go) | Shared binary-data detection (`isBinaryData`) for file inspection/editing tools. |
| `tool` | [internal/tool/read_file.go](internal/tool/read_file.go) | `read_file`: paginated (`offset`/`limit`), line-numbered file reader with directory, binary, and 64 KiB output-size guards. |
| `tool` | [internal/tool/write_file.go](internal/tool/write_file.go) | `write_file`: creates parent directories if needed and writes/overwrites a workspace-contained file while preserving permissions. |
| `tool` | [internal/tool/edit_file.go](internal/tool/edit_file.go) | `edit_file`: exact-match in-place string replacement requiring a unique `old_string` match. |
| `tool` | [internal/tool/list_dir.go](internal/tool/list_dir.go) | `list_dir`: lists sorted directory entries with sizes and `max_entries` cap. |
| `tool` | [internal/tool/glob.go](internal/tool/glob.go) | `glob`: workspace-relative file matching supporting `*`, `?`, and `**`, skipping `.git`. |
| `tool` | [internal/tool/grep.go](internal/tool/grep.go) | `grep`: regex or `fixed_strings` line search across workspace files, skipping `.git` and binary files. |
| `tool` | [internal/tool/run_shell.go](internal/tool/run_shell.go) | `run_shell`: runs `sh -c` in `env.WorkDir` after `env.Approve`, blocking destructive patterns, enforcing timeouts/process-group kill, and capping output at 64 KiB. |
| `tool` | [internal/tool/tool_test.go](internal/tool/tool_test.go) | Unit tests for `Env.ResolvePath` and all 7 tools. |

## 4. Current Architectural Constraints & Known Gaps

- **SDK coupling:** `internal/agent` and `internal/tool` depend directly on `sashabaranov/go-openai` rather than a provider-agnostic interface.
- **No streaming:** `CreateChatCompletion` blocks until the full response is returned.
- **Partial safety boundaries:** Workspace containment (`Env.ResolvePath`) and `run_shell` confirmation (`Env.Approve`) are implemented, but there is no protected-path denylist (`.env`, `.git`), no `write_file`/`edit_file` atomic write or diff preview, and no OS-level shell sandbox.
- **Agent/provider tests missing:** `internal/tool` has unit tests (`go test ./...`), while `internal/agent`, `internal/config`, `internal/logging`, and `cmd` do not yet have test files.
