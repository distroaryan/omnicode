package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"strings"

	"github.com/sashabaranov/go-openai/jsonschema"
)

const (
	defaultMaxDirEntries = 200
	maxDirEntriesLimit   = 1000
)

var ListDirTool = ToolDefinition{
	Name:        "list_dir",
	Description: "List files and subdirectories in a workspace directory. Returns sorted entries with directory trailing slashes and file sizes, capped at max_entries.",
	Parameters: jsonschema.Definition{
		Type: jsonschema.Object,
		Properties: map[string]jsonschema.Definition{
			"path": {
				Type:        jsonschema.String,
				Description: "Optional relative or absolute directory path within the workspace (defaults to \".\").",
			},
			"max_entries": {
				Type:        jsonschema.Integer,
				Description: "Optional maximum number of entries to return (default 200, max 1000).",
			},
		},
	},
	Execute: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		var input struct {
			Path       string `json:"path"`
			MaxEntries *int   `json:"max_entries"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return "", fmt.Errorf("invalid arguments: %w", err)
		}

		maxEntries := defaultMaxDirEntries
		if input.MaxEntries != nil {
			if *input.MaxEntries < 1 {
				return "", fmt.Errorf("max_entries must be >= 1, got %d", *input.MaxEntries)
			}
			maxEntries = min(*input.MaxEntries, maxDirEntriesLimit)
		}

		reqPath := strings.TrimSpace(input.Path)
		if reqPath == "" {
			reqPath = "."
		}

		targetPath, err := env.ResolvePath(reqPath)
		if err != nil {
			return "", err
		}

		info, err := os.Stat(targetPath)
		if err != nil {
			return "", err
		}
		if !info.IsDir() {
			return "", fmt.Errorf("%q is not a directory", reqPath)
		}

		entries, err := os.ReadDir(targetPath)
		if err != nil {
			return "", err
		}
		if len(entries) == 0 {
			return "(empty directory)", nil
		}

		shown := min(len(entries), maxEntries)
		var out strings.Builder
		for i, entry := range entries[:shown] {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			if i > 0 {
				out.WriteByte('\n')
			}
			if entry.IsDir() {
				out.WriteString(entry.Name())
				out.WriteByte('/')
				continue
			}
			entryInfo, err := entry.Info()
			if err != nil {
				return "", fmt.Errorf("stat entry %q: %w", entry.Name(), err)
			}
			fmt.Fprintf(&out, "%s (%d B)", entry.Name(), entryInfo.Size())
		}

		if len(entries) > shown {
			fmt.Fprintf(&out, "\n[showing %d of %d entries]", shown, len(entries))
		}
		return out.String(), nil
	},
}
