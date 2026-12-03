package tool

import (
	"bytes"
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"os/exec"
	"strings"
	"syscall"
	"time"

	"github.com/sashabaranov/go-openai/jsonschema"
)

const (
	defaultShellTimeoutSeconds = 30
	maxShellTimeoutSeconds     = 120
	maxShellOutputBytes        = 64 * 1024
)

// RunShellTool executes a shell command inside the workspace directory after user confirmation.
var RunShellTool = ToolDefinition{
	Name:        "run_shell",
	Description: "Execute a shell command inside the workspace directory via sh -c. This has side effects, requires explicit user confirmation before running, and blocks destructive delete or format operations.",
	Parameters: jsonschema.Definition{
		Type: jsonschema.Object,
		Properties: map[string]jsonschema.Definition{
			"command": {
				Type:        jsonschema.String,
				Description: "The shell command to execute via sh -c.",
			},
			"timeout_seconds": {
				Type:        jsonschema.Integer,
				Description: "Optional timeout in seconds (default 30, maximum 120, minimum 1).",
			},
		},
		Required: []string{"command"},
	},
	Execute: func(ctx context.Context, env Env, args json.RawMessage) (string, error) {
		if err := ctx.Err(); err != nil {
			return "", err
		}

		var input struct {
			Command        string `json:"command"`
			TimeoutSeconds *int   `json:"timeout_seconds"`
		}
		if err := json.Unmarshal(args, &input); err != nil {
			return "", fmt.Errorf("invalid arguments: %w", err)
		}

		if strings.TrimSpace(input.Command) == "" {
			return "", fmt.Errorf("command must not be empty")
		}
		if strings.TrimSpace(env.WorkDir) == "" {
			return "", fmt.Errorf("workspace directory is not configured")
		}

		timeoutSeconds := defaultShellTimeoutSeconds
		if input.TimeoutSeconds != nil {
			if *input.TimeoutSeconds < 1 {
				return "", fmt.Errorf("timeout_seconds must be at least 1")
			}
			timeoutSeconds = *input.TimeoutSeconds
			if timeoutSeconds > maxShellTimeoutSeconds {
				timeoutSeconds = maxShellTimeoutSeconds
			}
		}

		if err := checkDestructiveCommand(input.Command); err != nil {
			return "", err
		}

		if env.Approve == nil {
			return "", fmt.Errorf("shell execution denied: no approval handler configured")
		}
		approved, err := env.Approve(ctx, "run_shell", input.Command)
		if err != nil {
			return "", fmt.Errorf("shell approval failed: %w", err)
		}
		if !approved {
			return "", fmt.Errorf("shell command rejected by user")
		}

		runCtx, cancel := context.WithTimeout(ctx, time.Duration(timeoutSeconds)*time.Second)
		defer cancel()

		var out cappedBuffer
		out.limit = maxShellOutputBytes

		cmd := exec.Command("sh", "-c", input.Command)
		cmd.Dir = env.WorkDir
		cmd.SysProcAttr = &syscall.SysProcAttr{Setpgid: true}
		cmd.Stdout = &out
		cmd.Stderr = &out

		if err := cmd.Start(); err != nil {
			return "", fmt.Errorf("failed to start shell command: %w", err)
		}

		done := make(chan error, 1)
		go func() {
			done <- cmd.Wait()
		}()

		var waitErr error
		select {
		case waitErr = <-done:
		case <-runCtx.Done():
			if cmd.Process != nil {
				_ = syscall.Kill(-cmd.Process.Pid, syscall.SIGKILL)
			}
			waitErr = <-done
		}

		if runErr := runCtx.Err(); runErr != nil {
			if errors.Is(runErr, context.DeadlineExceeded) && ctx.Err() == nil {
				output := formatCappedOutput(&out)
				if output != "" {
					return "", fmt.Errorf("command timed out after %d seconds:\n%s", timeoutSeconds, output)
				}
				return "", fmt.Errorf("command timed out after %d seconds", timeoutSeconds)
			}
			return "", fmt.Errorf("command cancelled: %w", runErr)
		}

		exitCode := 0
		if waitErr != nil {
			var exitErr *exec.ExitError
			if errors.As(waitErr, &exitErr) {
				exitCode = exitErr.ExitCode()
			} else {
				return "", fmt.Errorf("command execution failed: %w", waitErr)
			}
		}

		output := formatCappedOutput(&out)
		if output == "" {
			return fmt.Sprintf("exit code: %d\n(no output)", exitCode), nil
		}
		return fmt.Sprintf("exit code: %d\n%s", exitCode, output), nil
	},
}

func checkDestructiveCommand(command string) error {
	normalized := strings.ToLower(strings.Join(strings.Fields(command), " "))
	compact := strings.ReplaceAll(normalized, " ", "")

	blockedPatterns := []string{
		"rm -rf",
		"rm -fr",
		"rm -r -f",
		"rm -f -r",
		"rm -r /",
		"--no-preserve-root",
		"mkfs",
		"dd if=",
	}
	for _, pattern := range blockedPatterns {
		if strings.Contains(normalized, pattern) {
			return fmt.Errorf("command blocked: destructive pattern %q is not allowed", pattern)
		}
	}

	if strings.Contains(compact, ":(){:|:&};:") {
		return fmt.Errorf("command blocked: fork bomb pattern is not allowed")
	}
	return nil
}

type cappedBuffer struct {
	buf       bytes.Buffer
	limit     int
	truncated bool
}

func (b *cappedBuffer) Write(p []byte) (int, error) {
	total := len(p)
	if b.buf.Len() < b.limit {
		remaining := b.limit - b.buf.Len()
		if len(p) > remaining {
			b.buf.Write(p[:remaining])
			b.truncated = true
		} else {
			b.buf.Write(p)
		}
	} else if len(p) > 0 {
		b.truncated = true
	}
	return total, nil
}

func formatCappedOutput(b *cappedBuffer) string {
	s := b.buf.String()
	if b.truncated {
		s += "\n...[output truncated at 64 KiB]"
	}
	return s
}
