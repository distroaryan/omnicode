package main

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/joho/godotenv"
	openai "github.com/sashabaranov/go-openai"
	"github.com/sashabaranov/go-openai/jsonschema"
)

const MODEL = "openai/gpt-oss-120b"

// ==========================================
// 1. Tool Types & Implementations
// ==========================================
// ToolDefinition bundles tool metadata with its Go execution logic.
type ToolDefinition struct {
	Name        string
	Description string
	Parameters  jsonschema.Definition
	Execute     func(args json.RawMessage) (string, error)
}

func main() {
	// Load environment variables from .env file
	err := godotenv.Load()
	if err != nil {
		fmt.Println("Error loading .env file")
		os.Exit(1)
	}

	apiKey := os.Getenv("GROQ_API_KEY")
	if apiKey == "" {
		fmt.Println("Error: GROQ_API_KEY not set")
		os.Exit(1)
	}

	// 2. Configure the Groq client
	config := openai.DefaultConfig(apiKey)
	config.BaseURL = "https://api.groq.com/openai/v1"
	client := openai.NewClientWithConfig(config)
	ctx := context.Background()

	// 3. Conversation History Slice (start empty or with a system message)
	var messages []openai.ChatCompletionMessage

	messages = append(messages, openai.ChatCompletionMessage{
		Role:    openai.ChatMessageRoleSystem,
		Content: "You are a helpful assistant.",
	})

	scanner := bufio.NewScanner(os.Stdin)
	fmt.Println("OmniChat Started! Type 'exit' or 'quit' to stop\n")

	// 4. The REPL (Read-Eval-Print Loop) Loop
	for {
		fmt.Print("You: ")

		if !scanner.Scan() {
			break // EOF or Ctrl-C
		}

		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			continue
		}

		if input == "quit" || input == "exit" {
			fmt.Println("GoodBye!")
			break
		}

		// Append user message to history slice
		messages = append(messages, openai.ChatCompletionMessage{
			Role:    openai.ChatMessageRoleUser,
			Content: input,
		})

		fmt.Println("Assistant is thinking...\r")

		// Send entire message history to Groq
		resp, err := client.CreateChatCompletion(ctx, openai.ChatCompletionRequest{
			Model:    MODEL,
			Messages: messages,
		})

		if err != nil {
			fmt.Printf("\nError: %v\n\n", err)
			break
		}

		assistantMsg := resp.Choices[0].Message

		// Print response
		fmt.Printf("Assistant: %s\n\n", assistantMsg.Content)
		// Append assistant response to history so it remembers next turn
		messages = append(messages, assistantMsg)
	}
}
