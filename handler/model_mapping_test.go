package handler

import (
	"strings"
	"testing"

	"github.com/tigerowo/infinite-canvas/model"
)

func TestApplyChannelModelMapping(t *testing.T) {
	channel := model.ModelChannel{ModelMapping: map[string]string{"my-alias": "deepseek-ai/DeepSeek-V3.2"}}
	input := aiProtocolRequest{
		modelName:   "my-alias",
		body:        []byte(`{"model":"my-alias","messages":[]}`),
		contentType: "application/json",
		path:        "/v1/models/my-alias:generateContent",
		channel:     channel,
	}
	out := applyChannelModelMapping(input)
	if out.modelName != "deepseek-ai/DeepSeek-V3.2" {
		t.Fatalf("modelName=%s", out.modelName)
	}
	if !strings.Contains(string(out.body), "deepseek-ai/DeepSeek-V3.2") || strings.Contains(string(out.body), "my-alias") {
		t.Fatalf("body not rewritten: %s", string(out.body))
	}
	if !strings.Contains(out.path, "deepseek-ai/DeepSeek-V3.2") {
		t.Fatalf("path not rewritten: %s", out.path)
	}
	// 没有映射时保持原样
	plain := applyChannelModelMapping(aiProtocolRequest{modelName: "x", channel: model.ModelChannel{}})
	if plain.modelName != "x" {
		t.Fatalf("plain changed: %s", plain.modelName)
	}
}
