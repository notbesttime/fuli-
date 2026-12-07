package handler

import (
	"encoding/json"
	"net/http/httptest"
	"strings"
	"testing"

	"github.com/tigerowo/infinite-canvas/model"
)

func TestResponsesRequestToChat(t *testing.T) {
	body, _ := json.Marshal(map[string]any{
		"model":             "deepseek-v4.1-flash-1017",
		"instructions":      "sys",
		"input":             []any{map[string]any{"type": "message", "role": "user", "content": []any{map[string]any{"type": "input_text", "text": "hi"}}}},
		"tools":             []any{map[string]any{"type": "function", "name": "foo", "description": "d", "parameters": map[string]any{"type": "object"}}},
		"stream":            true,
		"max_output_tokens": 100,
		"reasoning":         map[string]any{"effort": "high"},
	})
	ch := model.ModelChannel{ModelMapping: map[string]string{"deepseek-v4.1-flash-1017": "deepseek-v4.1-flash-free"}}
	out, stream, err := responsesRequestToChatCompletions(body, "deepseek-v4.1-flash-1017", ch)
	if err != nil {
		t.Fatal(err)
	}
	if !stream {
		t.Fatalf("expected stream true")
	}
	var m map[string]any
	if err := json.Unmarshal(out, &m); err != nil {
		t.Fatal(err)
	}
	if m["model"] != "deepseek-v4.1-flash-free" {
		t.Fatalf("model mapping wrong: %v", m["model"])
	}
	msgs := m["messages"].([]any)
	if len(msgs) != 2 {
		t.Fatalf("want 2 messages got %d: %v", len(msgs), msgs)
	}
	if m["max_tokens"].(float64) != 100 {
		t.Fatalf("max_tokens wrong")
	}
	if m["reasoning_effort"] != "high" {
		t.Fatalf("reasoning_effort wrong: %v", m["reasoning_effort"])
	}
	fn := m["tools"].([]any)[0].(map[string]any)["function"].(map[string]any)
	if fn["name"] != "foo" {
		t.Fatalf("tool name wrong")
	}
}

func TestChatCompletionToResponsesObject(t *testing.T) {
	raw, _ := json.Marshal(map[string]any{
		"choices": []any{map[string]any{"message": map[string]any{"role": "assistant", "content": "hello"}}},
		"usage":   map[string]any{"prompt_tokens": 10, "completion_tokens": 5, "total_tokens": 15},
	})
	out, err := chatCompletionToResponsesObject(raw, "m", "resp_1", 100)
	if err != nil {
		t.Fatal(err)
	}
	var obj map[string]any
	if err := json.Unmarshal(out, &obj); err != nil {
		t.Fatal(err)
	}
	output := obj["output"].([]any)
	if len(output) != 1 {
		t.Fatalf("want 1 output item got %d: %s", len(output), out)
	}
	if obj["usage"].(map[string]any)["input_tokens"].(float64) != 10 {
		t.Fatalf("usage wrong")
	}
}

func TestStreamChatToResponses(t *testing.T) {
	sse := strings.Join([]string{
		"data: {\"choices\":[{\"delta\":{\"content\":\"he\"}}]}",
		"data: {\"choices\":[{\"delta\":{\"content\":\"llo\"}}]}",
		"data: {\"choices\":[{\"delta\":{},\"finish_reason\":\"stop\"}],\"usage\":{\"prompt_tokens\":3,\"completion_tokens\":2}}",
		"data: [DONE]",
	}, "\n\n")
	rec := httptest.NewRecorder()
	tail, failure := streamChatToResponses(rec, strings.NewReader(sse), "m", "resp_1", 100)
	if failure != "" {
		t.Fatalf("unexpected failure: %s", failure)
	}
	body := rec.Body.String()
	if !strings.Contains(body, "event: response.created") || !strings.Contains(body, "event: response.completed") {
		t.Fatalf("missing lifecycle events:\n%s", body)
	}
	if !strings.Contains(body, "\"delta\":\"he\"") {
		t.Fatalf("missing text delta:\n%s", body)
	}
	if !strings.Contains(string(tail), "prompt_tokens") {
		t.Fatalf("tail missing usage")
	}
}
