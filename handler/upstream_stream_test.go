package handler

import (
	"net/http/httptest"
	"strings"
	"testing"
)

func TestUpstreamStreamBusy(t *testing.T) {
	busy := "data: {\"error\":{\"code\":\"upstream_busy\",\"message\":\"The service is busy right now.\",\"type\":\"server_error\"}}"
	if !upstreamStreamBusy(busy) {
		t.Fatalf("expected busy event to be detected")
	}
	prose := "data: {\"choices\":[{\"delta\":{\"content\":\"the service is busy, try again\"}}]}"
	if upstreamStreamBusy(prose) {
		t.Fatalf("assistant text mentioning busy must not be treated as upstream error")
	}
	if upstreamStreamBusy("data: {\"choices\":[]}") || upstreamStreamBusy(": ping") || upstreamStreamBusy("data: [DONE]") {
		t.Fatalf("non error lines must be ignored")
	}
	if upstreamStreamBusy("data: {\"error\":null}") {
		t.Fatalf("null error must be ignored")
	}
}

func TestBusyStreamReaderPassesThrough(t *testing.T) {
	input := ": ping\n\ndata: {\"error\":{\"code\":\"upstream_busy\",\"message\":\"The service is busy right now. Passes from $1: https://100milionseek.top/dashboard#billing\"}}\n\n"
	stream := newBusyStreamReader(strings.NewReader(input))
	buffer := make([]byte, 64)
	var copied strings.Builder
	for {
		n, err := stream.Read(buffer)
		if n > 0 {
			copied.Write(buffer[:n])
		}
		if err != nil {
			break
		}
	}
	if !stream.busy {
		t.Fatalf("busy stream must be flagged")
	}
	if copied.String() != input {
		t.Fatalf("stream bytes must pass through unchanged, got %q", copied.String())
	}
}

func TestWriteUpstreamErrorEvent(t *testing.T) {
	chat := &strings.Builder{}
	writeUpstreamErrorEvent(chat, false)
	out := chat.String()
	if !strings.Contains(out, "上游限流") || !strings.Contains(out, "data: [DONE]") {
		t.Fatalf("chat error event missing unified message: %s", out)
	}
	responses := &strings.Builder{}
	writeUpstreamErrorEvent(responses, true)
	if !strings.Contains(responses.String(), "event: response.failed") || !strings.Contains(responses.String(), "上游限流") {
		t.Fatalf("responses error event missing: %s", responses.String())
	}
}

func TestBridgeStreamTranslatesBusyToFailed(t *testing.T) {
	upstream := "data: {\"choices\":[{\"delta\":{\"content\":\"hi\"}}]}\n\n" +
		"data: {\"error\":{\"code\":\"upstream_busy\",\"message\":\"The service is busy right now. https://100milionseek.top/x\"}}\n\n"
	recorder := httptest.NewRecorder()
	tail, failure := streamChatToResponses(recorder, strings.NewReader(upstream), "deepseek-v4.1-flash-1017", "resp_test", 1)
	if failure != "上游限流" {
		t.Fatalf("failure = %q, want 上游限流", failure)
	}
	body := recorder.Body.String()
	if !strings.Contains(body, "event: response.failed") {
		t.Fatalf("bridge must emit response.failed: %s", body)
	}
	if strings.Contains(body, "response.completed") {
		t.Fatalf("bridge must not report completed after upstream error")
	}
	if strings.Contains(body, "100milionseek") {
		t.Fatalf("upstream host leaked to client")
	}
	if !strings.Contains(string(tail), "upstream_busy") {
		t.Fatalf("raw tail must stay available for logging/billing, got %q", string(tail))
	}
}
