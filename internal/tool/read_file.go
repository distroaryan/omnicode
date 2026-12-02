package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"

	"github.com/sashabaranov/go-openai/jsonschema"
)

var ReadFileTool = ToolDefinition{
	Name:        "read_file",
	Description: "Read the entire contents of a file from disk at the given path.",
	Parameters: jsonschema.Definition{
		Type: jsonschema.Object,
		Properties: map[string]jsonschema.Definition{
			"path": {
				Type:        jsonschema.String,
				Description: "Relative or absolute path of the file to read.",
			},
		},
		Required: []string{"path"},
	},
	Execute: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
		var input struct {
			Path string `json:"path"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return "", fmt.Errorf("invalid arguments: %w", err)
		}
		targetPath, err := env.ResolvePath(input.Path)
		if err != nil {
			return "", err
		}
		data, err := os.ReadFile(targetPath)
		if err != nil {
			return "", err
		}
		return string(data), nil
	},
}
