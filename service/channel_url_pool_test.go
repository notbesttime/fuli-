package service

import (
	"testing"

	"github.com/tigerowo/infinite-canvas/model"
)

func TestChannelBaseURLsParsesAndDedupes(t *testing.T) {
	raw := "https://a.example.com/\nhttps://b.example.com,https://c.example.com;https://a.example.com | https://d.example.com "
	urls := ChannelBaseURLs(raw)
	want := []string{"https://a.example.com", "https://b.example.com", "https://c.example.com", "https://d.example.com"}
	if len(urls) != len(want) {
		t.Fatalf("got %v, want %v", urls, want)
	}
	for i := range want {
		if urls[i] != want[i] {
			t.Fatalf("index %d got %q want %q", i, urls[i], want[i])
		}
	}
	if got := FirstChannelBaseURL("\n  https://b.example.com/  \nhttps://a.example.com"); got != "https://b.example.com" {
		t.Fatalf("first url = %q", got)
	}
	if got := FirstChannelBaseURL("   "); got != "" {
		t.Fatalf("empty first url = %q", got)
	}
}

func TestExpandChannelBaseURLs(t *testing.T) {
	single := model.ModelChannel{ID: "one", BaseURL: "https://a.example.com/"}
	if got := ExpandChannelBaseURLs([]model.ModelChannel{single}); len(got) != 1 || got[0].BaseURL != "https://a.example.com" {
		t.Fatalf("single expand = %+v", got)
	}

	multi := model.ModelChannel{ID: "multi", BaseURL: "https://a.example.com\nhttps://b.example.com"}
	expanded := ExpandChannelBaseURLs([]model.ModelChannel{multi})
	if len(expanded) != 2 {
		t.Fatalf("expanded len = %d", len(expanded))
	}
	seen := map[string]bool{}
	for _, channel := range expanded {
		if channel.ID != "multi" {
			t.Fatalf("id changed: %q", channel.ID)
		}
		if ChannelBaseURLs(channel.BaseURL)[0] != channel.BaseURL {
			t.Fatalf("copy still multi-url: %q", channel.BaseURL)
		}
		seen[channel.BaseURL] = true
	}
	if !seen["https://a.example.com"] || !seen["https://b.example.com"] {
		t.Fatalf("missing urls: %v", seen)
	}
}

func TestPickChannelBaseURLRotates(t *testing.T) {
	channel := model.ModelChannel{ID: "rotate-test", BaseURL: "https://a.example.com,https://b.example.com"}
	first := PickChannelBaseURL(channel)
	second := PickChannelBaseURL(channel)
	if first.BaseURL == second.BaseURL {
		t.Fatalf("expected rotation, both %q", first.BaseURL)
	}
	if channel.BaseURL != "https://a.example.com,https://b.example.com" {
		t.Fatalf("original channel mutated: %q", channel.BaseURL)
	}
	if got := PickChannelBaseURL(model.ModelChannel{ID: "x", BaseURL: "https://only.example.com"}); got.BaseURL != "https://only.example.com" {
		t.Fatalf("single pick = %q", got.BaseURL)
	}
}
