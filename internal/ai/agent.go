package ai

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"

	"go.uber.org/zap"
)

// ErrTooManySteps stops a model that keeps calling tools without finishing.
var ErrTooManySteps = errors.New("agent stopped: too many steps")

// ToolFunc runs one tool. args is the JSON object the model sent.
// A returned error is not fatal: its text goes back to the model.
type ToolFunc func(ctx context.Context, args json.RawMessage) (string, error)

// ToolSpec pairs what the model sees (Definition) with the Go code that runs (Run).
type ToolSpec struct {
	Definition Tool
	Run        ToolFunc
}

func NewTool(name, description string, parameters map[string]any, run ToolFunc) ToolSpec {
	return ToolSpec{
		Definition: Tool{Type: "function", Function: FunctionDef{Name: name, Description: description, Parameters: parameters}},
		Run:        run,
	}
}

type stepKey struct{}

// StepFromContext tells a tool which model call (1, 2, ...) asked for it.
// Tools use it to check that the model has already seen earlier results.
func StepFromContext(ctx context.Context) int {
	step, _ := ctx.Value(stepKey{}).(int)
	return step
}

type Agent struct {
	llm      LLM
	maxSteps int
	log      *zap.Logger
}

func NewAgent(llm LLM, maxSteps int, log *zap.Logger) *Agent {
	if log == nil {
		log = zap.NewNop()
	}
	return &Agent{llm: llm, maxSteps: maxSteps, log: log}
}

// Goal lets the caller steer the loop. Every field is optional.
type Goal struct {
	// Remind runs when the model replies without tool calls. If required
	// work is missing it returns a reminder, which is sent to the model as a
	// user message, and the loop goes on (still within maxSteps).
	Remind func() string
	// Done runs after each round of tool calls. Once it returns true the
	// tools are no longer offered, so the model's next reply has to be its
	// final text answer: it cannot keep calling tools.
	Done func() bool
	// FinalPrompt is sent once when Done first becomes true, asking for the answer.
	FinalPrompt string
}

type RunResult struct {
	Answer string // the model's final text reply
	Steps  int    // how many model calls were made
}

// Run is the agent loop:
//
//  1. send the messages and the tool list to the model
//  2. if the reply asks for tools, run each one and append the results
//  3. repeat until the model replies with no tool calls (and goal.Remind,
//     if set, has no reminder left)
//
// It gives up with ErrTooManySteps after maxSteps model calls.
func (a *Agent) Run(ctx context.Context, msgs []Message, tools []ToolSpec, goal Goal) (RunResult, error) {
	defs := make([]Tool, 0, len(tools))
	byName := make(map[string]ToolFunc, len(tools))
	for _, t := range tools {
		defs = append(defs, t.Definition)
		byName[t.Definition.Function.Name] = t.Run
	}

	offered := defs // the tools sent with the next call; nil once the goal is done
	for step := 1; step <= a.maxSteps; step++ {
		reply, err := a.llm.Chat(ctx, msgs, offered)
		if err != nil {
			return RunResult{Steps: step}, fmt.Errorf("model call %d: %w", step, err)
		}
		msgs = append(msgs, reply)

		if len(reply.ToolCalls) == 0 {
			if goal.Remind != nil {
				if reminder := goal.Remind(); reminder != "" {
					a.log.Info("agent reminder", zap.String("reminder", reminder))
					msgs = append(msgs, Message{Role: RoleUser, Content: reminder})
					continue
				}
			}
			return RunResult{Answer: reply.Content, Steps: step}, nil
		}
		toolCtx := context.WithValue(ctx, stepKey{}, step)
		for _, call := range reply.ToolCalls {
			result := a.runTool(toolCtx, byName, call)
			msgs = append(msgs, Message{Role: RoleTool, ToolCallID: call.ID, Content: result})
		}
		if offered != nil && goal.Done != nil && goal.Done() {
			offered = nil
			if goal.FinalPrompt != "" {
				msgs = append(msgs, Message{Role: RoleUser, Content: goal.FinalPrompt})
			}
		}
	}
	return RunResult{Steps: a.maxSteps}, ErrTooManySteps
}

// runTool runs one tool call. Any problem (unknown tool, bad JSON, a rule
// broken) becomes text for the model, so it can read the error and try again.
func (a *Agent) runTool(ctx context.Context, byName map[string]ToolFunc, call ToolCall) string {
	name := call.Function.Name
	run, ok := byName[name]
	if !ok {
		a.log.Info("agent tool call", zap.String("tool", name), zap.String("error", "unknown tool"))
		return fmt.Sprintf("error: unknown tool %q", name)
	}
	args := json.RawMessage(call.Function.Arguments)
	if len(args) == 0 {
		args = json.RawMessage("{}")
	}
	out, err := run(ctx, args)
	if err != nil {
		a.log.Info("agent tool call", zap.String("tool", name), zap.String("error", err.Error()))
		return "error: " + err.Error()
	}
	a.log.Info("agent tool call", zap.String("tool", name), zap.Bool("ok", true))
	return out
}
