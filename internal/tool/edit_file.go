package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/sashabaranov/go-openai/jsonschema"
)

var EditFileTool = ToolDefinition{
	Name:        "edit_file",
	Description: "Edit an existing text file in place by replacing an exact string match. Mutates the file on disk; old_string must match uniquely (exactly once) in the file.",
	Parameters: jsonschema.Definition{
		Type: jsonschema.Object,
		Properties: map[string]jsonschema.Definition{
			"path": {
				Type:        jsonschema.String,
				Description: "The relative or absolute file path to edit (must be inside the workspace).",
			},
			"old_string": {
				Type:        jsonschema.String,
				Description: "The exact text to replace. Must be non-empty and match uniquely in the target file.",
			},
			"new_string": {
				Type:        jsonschema.String,
				Description: "The replacement text.",
			},
		},
		Required: []string{"path", "old_string", "new_string"},
	},
	Execute: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		var input struct {
			Path      string `json:"path"`
			OldString string `json:"old_string"`
			NewString string `json:"new_string"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return "", fmt.Errorf("invalid arguments: %w", err)
		}
		if input.OldString == "" {
			return "", fmt.Errorf("old_string must not be empty")
		}
		if input.OldString == input.NewString {
			return "", fmt.Errorf("old_string and new_string must be different")
		}

		targetPath, err := env.ResolvePath(input.Path)
		if err != nil {
			return "", err
		}

		info, err := os.Stat(targetPath)
		if err != nil {
			if os.IsNotExist(err) {
				return "", fmt.Errorf("file %q does not exist", input.Path)
			}
			return "", fmt.Errorf("failed to stat file %q: %w", input.Path, err)
		}
		if info.IsDir() {
			return "", fmt.Errorf("%q is a directory", input.Path)
		}

		data, err := os.ReadFile(targetPath)
		if err != nil {
			return "", fmt.Errorf("failed to read file %q: %w", input.Path, err)
		}

		sample := data
		if len(sample) > 8192 {
			sample = sample[:8192]
		}
		if isBinaryData(sample) {
			return "", fmt.Errorf("cannot edit binary file %q", input.Path)
		}

		content := string(data)
		count := strings.Count(content, input.OldString)
		switch {
		case count == 0:
			return "", fmt.Errorf("old_string not found in %s", input.Path)
		case count > 1:
			return "", fmt.Errorf("old_string matched %d times in %s; include more surrounding context to make it unique", count, input.Path)
		}

		if err := ctx.Err(); err != nil {
			return "", err
		}

		updated := strings.Replace(content, input.OldString, input.NewString, 1)
		if err := os.WriteFile(targetPath, []byte(updated), info.Mode().Perm()); err != nil {
			return "", fmt.Errorf("failed to write file %q: %w", input.Path, err)
		}

		return fmt.Sprintf("Successfully edited %s (%d bytes)", input.Path, len(updated)), nil
	},
}
