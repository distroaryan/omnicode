package agent

import (
	"context"
	"encoding/json"
	"fmt"
	"log/slog"

	"github.com/distroaryan/orbitalcode/internal/logging"
	"github.com/distroaryan/orbitalcode/internal/tool"
	"github.com/sashabaranov/go-openai"
)

const defaultMaxTurns = 25

type Agent struct {
	client         *openai.Client
	model          string
	getUserMessage func() (string, bool)
	tools          []tool.ToolDefinition
	env            tool.Env
	messages       []openai.ChatCompletionMessage
	logger         *slog.Logger
}

func New(
	client *openai.Client,
	model string,
	getUserMessage func() (string, bool),
	tools []tool.ToolDefinition,
	env tool.Env,
	logger *slog.Logger,
) *Agent {
	if logger == nil {
		logger = logging.Nop()
	}
	return &Agent{
		client:         client,
		model:          model,
		getUserMessage: getUserMessage,
		tools:          tools,
		env:            env,
		logger:         logger,
		messages: []openai.ChatCompletionMessage{
			{
				Role:    openai.ChatMessageRoleSystem,
				Content: "You are OrbitalCode, an autonomous code-editing agent. You have tools to inspect and modify files. Use your tools whenever you need external information.",
			},
		},
	}
}

func (a *Agent) findTool(name string) (tool.ToolDefinition, bool) {
	for _, t := range a.tools {
		if t.Name == name {
			return t, true
		}
	}
	return tool.ToolDefinition{}, false
}

func (a *Agent) openAITools() []openai.Tool {
	var res []openai.Tool
	for _, t := range a.tools {
		res = append(res, t.ToOpenAITool())
	}
	return res
}

func (a *Agent) Run(ctx context.Context) error {
	toolsParam := a.openAITools()
	// --- Outer REPL loop ---
	for {
		if ctx.Err() != nil {
			fmt.Println("\nExiting OrbitalCode. Goodbye!")
			return nil
		}
		userInput, ok := a.getUserMessage()
		if !ok || userInput == "exit" || userInput == "quit" {
			fmt.Println("Exiting OrbitalCode. Goodbye!")
			return nil
		}
		if userInput == "" {
			continue
		}
		a.messages = append(a.messages, openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: userInput,
		})

		// --- Inner Agentic loop ---
		completed := false
		for turn := 0; turn < defaultMaxTurns; turn++ {
			a.logger.Info("calling LLM", "model", a.model, "turn", turn+1, "messages", len(a.messages))
			resp, err := a.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
				Model:    a.model,
				Messages: a.messages,
				Tools:    toolsParam,
			})
			if err != nil {
				if ctx.Err() != nil {
					a.logger.Info("run interrupted")
					fmt.Println("\nInterrupted. Exiting OrbitalCode.")
					return nil
				}
				a.dropTrailingUserMessage()
				a.logger.Error("LLM call failed", "error", err, "turn", turn+1)
				completed = true
				break
			}
			if len(resp.Choices) == 0 {
				a.dropTrailingUserMessage()
				a.logger.Warn("provider returned empty response", "turn", turn+1)
				completed = true
				break
			}

			assistantMsg := resp.Choices[0].Message
			// Case 1: Model invokes tool(s)
			if len(assistantMsg.ToolCalls) > 0 {
				a.messages = append(a.messages, assistantMsg)

				for _, tc := range assistantMsg.ToolCalls {
					if ctx.Err() != nil {
						a.logger.Info("run interrupted during tool execution")
						fmt.Println("\nInterrupted. Exiting OrbitalCode.")
						return nil
					}
					a.logger.Info("invoking tool", "tool", tc.Function.Name, "call_id", tc.ID)
					t, found := a.findTool(tc.Function.Name)
					var output string
					if !found {
						a.logger.Warn("unknown tool requested", "tool", tc.Function.Name)
						output = fmt.Sprintf("Error: unknown tool '%s'", tc.Function.Name)
					} else {
						var execErr error
						output, execErr = t.Execute(ctx, a.env, json.RawMessage(tc.Function.Arguments))
						if execErr != nil {
							a.logger.Warn("tool execution failed", "tool", t.Name, "error", execErr)
							output = fmt.Sprintf("Error executing tool '%s': %v", t.Name, execErr)
						}
					}
					a.messages = append(a.messages, openai.ChatCompletionMessage{
						Role:       openai.ChatMessageRoleTool,
						Content:    output,
						ToolCallID: tc.ID,
					})
				}

				// Feed tool results back to LLM
				continue
			}
			// Case 2: Final response to user
			a.messages = append(a.messages, assistantMsg)
			fmt.Printf("\nAssistant: %s\n\n", assistantMsg.Content)
			completed = true
			break
		}
		if !completed {
			a.logger.Warn("reached maximum tool turns for prompt", "max_turns", defaultMaxTurns)
		}
	}
}

func (a *Agent) dropTrailingUserMessage() {
	if n := len(a.messages); n > 0 && a.messages[n-1].Role == openai.ChatMessageRoleUser {
		a.messages = a.messages[:n-1]
	}
}
