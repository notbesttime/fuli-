package service

import (
	"strings"
	"testing"
)

func TestRedactUpstreamText(t *testing.T) {
	cases := map[string]string{
		"The service is busy right now. Passes from $1: https://100milionseek.top/dashboard#billing": "The service is busy right now. Passes from $1: [上游调用失败]",
		"dial tcp 10.20.30.40:8080: connect: connection refused":                                    "dial tcp [上游调用失败]: connect: connection refused",
		"https://fuli.touchmile.cn/api/generated-images/abc.jpg":                                    "https://fuli.touchmile.cn/api/generated-images/abc.jpg",
		"model deepseek-v4.1-flash-1017 not enabled":                                                "model deepseek-v4.1-flash-1017 not enabled",
		"": "",
	}
	for input, want := range cases {
		if got := RedactUpstreamText(input); got != want {
			t.Fatalf("RedactUpstreamText(%q) = %q, want %q", input, got, want)
		}
	}
}

func TestUpstreamRateLimitReason(t *testing.T) {
	busy := "{\"error\":{\"code\":\"upstream_busy\",\"message\":\"The service is busy right now.\",\"type\":\"server_error\"}}"
	if got := UpstreamRateLimitReason(busy); got != "上游限流" {
		t.Fatalf("UpstreamRateLimitReason(busy) = %q", got)
	}
	if got := UpstreamRateLimitReason("{\"error\":{\"message\":\"model not found\"}}"); got != "" {
		t.Fatalf("UpstreamRateLimitReason(other) = %q", got)
	}
}

func TestSaveAICallLogRedactsUpstreamBusy(t *testing.T) {
	upstream := "{\"error\":{\"code\":\"upstream_busy\",\"message\":\"The service is busy right now. Passes from $1 raise your limits: https://100milionseek.top/dashboard#billing\",\"type\":\"server_error\",\"retry_after_s\":20}}"
	if reason := extractAICallFailureReason(upstream, nil); reason != "上游限流" {
		t.Fatalf("failure reason = %q, want 上游限流", reason)
	}
	if formatted := formatAICallLogPayload(upstream); strings.Contains(formatted, "100milionseek") {
		t.Fatalf("payload still leaks upstream host: %s", formatted)
	}
}
