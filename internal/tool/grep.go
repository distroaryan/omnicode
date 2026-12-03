package tool

import (
	"bufio"
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"io"
	"io/fs"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	"github.com/sashabaranov/go-openai/jsonschema"
)

const (
	defaultGrepMaxResults = 100
	maxGrepMaxResults     = 500
	maxGrepLineRunes      = 200
)

var errGrepLimitReached = errors.New("grep match limit reached")

// GrepTool searches text files within the workspace for a regex or literal pattern.
var GrepTool = ToolDefinition{
	Name:        "grep",
	Description: "Search text files in the workspace for lines matching a Go regular expression or fixed string. Skips .git and binary files, supports an optional filename glob filter, and returns matching lines as <path>:<line>: <text>.",
	Parameters: jsonschema.Definition{
		Type: jsonschema.Object,
		Properties: map[string]jsonschema.Definition{
			"pattern": {
				Type:        jsonschema.String,
				Description: "Go regular expression to search for (or literal substring when fixed_strings is true).",
			},
			"path": {
				Type:        jsonschema.String,
				Description: "Optional file or directory path to search within the workspace (defaults to \".\").",
			},
			"include": {
				Type:        jsonschema.String,
				Description: "Optional filename glob filter (for example, \"*.go\").",
			},
			"fixed_strings": {
				Type:        jsonschema.Boolean,
				Description: "Optional flag to treat pattern as a literal substring instead of a regular expression (default false).",
			},
			"max_results": {
				Type:        jsonschema.Integer,
				Description: "Optional maximum number of matching lines to return (default 100, max 500).",
			},
		},
		Required: []string{"pattern"},
	},
	Execute: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		var input struct {
			Pattern      string `json:"pattern"`
			Path         string `json:"path"`
			Include      string `json:"include"`
			FixedStrings bool   `json:"fixed_strings"`
			MaxResults   *int   `json:"max_results"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return "", fmt.Errorf("invalid arguments: %w", err)
		}

		if input.Pattern == "" {
			return "", fmt.Errorf("pattern must not be empty")
		}

		maxResults := defaultGrepMaxResults
		if input.MaxResults != nil {
			if *input.MaxResults < 1 {
				return "", fmt.Errorf("max_results must be >= 1, got %d", *input.MaxResults)
			}
			maxResults = *input.MaxResults
			if maxResults > maxGrepMaxResults {
				maxResults = maxGrepMaxResults
			}
		}

		if input.Include != "" {
			if _, err := filepath.Match(input.Include, ""); err != nil {
				return "", fmt.Errorf("invalid include glob %q: %w", input.Include, err)
			}
		}

		var re *regexp.Regexp
		if !input.FixedStrings {
			var err error
			re, err = regexp.Compile(input.Pattern)
			if err != nil {
				return "", fmt.Errorf("invalid pattern: %w", err)
			}
		}

		targetPath := strings.TrimSpace(input.Path)
		if targetPath == "" {
			targetPath = "."
		}
		resolved, err := env.ResolvePath(targetPath)
		if err != nil {
			return "", err
		}

		info, err := os.Stat(resolved)
		if err != nil {
			return "", fmt.Errorf("stat %q: %w", targetPath, err)
		}

		matchLine := func(line string) bool {
			if input.FixedStrings {
				return strings.Contains(line, input.Pattern)
			}
			return re.MatchString(line)
		}

		var matches []string
		truncated := false

		searchFile := func(filePath string) error {
			if input.Include != "" {
				matched, err := filepath.Match(input.Include, filepath.Base(filePath))
				if err != nil {
					return fmt.Errorf("invalid include glob %q: %w", input.Include, err)
				}
				if !matched {
					return nil
				}
			}

			relPath, err := filepath.Rel(env.WorkDir, filePath)
			if err != nil {
				relPath = filePath
			}
			relPath = filepath.ToSlash(relPath)

			return grepFile(ctx, filePath, relPath, matchLine, maxResults, &matches, &truncated)
		}

		if !info.IsDir() {
			err = searchFile(resolved)
		} else {
			err = filepath.WalkDir(resolved, func(path string, d fs.DirEntry, walkErr error) error {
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
				if !d.Type().IsRegular() {
					return nil
				}
				return searchFile(path)
			})
		}

		if err != nil && !errors.Is(err, errGrepLimitReached) {
			return "", err
		}

		if len(matches) == 0 {
			return "(no matches)", nil
		}

		out := strings.Join(matches, "\n")
		if truncated {
			out += fmt.Sprintf("\n... (truncated at %d matches)", maxResults)
		}
		return out, nil
	},
}

func grepFile(
	ctx context.Context,
	filePath string,
	relPath string,
	matchLine func(string) bool,
	maxResults int,
	matches *[]string,
	truncated *bool,
) error {
	f, err := os.Open(filePath)
	if err != nil {
		return fmt.Errorf("open %q: %w", relPath, err)
	}
	defer f.Close()

	sample := make([]byte, binarySampleSize)
	n, err := io.ReadFull(f, sample)
	if err != nil && !errors.Is(err, io.EOF) && !errors.Is(err, io.ErrUnexpectedEOF) {
		return fmt.Errorf("read %q: %w", relPath, err)
	}
	if n == 0 || isBinaryData(sample[:n]) {
		return nil
	}

	br := bufio.NewReader(io.MultiReader(bytes.NewReader(sample[:n]), f))
	lineNum := 0
	for {
		if err := ctx.Err(); err != nil {
			return err
		}

		line, err := br.ReadString('\n')
		if len(line) > 0 {
			lineNum++
			text := strings.TrimRight(line, "\r\n")
			if matchLine(text) {
				if len(*matches) >= maxResults {
					*truncated = true
					return errGrepLimitReached
				}
				*matches = append(*matches, fmt.Sprintf("%s:%d: %s", relPath, lineNum, truncateGrepLine(text, maxGrepLineRunes)))
			}
		}

		if err != nil {
			if errors.Is(err, io.EOF) {
				break
			}
			return fmt.Errorf("scan %q: %w", relPath, err)
		}
	}

	return nil
}

func truncateGrepLine(s string, maxRunes int) string {
	if len(s) <= maxRunes {
		return s
	}
	count := 0
	for i := range s {
		if count == maxRunes {
			return s[:i] + "..."
		}
		count++
	}
	return s
}
