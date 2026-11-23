package main

import (
	"bufio"
	"context"
	"fmt"
	"os"
	"strings"

	"github.com/distroaryan/orbitalcode/internal/agent"
	"github.com/distroaryan/orbitalcode/internal/config"
	"github.com/distroaryan/orbitalcode/internal/tool"
	"github.com/sashabaranov/go-openai"
)

func main() {
	// 1. Load configuration
	cfg, err := config.Load()
	if err != nil {
		fmt.Printf("Config error: %v\n", err)
		os.Exit(1)
	}

	// 2. Initialize LLM client
	clientConfig := openai.DefaultConfig(cfg.APIKey)
	clientConfig.BaseURL = cfg.BaseURL
	client := openai.NewClientWithConfig(clientConfig)

	// 3. Setup user input reader
	scanner := bufio.NewScanner(os.Stdin)
	getUserMessage := func() (string, bool) {
		fmt.Print("You: ")
		if !scanner.Scan() {
			return "", false
		}
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			return "", true
		}
		return input, true
	}

	// 4. Register tools
	tools := []tool.ToolDefinition{
		tool.ReadFileTool,
		tool.WriteFileTool,
	}
	// 5. Initialize and run Agent
	orbitalAgent := agent.New(client, cfg.Model, getUserMessage, tools)
	fmt.Println("OrbitalCode Agent initialized! Type 'exit' to quit.")
	if err := orbitalAgent.Run(context.Background()); err != nil {
		fmt.Printf("Fatal agent error: %v\n", err)
	}
}
