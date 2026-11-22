package tool

import (
	"encoding/json"

	openai "github.com/sashabaranov/go-openai"
	"github.com/sashabaranov/go-openai/jsonschema"
)

// ToolDefinition bundles the schema exposed to the LLM with the Go function to execute.
type ToolDefinition struct {
	Name        string
	Description string
	Parameters  jsonschema.Definition
	Execute     func(args json.RawMessage) (string, error)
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
