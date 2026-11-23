# OrbitalCode

A provider-agnostic agentic coding harness in Go — a small, hackable Claude Code / Codex-style CLI that streams model output, calls local tools, and loops until the task is done.

Built from scratch to keep the internals understandable: the agent loop, tool protocol, permissions, sandbox and session log are ours, not a wrapped SDK framework.

**Status:** early. The loop, REPL, `read_file` and `write_file` work. Reliable editing, search, shell, permissions, sandboxing, sessions and compaction are in progress — see [ROADMAP.md](ROADMAP.md) for the ordered plan and [ARCHITECTURE.md](ARCHITECTURE.md) for the design.

## Requirements

- Go 1.27+
- `GROQ_API_KEY` (or any OpenAI-compatible endpoint via `GROQ_BASE_URL`)

## Run

```bash
# create .env with GROQ_API_KEY=... (it is git-ignored)
go run ./cmd
```

Optional environment variables:

| Variable | Default |
|---|---|
| `GROQ_API_KEY` | required |
| `GROQ_BASE_URL` | `https://api.groq.com/openai/v1` |
| `MODEL` | `openai/gpt-oss-120b` |

Build a named binary:

```bash
go build -o orbitalcode ./cmd
./orbitalcode
```

## Documentation

- [ROADMAP.md](ROADMAP.md) — phases, capability coverage, release track
- [ARCHITECTURE.md](ARCHITECTURE.md) — agent entities and loop
- [CONTEXT.md](CONTEXT.md) — current state and gaps
- [AGENTS.md](AGENTS.md) — conventions for contributors and AI agents

## License

Not chosen yet.
