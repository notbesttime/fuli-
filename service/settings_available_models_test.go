package service

import "testing"

func TestSyncAvailableModelsWithChannels(t *testing.T) {
	if got := syncAvailableModelsWithChannels(nil, []string{"a"}, []string{"a", "b"}); len(got) != 0 {
		t.Fatalf("empty whitelist should stay empty, got %v", got)
	}
	if got := syncAvailableModelsWithChannels([]string{"a", "b"}, []string{"a", "b"}, []string{"a", "b", "c"}); len(got) != 3 || got[2] != "c" {
		t.Fatalf("new model should be auto added, got %v", got)
	}
	if got := syncAvailableModelsWithChannels([]string{"a"}, []string{"a", "b"}, []string{"a", "b"}); len(got) != 1 || got[0] != "a" {
		t.Fatalf("manual removal should be preserved, got %v", got)
	}
	if got := syncAvailableModelsWithChannels([]string{"a", "b"}, []string{"a", "b"}, []string{"a"}); len(got) != 1 || got[0] != "a" {
		t.Fatalf("removed channel model should be dropped, got %v", got)
	}
}
