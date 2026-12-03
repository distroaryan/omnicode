package tool

import (
	"context"
	"encoding/json"
	"fmt"
	"os"
	"path/filepath"
	"strings"

	openai "github.com/sashabaranov/go-openai"
	"github.com/sashabaranov/go-openai/jsonschema"
)

// Env provides the execution environment and workspace boundary for tools.
type Env struct {
	WorkDir string
	// Approve prompts the operator before executing side-effectful operations such as shell commands.
	// If nil, operations requiring approval are denied.
	Approve func(ctx context.Context, action, detail string) (bool, error)
}

// NewEnv constructs an Env rooted at workDir after resolving it to a canonical directory path.
func NewEnv(workDir string) (Env, error) {
	if strings.TrimSpace(workDir) == "" {
		return Env{}, fmt.Errorf("workspace directory must not be empty")
	}
	abs, err := filepath.Abs(workDir)
	if err != nil {
		return Env{}, fmt.Errorf("resolve workspace path: %w", err)
	}
	resolved, err := filepath.EvalSymlinks(abs)
	if err != nil {
		return Env{}, fmt.Errorf("resolve workspace symlinks: %w", err)
	}
	info, err := os.Stat(resolved)
	if err != nil {
		return Env{}, fmt.Errorf("stat workspace directory: %w", err)
	}
	if !info.IsDir() {
		return Env{}, fmt.Errorf("workspace path %q is not a directory", workDir)
	}
	return Env{WorkDir: filepath.Clean(resolved)}, nil
}

// ResolvePath resolves p relative to e.WorkDir, follows symlinks (even when trailing
// path segments do not yet exist), and rejects any path that escapes e.WorkDir.
func (e Env) ResolvePath(p string) (string, error) {
	if strings.TrimSpace(e.WorkDir) == "" {
		return "", fmt.Errorf("workspace directory is not configured")
	}
	if strings.TrimSpace(p) == "" {
		return "", fmt.Errorf("path must not be empty")
	}

	root := filepath.Clean(e.WorkDir)
	candidate := p
	if !filepath.IsAbs(candidate) {
		candidate = filepath.Join(root, candidate)
	}
	candidate = filepath.Clean(candidate)

	resolved, err := evalSymlinksAllowMissing(candidate)
	if err != nil {
		return "", fmt.Errorf("resolve path %q: %w", p, err)
	}

	rel, err := filepath.Rel(root, resolved)
	if err != nil || rel == ".." || strings.HasPrefix(rel, ".."+string(filepath.Separator)) || filepath.IsAbs(rel) {
		return "", fmt.Errorf("path %q escapes workspace root", p)
	}
	return resolved, nil
}

func evalSymlinksAllowMissing(path string) (string, error) {
	cur := filepath.Clean(path)
	var missing []string

	for {
		_, err := os.Lstat(cur)
		if err == nil {
			resolved, err := filepath.EvalSymlinks(cur)
			if err != nil {
				return "", err
			}
			for i := len(missing) - 1; i >= 0; i-- {
				resolved = filepath.Join(resolved, missing[i])
			}
			return filepath.Clean(resolved), nil
		}
		if !os.IsNotExist(err) {
			return "", err
		}

		parent := filepath.Dir(cur)
		if parent == cur {
			return cur, nil
		}
		missing = append(missing, filepath.Base(cur))
		cur = parent
	}
}

// ToolDefinition bundles the schema exposed to the LLM with the Go function to execute.
type ToolDefinition struct {
	Name        string
	Description string
	Parameters  jsonschema.Definition
	Execute     func(ctx context.Context, env Env, args json.RawMessage) (string, error)
}

// ToOpenAITool converts ToolDefinition to the SDK's openai.Tool representation.
func (t ToolDefinition) ToOpenAITool() openai.Tool {
	return openai.Tool{
		Type: openai.ToolTypeFunction,
		Function: &openai.FunctionDefinition{
			Name:        t.Name,
			Description: t.Description,
			Parameters:  t.Parameters,
		},
	}
}
