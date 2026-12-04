// Package ai talks to any OpenAI-compatible chat API (Ollama, OpenAI, Groq, ...)
// and runs the agent loop on top of it.
package ai

import (
	"context"
	"encoding/json"
)

// LLM is the one thing the agent needs from a model. The real Client
// implements it; tests use a scripted fake, so they need no model at all.
type LLM interface {
	Chat(ctx context.Context, msgs []Message, tools []Tool) (Message, error)
}

// Message roles in the OpenAI chat format.
const (
	RoleSystem    = "system"
	RoleUser      = "user"
	RoleAssistant = "assistant"
	RoleTool      = "tool" // the result of a tool call, sent back to the model
)

type Message struct {
	Role       string     `json:"role"`
	Content    string     `json:"content"`
	ToolCalls  []ToolCall `json:"tool_calls,omitempty"`   // set when the model asks to run tools
	ToolCallID string     `json:"tool_call_id,omitempty"` // set on a RoleTool message
}

// Tool describes one function the model may call, with a JSON Schema for its arguments.
type Tool struct {
	Type     string      `json:"type"` // always "function"
	Function FunctionDef `json:"function"`
}

type FunctionDef struct {
	Name        string         `json:"name"`
	Description string         `json:"description"`
	Parameters  map[string]any `json:"parameters"`
}

type ToolCall struct {
	ID       string       `json:"id"`
	Type     string       `json:"type"`
	Function FunctionCall `json:"function"`
}

type FunctionCall struct {
	Name      string `json:"name"`
	Arguments string `json:"arguments"` // a JSON object, encoded as a string
}

// UnmarshalJSON accepts arguments as a JSON string (the OpenAI format) or
// as a plain JSON object (some compatible servers send that instead).
func (f *FunctionCall) UnmarshalJSON(data []byte) error {
	var raw struct {
		Name      string          `json:"name"`
		Arguments json.RawMessage `json:"arguments"`
	}
	if err := json.Unmarshal(data, &raw); err != nil {
		return err
	}
	f.Name = raw.Name
	var s string
	if err := json.Unmarshal(raw.Arguments, &s); err == nil {
		f.Arguments = s
		return nil
	}
	f.Arguments = string(raw.Arguments)
	return nil
}
