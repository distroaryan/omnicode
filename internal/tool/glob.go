package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"io/fs"
	"os"
	"path"
	"path/filepath"
	"slices"
	"strings"

	"github.com/sashabaranov/go-openai/jsonschema"
)

const (
	defaultGlobMaxResults = 200
	maxGlobResults        = 1000
)

// GlobTool finds files within a workspace directory matching a glob pattern.
var GlobTool = ToolDefinition{
	Name:        "glob",
	Description: "Find files in the workspace matching a glob pattern (supports *, ?, and ** for recursive directory matching). Skips .git directories and returns sorted relative paths.",
	Parameters: jsonschema.Definition{
		Type: jsonschema.Object,
		Properties: map[string]jsonschema.Definition{
			"pattern": {
				Type:        jsonschema.String,
				Description: "Glob pattern relative to path (supports *, ?, and ** for recursive matching).",
			},
			"path": {
				Type:        jsonschema.String,
				Description: "Optional directory path to search within (defaults to \".\"). Must be inside the workspace.",
			},
			"max_results": {
				Type:        jsonschema.Integer,
				Description: "Optional maximum number of matching paths to return (default 200, max 1000).",
			},
		},
		Required: []string{"pattern"},
	},
	Execute: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		var input struct {
			Pattern    string `json:"pattern"`
			Path       string `json:"path"`
			MaxResults *int   `json:"max_results"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return "", fmt.Errorf("invalid arguments: %w", err)
		}

		if strings.TrimSpace(input.Pattern) == "" {
			return "", fmt.Errorf("pattern must not be empty")
		}

		maxResults := defaultGlobMaxResults
		if input.MaxResults != nil {
			if *input.MaxResults < 1 {
				return "", fmt.Errorf("max_results must be >= 1, got %d", *input.MaxResults)
			}
			maxResults = min(*input.MaxResults, maxGlobResults)
		}

		searchPath := "."
		if strings.TrimSpace(input.Path) != "" {
			searchPath = input.Path
		}

		baseDir, err := env.ResolvePath(searchPath)
		if err != nil {
			return "", err
		}

		info, err := os.Stat(baseDir)
		if err != nil {
			return "", fmt.Errorf("stat path %q: %w", searchPath, err)
		}
		if !info.IsDir() {
			return "", fmt.Errorf("%q is not a directory", searchPath)
		}

		cleanPattern := path.Clean(filepath.ToSlash(strings.TrimSpace(input.Pattern)))
		cleanPattern = strings.TrimPrefix(cleanPattern, "/")
		if cleanPattern == "" || cleanPattern == "." {
			return "", fmt.Errorf("pattern must not be empty")
		}
		patSegs := strings.Split(cleanPattern, "/")
		for _, seg := range patSegs {
			if seg == "**" {
				continue
			}
			if _, err := path.Match(seg, ""); err != nil {
				return "", fmt.Errorf("invalid pattern %q: %w", input.Pattern, err)
			}
		}

		var matches []string
		err = filepath.WalkDir(baseDir, func(entryPath string, d fs.DirEntry, walkErr error) error {
			if err := ctx.Err(); err != nil {
				return err
			}
			if walkErr != nil {
				return walkErr
			}

			if d.IsDir() {
				if d.Name() == ".git" {
					return filepath.SkipDir
				}
				return nil
			}

			rel, err := filepath.Rel(baseDir, entryPath)
			if err != nil {
				return err
			}
			if rel == "." {
				return nil
			}

			slashRel := filepath.ToSlash(rel)
			pathSegs := strings.Split(slashRel, "/")
			matched, err := matchGlobSegments(patSegs, pathSegs)
			if err != nil {
				return err
			}
			if matched {
				matches = append(matches, slashRel)
			}
			return nil
		})
		if err != nil {
			return "", err
		}

		if len(matches) == 0 {
			return "(no matches)", nil
		}

		slices.Sort(matches)

		total := len(matches)
		if total > maxResults {
			matches = matches[:maxResults]
			return strings.Join(matches, "\n") + fmt.Sprintf("\n\n[truncated: showing %d of %d matches]", maxResults, total), nil
		}
		return strings.Join(matches, "\n"), nil
	},
}

// matchGlobSegments matches slash-split path segments against pattern segments,
// supporting "**" to match zero or more directory segments.
func matchGlobSegments(patSegs, pathSegs []string) (bool, error) {
	pi, si := 0, 0
	starPat := -1
	starPath := 0

	for si < len(pathSegs) {
		if pi < len(patSegs) && patSegs[pi] == "**" {
			starPat = pi
			starPath = si
			pi++
			continue
		}
		if pi < len(patSegs) {
			matched, err := path.Match(patSegs[pi], pathSegs[si])
			if err != nil {
				return false, err
			}
			if matched {
				pi++
				si++
				continue
			}
		}
		if starPat != -1 {
			pi = starPat + 1
			starPath++
			si = starPath
			continue
		}
		return false, nil
	}

	for pi < len(patSegs) && patSegs[pi] == "**" {
		pi++
	}
	return pi == len(patSegs), nil
}
