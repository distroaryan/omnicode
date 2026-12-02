package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"

	"github.com/sashabaranov/go-openai/jsonschema"
)

var WriteFileTool = ToolDefinition{
	Name:        "write_file",
	Description: "Write content to a file at the given path. Creates the file if it does not exist, or overwrites it if it already exists.",
	Parameters: jsonschema.Definition{
		Type: jsonschema.Object,
		Properties: map[string]jsonschema.Definition{
			"path": {
				Type:        jsonschema.String,
				Description: "The relative or absolute file path to write to.",
			},
			"content": {
				Type:        jsonschema.String,
				Description: "The full content to write into the file.",
			},
		},
		Required: []string{"path", "content"},
	},
	Execute: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
		var input struct {
			Path    string `json:"path"`
			Content string `json:"content"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return "", fmt.Errorf("invalid arguments: %w", err)
		}
		targetPath, err := env.ResolvePath(input.Path)
		if err != nil {
			return "", err
		}
		// Ensure parent directory exists if path contains directories
		dir := filepath.Dir(targetPath)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return "", fmt.Errorf("failed to create directory '%s': %w", dir, err)
			}
		}
		// Write content to disk
		if err := os.WriteFile(targetPath, []byte(input.Content), 0644); err != nil {
			return "", fmt.Errorf("failed to write file '%s': %w", input.Path, err)
		}
		return fmt.Sprintf("Successfully wrote %d bytes to %s", len(input.Content), input.Path), nil
	},
}
