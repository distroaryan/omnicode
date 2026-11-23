# OrbitalCode Architecture 

> Scope: this document specifies the agent entities, contracts and loop. For the broader system design and the order things get built, see [ROADMAP.md](ROADMAP.md) and [PLAN.md](PLAN.md). Where this file and the roadmap disagree on sequencing, the roadmap wins; where they disagree on the loop/entities, this file wins.

## Phase-1: Building the file_read tool call and setting up the project.

### Requirements:
- User runs "orbitalcode run <tasks>" -> CLI embeds Agent in-process, prints events
- User sees text streaming delta by delta, sees tool calls and results as they happen
- User can run Ctrl - C to interrupt the agent and stop the execution. Clean shutdown and partial results are returned. 
- Run stops on end_turn or when budget is exceeded
- Provider agnostic 
- local tools: read_file (offset/limit), edit_file (exact match), write_file, list_dir, grep, glob, run_shell (confirm), webfetch

### Entities:

#### Role: 
- User 
- Assistant 

#### StopReason:
- end_turn
- budget_exceeded (max_tokens, max_turns)

#### ContentBlock:
- text            { text: string}
- tool_use        { id, name, input: JSON, output: JSON}
- tool_result     { toolUseId, content: string, isError: boolean}

#### Message (record):
- role: Role
- content: ContentBlock[] 

#### ToolDefinition (record):
- name: string
- description: string
- inputSchema: JSONSchema
- outputSchema: JSONSchema

#### Usage (record):
- inputTokens: number
- outputTokens: number
- cacheReadTokens?: number (optional)

#### CompletionRequest (record):
- system: string
- messages: Message[]
- tools: ToolDefinition[]
- maxTokens: number

#### CompletionResponse (record):
- content: ContentBlock[]
- stopReason: StopReason
- usage: Usage 

#### Provider (contract):
- complete(cancel, request: CompletionRequest) -> CompletionResponse | error

#### Tool (struct):
- name: string
- description: string
- inputSchema: JSONSchema
- execute: func(cancel, input, env: { cwd, confirm() }) -> string | error 

#### ToolRegistry (entity):
- register(tool: Tool)
- definitions() -> ToolDefinition[]
- execute(cancel, name, rawInput, env) -> string | error

#### Budget (record):
- maxTurns, maxTokens, maxSeconds, maxUsd
- pricing permodel
- check(turns, totalUsage, elapsed)

#### AgentEvent (tagged union on 'type'):
- text_delta: { text: string }
- tool_call: { id: string, name: string, input: JSON }
- tool_result: { id: string, content: string, isError: boolean }
- turn_end: { usage: Usage, stopReason: StopReason }
- run_end: { finalText: string, totalUsage: Usage, reason: end_turn | budget_exceeded | aborted }
- error: { message: string}

#### Agent (entity): 
- provider: Provider
- tools: ToolRegistry
- system: string
- budget: Budget
- messages: Message[]
- new ({provider, tools, system, budget })
- run (parentCancel, task) -> EventStream<AgentEvent>
  loop():
      budget_check() -> Exceeded ? cancel(budget), emit run_end(budget), return 
      res = provider.complete(cancel, { system, messages, tools}) 
            error? -> Emit error, return 
      append { role: assistant, content: res.content } to messages 
      emit turn_end 
      if stopReason == "end_turn" -> emit run_end(end_turn), return
      if stopReason == "budget_exceeded" -> emit run_end(budget_exceeded), return
      if stopReason == "aborted" -> emit run_end(aborted), return 
      for each tool_use block:
        emit tool_call()
        res = tools.execute()
        emit tool_result()
      append { role: user, content: [tool_result blocks] } to messages 

#### cmd/agent (CLI):
- orbitalcode run <task>
- SIGINT -> cancel(user)
