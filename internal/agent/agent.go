package agent

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/distroaryan/orbitalcode/internal/tool"
	"github.com/sashabaranov/go-openai"
)

type Agent struct {
	client         *openai.Client
	model          string
	getUserMessage func() (string, bool)
	tools          []tool.ToolDefinition
	messages       []openai.ChatCompletionMessage
}

func New(
	client *openai.Client,
	model string,
	getUserMessage func() (string, bool),
	tools []tool.ToolDefinition,
) *Agent {
	return &Agent{
		client:         client,
		model:          model,
		getUserMessage: getUserMessage,
		tools:          tools,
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
		userInput, ok := a.getUserMessage()
		if !ok || userInput == "exit" || userInput == "quit" {
			fmt.Println("Exiting OrbitalCode. Goodbye!")
			return nil
		}
		a.messages = append(a.messages, openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: userInput,
		})

		// --- Inner Agentic loop ---
		for {
			fmt.Println("Agent is thinking...")
			resp, err := a.client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
				Model:    a.model,
				Messages: a.messages,
				Tools:    toolsParam,
			})
			if err != nil {
				return fmt.Errorf("error calling LLM: %w", err)
			}

			assistantMsg := resp.Choices[0].Message
			// Case 1: Model invokes tool(s)
			if len(assistantMsg.ToolCalls) > 0 {
				a.messages = append(a.messages, assistantMsg)

				for _, tc := range assistantMsg.ToolCalls {
					fmt.Printf("-> Invoking Tool: %s (args: %s)\n", tc.Function.Name, tc.Function.Arguments)
					t, found := a.findTool(tc.Function.Name)
					var output string
					if !found {
						output = fmt.Sprintf("Error: unknown tool '%s'", tc.Function.Name)
					} else {
						var execErr error
						output, execErr = t.Execute(json.RawMessage(tc.Function.Arguments))
						if execErr != nil {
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
			break
		}
	}
}
