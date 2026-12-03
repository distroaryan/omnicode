package tool

import (
	"bufio"
	"context"
	"encoding/json"
	"fmt"
	"io"
	"os"
	"strings"

	"github.com/sashabaranov/go-openai/jsonschema"
)

const (
	defaultReadLimit = 200
	maxReadLimit     = 1000
	maxReadBytes     = 64 * 1024
	binarySampleSize = 8 * 1024
)

var ReadFileTool = ToolDefinition{
	Name:        "read_file",
	Description: "Read lines from a text file within the workspace. Supports optional 1-based line offset and line limit, returns line-numbered output, and rejects directories and binary files.",
	Parameters: jsonschema.Definition{
		Type: jsonschema.Object,
		Properties: map[string]jsonschema.Definition{
			"path": {
				Type:        jsonschema.String,
				Description: "Relative or absolute path of the file to read (must be inside the workspace).",
			},
			"offset": {
				Type:        jsonschema.Integer,
				Description: "Optional 1-based starting line number (default 1).",
			},
			"limit": {
				Type:        jsonschema.Integer,
				Description: "Optional maximum number of lines to return (default 200, max 1000).",
			},
		},
		Required: []string{"path"},
	},
	Execute: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
		var input struct {
			Path   string `json:"path"`
			Offset *int   `json:"offset"`
			Limit  *int   `json:"limit"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return "", fmt.Errorf("invalid arguments: %w", err)
		}

		offset := 1
		if input.Offset != nil {
			if *input.Offset < 1 {
				return "", fmt.Errorf("offset must be >= 1, got %d", *input.Offset)
			}
			offset = *input.Offset
		}

		limit := defaultReadLimit
		if input.Limit != nil {
			if *input.Limit < 1 {
				return "", fmt.Errorf("limit must be >= 1, got %d", *input.Limit)
			}
			limit = min(*input.Limit, maxReadLimit)
		}

		targetPath, err := env.ResolvePath(input.Path)
		if err != nil {
			return "", err
		}

		info, err := os.Stat(targetPath)
		if err != nil {
			return "", err
		}
		if info.IsDir() {
			return "", fmt.Errorf("%q is a directory; use list_dir instead", input.Path)
		}

		f, err := os.Open(targetPath)
		if err != nil {
			return "", err
		}
		defer f.Close()

		sample := make([]byte, binarySampleSize)
		n, err := io.ReadFull(f, sample)
		if err != nil && err != io.EOF && err != io.ErrUnexpectedEOF {
			return "", fmt.Errorf("failed to sample file %q: %w", input.Path, err)
		}
		if isBinaryData(sample[:n]) {
			return "", fmt.Errorf("cannot read binary file %q", input.Path)
		}
		if _, err := f.Seek(0, io.SeekStart); err != nil {
			return "", fmt.Errorf("failed to rewind file %q: %w", input.Path, err)
		}

		var out strings.Builder
		reader := bufio.NewReader(f)
		totalLines := 0
		lastShown := 0
		byteCapped := false
		endLine := offset + limit - 1

		for {
			if err := ctx.Err(); err != nil {
				return "", err
			}
			line, readErr := reader.ReadString('\n')
			if readErr != nil && readErr != io.EOF {
				return "", fmt.Errorf("failed reading %q: %w", input.Path, readErr)
			}
			if line == "" && readErr == io.EOF {
				break
			}

			totalLines++
			if totalLines >= offset && totalLines <= endLine && !byteCapped {
				clean := strings.TrimRight(line, "\r\n")
				formatted := fmt.Sprintf("%4d | %s\n", totalLines, clean)
				if out.Len()+len(formatted) > maxReadBytes {
					if out.Len() == 0 {
						prefix := fmt.Sprintf("%4d | ", totalLines)
						avail := max(maxReadBytes-len(prefix)-len("... [line truncated]\n"), 0)
						if len(clean) > avail {
							clean = clean[:avail]
						}
						out.WriteString(prefix)
						out.WriteString(clean)
						out.WriteString("... [line truncated]\n")
						lastShown = totalLines
					}
					byteCapped = true
				} else {
					out.WriteString(formatted)
					lastShown = totalLines
				}
			}

			if readErr == io.EOF {
				break
			}
		}

		if totalLines == 0 {
			return "(empty file)", nil
		}
		if offset > totalLines {
			return "", fmt.Errorf("offset %d is beyond end of file (%d lines)", offset, totalLines)
		}

		if lastShown < totalLines {
			fmt.Fprintf(&out, "\n[showing lines %d-%d of %d; pass offset=%d to read more]", offset, lastShown, totalLines, lastShown+1)
		}
		return out.String(), nil
	},
}
