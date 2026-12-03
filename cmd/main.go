package main

import (
	"bufio"
	"context"
	"fmt"
	"log/slog"
	"net/http"
	"os"
	"os/signal"
	"strings"
	"syscall"
	"time"

	"github.com/distroaryan/orbitalcode/internal/agent"
	"github.com/distroaryan/orbitalcode/internal/config"
	"github.com/distroaryan/orbitalcode/internal/logging"
	"github.com/distroaryan/orbitalcode/internal/tool"
	"github.com/sashabaranov/go-openai"
)

const (
	maxInputBytes = 1024 * 1024
	httpTimeout   = 2 * time.Minute
)

func main() {
	logger := logging.New(os.Stderr, slog.LevelInfo)

	// 1. Load configuration
	cfg, err := config.Load()
	if err != nil {
		logger.Error("failed to load config", "error", err)
		os.Exit(1)
	}

	// 2. Initialize LLM client
	clientConfig := openai.DefaultConfig(cfg.APIKey)
	clientConfig.BaseURL = cfg.BaseURL
	clientConfig.HTTPClient = &http.Client{Timeout: httpTimeout}
	client := openai.NewClientWithConfig(clientConfig)

	// 3. Setup user input reader
	scanner := bufio.NewScanner(os.Stdin)
	scanner.Buffer(make([]byte, 0, 64*1024), maxInputBytes)
	getUserMessage := func() (string, bool) {
		fmt.Print("You: ")
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				logger.Error("failed reading stdin", "error", err)
			}
			return "", false
		}
		input := strings.TrimSpace(scanner.Text())
		if input == "" {
			return "", true
		}
		return input, true
	}

	// 4. Register tools and workspace environment
	cwd, err := os.Getwd()
	if err != nil {
		logger.Error("failed to determine working directory", "error", err)
		os.Exit(1)
	}
	env, err := tool.NewEnv(cwd)
	if err != nil {
		logger.Error("failed to initialize tool environment", "error", err)
		os.Exit(1)
	}
	env.Approve = func(ctx context.Context, action, detail string) (bool, error) {
		if ctx.Err() != nil {
			return false, ctx.Err()
		}
		fmt.Printf("\nApprove %s: %s [y/N]: ", action, detail)
		if !scanner.Scan() {
			if err := scanner.Err(); err != nil {
				return false, err
			}
			return false, nil
		}
		answer := strings.ToLower(strings.TrimSpace(scanner.Text()))
		return answer == "y" || answer == "yes", nil
	}
	tools := []tool.ToolDefinition{
		tool.ReadFileTool,
		tool.WriteFileTool,
		tool.EditFileTool,
		tool.ListDirTool,
		tool.GlobTool,
		tool.GrepTool,
		tool.RunShellTool,
	}
	// 5. Initialize and run Agent
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	logger.Info("initializing agent", "model", cfg.Model, "base_url", cfg.BaseURL, "work_dir", env.WorkDir, "tools", len(tools))
	orbitalAgent := agent.New(client, cfg.Model, getUserMessage, tools, env, logger)
	fmt.Println("OrbitalCode Agent initialized! Type 'exit' to quit.")
	if err := orbitalAgent.Run(ctx); err != nil {
		logger.Error("fatal agent error", "error", err)
		os.Exit(1)
	}
}
