# OrbitalCode Architecture

This document describes the **current** architecture of OrbitalCode as implemented in the repository today. For planned future changes, see [ROADMAP.md](ROADMAP.md).

## 1. Package Layout & Dependencies

OrbitalCode is a single-binary Go CLI organized into four packages:

```text
+-------------------------------------------------------------------+
|                           cmd/main.go                             |
|  - Loads Config                                                   |
|  - Builds *openai.Client (Groq / OpenAI-compatible)               |
|  - Creates stdin scanner callback: getUserMessage()               |
|  - Registers tools: [ReadFileTool, WriteFileTool]                 |
|  - Calls agent.New(...).Run(context.Background())                 |
+---------+-----------------------+-----------------------+---------+
          |                       |                       |
          v                       v                       v
+-------------------+   +-------------------+   +-------------------+
|  internal/config  |   |  internal/agent   |   |   internal/tool   |
|  - godotenv       |   |  - Agent struct   |   |  - ToolDefinition |
|  - Config{        |   |  - messages []    |   |  - ToOpenAITool() |
|      BaseURL,     |   |  - Outer REPL     |   |  - ReadFileTool   |
|      APIKey,      |   |  - Inner loop     |   |  - WriteFileTool  |
|      Model        |   |                   |   |                   |
|    }              |   +---------+---------+   +---------+---------+
+-------------------+             |                       |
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
    agent --> tool
    agent --> openai["sashabaranov/go-openai"]
    tool --> openai
    config --> godotenv["joho/godotenv"]
```

## 2. Runtime Execution Flow (Two Nested Loops)

`Agent.Run(ctx)` runs two nested loops:

1. **Outer REPL loop:** Reads a line from `stdin` via `getUserMessage()`. Exits on EOF (`!ok`), `"exit"`, or `"quit"`. Otherwise appends a `user` message to `Agent.messages`.
2. **Inner agentic loop:** Sends the full `Agent.messages` history and tool schemas to `CreateChatCompletion` (synchronous, non-streaming).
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
  +-- len(ToolCalls) > 0?                                |
  |     | YES                                            |
  |     v                                                |
  |   Append assistantMsg (must precede tool results)    |
  |   For each tc in ToolCalls:                          |
  |     findTool(tc.Function.Name) -> Execute(args)      |
  |     Append {role: tool, content, ToolCallID: tc.ID}  |
  |     (tool errors become text in content)             |
  |     +------------------------------------------------+
  |
  +-- NO (final text answer)
        |
        v
      Append assistantMsg
      Print "Assistant: <content>"
        |
        +--> Back to [Outer REPL Loop]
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
                Agent->>Tool: Execute(json.RawMessage)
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
| `main` | [cmd/main.go](cmd/main.go) | Loads config, constructs `*openai.Client`, sets up `bufio.Scanner`, registers tools, runs `Agent.Run`. |
| `config` | [internal/config/config.go](internal/config/config.go) | Loads `.env` (optional) and reads `GROQ_API_KEY` (required), `MODEL` (default `openai/gpt-oss-120b`), `GROQ_BASE_URL` (default `https://api.groq.com/openai/v1`). |
| `agent` | [internal/agent/agent.go](internal/agent/agent.go) | Owns conversation `messages` (starting with a system prompt), tool lookup, and the REPL + tool-calling loop. |
| `tool` | [internal/tool/tool.go](internal/tool/tool.go) | Defines `ToolDefinition` (`Name`, `Description`, `Parameters`, `Execute`) and `ToOpenAITool()`. |
| `tool` | [internal/tool/read_file.go](internal/tool/read_file.go) | `read_file`: reads an entire file from disk via `os.ReadFile`. |
| `tool` | [internal/tool/write_file.go](internal/tool/write_file.go) | `write_file`: creates parent directories if needed (`os.MkdirAll`) and writes/overwrites a file via `os.WriteFile`. |

## 4. Current Architectural Constraints & Known Gaps

- **SDK coupling:** `internal/agent` and `internal/tool` depend directly on `sashabaranov/go-openai` rather than a provider-agnostic interface.
- **No streaming:** `CreateChatCompletion` blocks until the full response is returned.
- **No safety boundaries:** `read_file` and `write_file` have no path containment, size caps, or confirmation prompts.
- **No cancellation or budgets:** `cmd/main.go` passes `context.Background()` with no `SIGINT` handler, and the inner loop has no max-turns or timeout guard.
- **Unsafe indexing:** `resp.Choices[0]` is accessed without a length check.
- **No tests:** `go test ./...` has no test files yet.
