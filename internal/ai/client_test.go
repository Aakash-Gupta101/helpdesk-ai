package ai

import (
	"context"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
)

// A real OpenAI-format reply that asks for a tool call.
const toolCallResponse = `{
  "id": "chatcmpl-1",
  "object": "chat.completion",
  "choices": [{
    "index": 0,
    "finish_reason": "tool_calls",
    "message": {
      "role": "assistant",
      "content": null,
      "tool_calls": [{
        "id": "call_abc",
        "type": "function",
        "function": {"name": "set_triage", "arguments": "{\"category\":\"account\",\"priority\":\"high\"}"}
      }]
    }
  }]
}`

func TestClientSendsRequestAndParsesToolCall(t *testing.T) {
	var got chatRequest
	var auth string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if r.URL.Path != "/v1/chat/completions" || r.Method != http.MethodPost {
			t.Errorf("request to %s %s", r.Method, r.URL.Path)
		}
		auth = r.Header.Get("Authorization")
		if err := json.NewDecoder(r.Body).Decode(&got); err != nil {
			t.Errorf("decode body: %v", err)
		}
		w.Header().Set("Content-Type", "application/json")
		w.Write([]byte(toolCallResponse))
	}))
	defer srv.Close()

	client := NewClient(srv.URL+"/v1", "secret-key", "llama3.2")
	tools := []Tool{{Type: "function", Function: FunctionDef{Name: "set_triage", Parameters: map[string]any{"type": "object"}}}}
	reply, err := client.Chat(context.Background(), []Message{{Role: RoleUser, Content: "hi"}}, tools)
	if err != nil {
		t.Fatal(err)
	}

	if auth != "Bearer secret-key" {
		t.Errorf("Authorization = %q", auth)
	}
	if got.Model != "llama3.2" || got.Temperature != 0.2 || len(got.Tools) != 1 || len(got.Messages) != 1 {
		t.Errorf("request = %+v", got)
	}
	if len(reply.ToolCalls) != 1 {
		t.Fatalf("tool calls = %d, want 1", len(reply.ToolCalls))
	}
	call := reply.ToolCalls[0]
	if call.ID != "call_abc" || call.Function.Name != "set_triage" || call.Function.Arguments != `{"category":"account","priority":"high"}` {
		t.Errorf("call = %+v", call)
	}
	if client.Model() != "llama3.2" {
		t.Error("Model() wrong")
	}
}

func TestClientErrors(t *testing.T) {
	tests := []struct {
		name    string
		status  int
		body    string
		wantErr string
	}{
		{"model missing", http.StatusNotFound, `{"error":{"message":"model \"llama3.1:8b\" not found"}}`, `llm status 404: model "llama3.1:8b" not found`},
		{"plain error body", http.StatusUnauthorized, `bad key`, "llm status 401: bad key"},
		{"not json", http.StatusOK, `<html>`, "decode llm response"},
		{"no choices", http.StatusOK, `{"choices":[]}`, "no choices"},
	}
	for _, tt := range tests {
		t.Run(tt.name, func(t *testing.T) {
			srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
				w.WriteHeader(tt.status)
				w.Write([]byte(tt.body))
			}))
			defer srv.Close()
			_, err := NewClient(srv.URL, "", "m").Chat(context.Background(), nil, nil)
			if err == nil || !strings.Contains(err.Error(), tt.wantErr) {
				t.Errorf("err = %v, want it to contain %q", err, tt.wantErr)
			}
		})
	}
}

func TestClientNoKeyNoAuthHeader(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		if h := r.Header.Get("Authorization"); h != "" {
			t.Errorf("unexpected Authorization header %q", h)
		}
		w.Write([]byte(`{"choices":[{"message":{"role":"assistant","content":"hi"}}]}`))
	}))
	defer srv.Close()
	reply, err := NewClient(srv.URL, "", "m").Chat(context.Background(), nil, nil)
	if err != nil || reply.Content != "hi" {
		t.Errorf("reply = %+v, err = %v", reply, err)
	}
}

func TestClientUnreachable(t *testing.T) {
	_, err := NewClient("http://127.0.0.1:1", "", "m").Chat(context.Background(), nil, nil)
	if err == nil || !strings.Contains(err.Error(), "call llm") {
		t.Errorf("err = %v", err)
	}
}

func TestFunctionCallAcceptsObjectArguments(t *testing.T) {
	var f FunctionCall
	if err := json.Unmarshal([]byte(`{"name":"x","arguments":{"a":1}}`), &f); err != nil {
		t.Fatal(err)
	}
	if f.Arguments != `{"a":1}` {
		t.Errorf("arguments = %q", f.Arguments)
	}
}
