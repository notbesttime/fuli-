package service

import (
	"testing"

	"github.com/tigerowo/infinite-canvas/model"
)

func TestChannelAPIKeysParsing(t *testing.T) {
	channel := model.ModelChannel{APIKey: "sk-a, sk-b\nsk-c; sk-a"}
	keys := ChannelAPIKeys(channel)
	if len(keys) != 3 || keys[0] != "sk-a" || keys[1] != "sk-b" || keys[2] != "sk-c" {
		t.Fatalf("unexpected keys: %#v", keys)
	}
}

func TestPickChannelAPIKeyRoundRobinSkipsCooling(t *testing.T) {
	channel := model.ModelChannel{ID: "ch-test", APIKey: "k1,k2,k3"}
	first := PickChannelAPIKey(channel)
	second := PickChannelAPIKey(channel)
	if first == second {
		t.Fatalf("round robin should rotate, got %s twice", first)
	}
	// 冷却 first，之后不应再被选中
	MarkChannelAPIKeyFailed(channel.ID, first, 402)
	for i := 0; i < 6; i++ {
		if picked := PickChannelAPIKey(channel); picked == first {
			t.Fatalf("cooling key %s should be skipped", picked)
		}
	}
}

func TestPickChannelAPIKeyAllCoolingFallsBack(t *testing.T) {
	channel := model.ModelChannel{ID: "ch-all-cool", APIKey: "a1,a2"}
	MarkChannelAPIKeyFailed(channel.ID, "a1", 401)
	MarkChannelAPIKeyFailed(channel.ID, "a2", 401)
	if picked := PickChannelAPIKey(channel); picked == "" {
		t.Fatal("should still return a key when all cooling")
	}
}

func TestMarkChannelAPIKeyFailedIgnoresNonKeyStatus(t *testing.T) {
	channel := model.ModelChannel{ID: "ch-status", APIKey: "only"}
	MarkChannelAPIKeyFailed(channel.ID, "only", 500)
	if got := PickChannelAPIKey(channel); got != "only" {
		t.Fatalf("500 should not cool the key, got %s", got)
	}
}
