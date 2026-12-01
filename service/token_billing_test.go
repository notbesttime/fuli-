package service

import (
	"testing"

	"github.com/tigerowo/infinite-canvas/model"
)

func TestTokenUsageCredits(t *testing.T) {
	prices := TokenPrices{Input: 2, Output: 3, Cache: 0.9, Rate: 1}
	// 1000 输入（其中 400 命中缓存）+ 500 输出 = (600*2 + 400*0.9 + 500*3)/1e6 = 0.003060 元
	got := TokenUsageCredits(prices, 1000, 500, 400)
	if got != 0.00306 {
		t.Fatalf("credits=%v want 0.00306", got)
	}
	// 无缓存价时按输入价计
	got = TokenUsageCredits(TokenPrices{Input: 2, Output: 3, Rate: 1}, 1000, 500, 0)
	if got != 0.0035 {
		t.Fatalf("credits=%v want 0.0035", got)
	}
	// 缓存数超过输入数时按输入数封顶
	got = TokenUsageCredits(TokenPrices{Input: 2, Output: 3, Cache: 0.9, Rate: 1}, 1000, 0, 5000)
	if got != 0.0009 {
		t.Fatalf("credits=%v want 0.0009", got)
	}
	if credits := TokenUsageCredits(TokenPrices{}, 100, 100, 0); credits != 0 {
		t.Fatalf("zero prices should be free, got %v", credits)
	}
	// 缓存写入单独计价：未命中部分按 CacheWrite，命中部分按 Cache
	writePrices := TokenPrices{Input: 2, Output: 3, Cache: 0.00081, CacheWrite: 4, Rate: 1}
	got = TokenUsageCredits(writePrices, 10000, 0, 4000)
	// (6000*4 + 4000*0.00081)/1e6 = 0.02400324 -> 6 位小数 0.024003
	if got != 0.024003 {
		t.Fatalf("cache write credits=%v want 0.024003", got)
	}
}

func TestModelPriceTierForPrompt(t *testing.T) {
	tiers := []model.ModelPriceTier{
		{Key: "0_272k", MaxInputTokens: 272000, InputPrice: 10},
		{Key: "tier_2", InputPrice: 20},
	}
	if tier, ok := modelPriceTierForPrompt(tiers, 100000); !ok || tier.Key != "0_272k" {
		t.Fatalf("small prompt should hit 0_272k, got %+v", tier)
	}
	if tier, ok := modelPriceTierForPrompt(tiers, 300000); !ok || tier.Key != "tier_2" {
		t.Fatalf("large prompt should hit tier_2, got %+v", tier)
	}
	if _, ok := modelPriceTierForPrompt(nil, 100); ok {
		t.Fatalf("no tiers should not hit")
	}
}
