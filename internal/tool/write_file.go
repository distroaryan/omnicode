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
	Description: "Write content to a file at the given path inside the workspace. Creates parent directories and the file if it does not exist, or overwrites it if it already exists.",
	Parameters: jsonschema.Definition{
		Type: jsonschema.Object,
		Properties: map[string]jsonschema.Definition{
			"path": {
				Type:        jsonschema.String,
				Description: "The relative or absolute file path to write to (must be inside the workspace).",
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

		perm := os.FileMode(0644)
		existed := false
		if info, err := os.Stat(targetPath); err == nil {
			if info.IsDir() {
				return "", fmt.Errorf("%q is a directory", input.Path)
			}
			existed = true
			perm = info.Mode().Perm()
		} else if !os.IsNotExist(err) {
			return "", fmt.Errorf("failed to stat file '%s': %w", input.Path, err)
		}

		// Ensure parent directory exists if path contains directories.
		dir := filepath.Dir(targetPath)
		if dir != "" && dir != "." {
			if err := os.MkdirAll(dir, 0755); err != nil {
				return "", fmt.Errorf("failed to create directory '%s': %w", dir, err)
			}
		}

		if err := os.WriteFile(targetPath, []byte(input.Content), perm); err != nil {
			return "", fmt.Errorf("failed to write file '%s': %w", input.Path, err)
		}

		action := "created"
		if existed {
			action = "overwrote"
		}
		return fmt.Sprintf("Successfully %s %s (%d bytes)", action, input.Path, len(input.Content)), nil
	},
}
