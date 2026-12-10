package ai

import (
	"context"
	"encoding/json"
	"errors"
	"strings"
	"testing"
)

// scriptedLLM replays fixed replies, one per Chat call, and records what it was sent.
type scriptedLLM struct {
	replies []Message
	calls   [][]Message
	tools   []int // how many tools were offered on each call
	err     error
}

func (s *scriptedLLM) Chat(_ context.Context, msgs []Message, tools []Tool) (Message, error) {
	s.calls = append(s.calls, append([]Message(nil), msgs...))
	s.tools = append(s.tools, len(tools))
	if s.err != nil {
		return Message{}, s.err
	}
	if len(s.calls) > len(s.replies) {
		return Message{Role: RoleAssistant, Content: "out of script"}, nil
	}
	return s.replies[len(s.calls)-1], nil
}

func toolCall(id, name, args string) Message {
	return Message{Role: RoleAssistant, ToolCalls: []ToolCall{{ID: id, Type: "function", Function: FunctionCall{Name: name, Arguments: args}}}}
}

func echoTool(name string) ToolSpec {
	return NewTool(name, "", map[string]any{"type": "object"}, func(_ context.Context, args json.RawMessage) (string, error) {
		var in struct{ Fail bool }
		json.Unmarshal(args, &in)
		if in.Fail {
			return "", errors.New("bad input")
		}
		return "ok:" + string(args), nil
	})
}

func TestAgentRunsToolsUntilAnswer(t *testing.T) {
	llm := &scriptedLLM{replies: []Message{
		toolCall("1", "echo", `{"x":1}`),
		{Role: RoleAssistant, Content: "done"},
	}}
	out, err := NewAgent(llm, 8, nil).Run(context.Background(), []Message{{Role: RoleUser, Content: "go"}}, []ToolSpec{echoTool("echo")}, Goal{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Answer != "done" || out.Steps != 2 {
		t.Errorf("out = %+v", out)
	}
	// The second call must include the assistant's tool call and the tool result.
	second := llm.calls[1]
	last := second[len(second)-1]
	if last.Role != RoleTool || last.ToolCallID != "1" || last.Content != `ok:{"x":1}` {
		t.Errorf("tool result message = %+v", last)
	}
}

func TestAgentSendsErrorsBackToModel(t *testing.T) {
	llm := &scriptedLLM{replies: []Message{
		toolCall("1", "echo", `{"fail":true}`),
		toolCall("2", "nope", `{}`),
		toolCall("3", "echo", ``), // empty arguments become {}
		{Role: RoleAssistant, Content: "fixed it"},
	}}
	out, err := NewAgent(llm, 8, nil).Run(context.Background(), nil, []ToolSpec{echoTool("echo")}, Goal{})
	if err != nil {
		t.Fatal(err)
	}
	if out.Answer != "fixed it" {
		t.Errorf("answer = %q", out.Answer)
	}
	results := []string{llm.calls[1][1].Content, llm.calls[2][3].Content, llm.calls[3][5].Content}
	if results[0] != "error: bad input" || !strings.Contains(results[1], `unknown tool "nope"`) || results[2] != "ok:{}" {
		t.Errorf("tool results = %q", results)
	}
}

func TestAgentStopsRunawayLoop(t *testing.T) {
	var replies []Message
	for range 20 {
		replies = append(replies, toolCall("x", "echo", `{}`))
	}
	llm := &scriptedLLM{replies: replies}
	out, err := NewAgent(llm, 8, nil).Run(context.Background(), nil, []ToolSpec{echoTool("echo")}, Goal{})
	if !errors.Is(err, ErrTooManySteps) {
		t.Fatalf("err = %v, want ErrTooManySteps", err)
	}
	if len(llm.calls) != 8 || out.Steps != 8 {
		t.Errorf("model called %d times, steps %d; want 8", len(llm.calls), out.Steps)
	}
}

func TestAgentModelError(t *testing.T) {
	llm := &scriptedLLM{err: errors.New("connection refused")}
	_, err := NewAgent(llm, 8, nil).Run(context.Background(), nil, nil, Goal{})
	if err == nil || !strings.Contains(err.Error(), "model call 1: connection refused") {
		t.Errorf("err = %v", err)
	}
}

func TestStepFromContext(t *testing.T) {
	var seen []int
	tool := NewTool("step", "", nil, func(ctx context.Context, _ json.RawMessage) (string, error) {
		seen = append(seen, StepFromContext(ctx))
		return "", nil
	})
	llm := &scriptedLLM{replies: []Message{toolCall("1", "step", "{}"), toolCall("2", "step", "{}"), {Content: "end"}}}
	if _, err := NewAgent(llm, 8, nil).Run(context.Background(), nil, []ToolSpec{tool}, Goal{}); err != nil {
		t.Fatal(err)
	}
	if len(seen) != 2 || seen[0] != 1 || seen[1] != 2 {
		t.Errorf("steps seen = %v, want [1 2]", seen)
	}
	if StepFromContext(context.Background()) != 0 {
		t.Error("empty context should give step 0")
	}
}

func TestAgentFinishCheckRemindsModel(t *testing.T) {
	llm := &scriptedLLM{replies: []Message{
		{Role: RoleAssistant, Content: "finished early"},
		toolCall("1", "echo", `{}`),
		{Role: RoleAssistant, Content: "really done"},
	}}
	done := false
	echo := NewTool("echo", "", nil, func(context.Context, json.RawMessage) (string, error) {
		done = true
		return "ok", nil
	})
	check := func() string {
		if !done {
			return "you forgot echo"
		}
		return ""
	}
	out, err := NewAgent(llm, 8, nil).Run(context.Background(), nil, []ToolSpec{echo}, Goal{Remind: check})
	if err != nil {
		t.Fatal(err)
	}
	if out.Answer != "really done" || out.Steps != 3 {
		t.Errorf("out = %+v", out)
	}
	if reminder := llm.calls[1][1]; reminder.Role != RoleUser || reminder.Content != "you forgot echo" {
		t.Errorf("reminder message = %+v", reminder)
	}
}

func TestAgentStopsOfferingToolsWhenDone(t *testing.T) {
	llm := &scriptedLLM{replies: []Message{
		toolCall("1", "echo", `{}`),
		{Role: RoleAssistant, Content: "summary"},
	}}
	out, err := NewAgent(llm, 8, nil).Run(context.Background(), nil, []ToolSpec{echoTool("echo")}, Goal{
		Done:        func() bool { return true },
		FinalPrompt: "now summarise",
	})
	if err != nil {
		t.Fatal(err)
	}
	if out.Answer != "summary" || llm.tools[0] != 1 || llm.tools[1] != 0 {
		t.Errorf("answer %q, tools offered per call %v; want [1 0]", out.Answer, llm.tools)
	}
	if last := llm.calls[1][len(llm.calls[1])-1]; last.Role != RoleUser || last.Content != "now summarise" {
		t.Errorf("final prompt = %+v", last)
	}
}
