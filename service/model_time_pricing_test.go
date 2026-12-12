package service

import (
	"context"
	"testing"
	"time"

	"github.com/tigerowo/infinite-canvas/model"
)

func mustTime(t *testing.T, value string) time.Time {
	t.Helper()
	parsed, err := time.ParseInLocation("2006-01-02 15:04", value, time.Local)
	if err != nil {
		t.Fatalf("解析时间失败: %v", err)
	}
	return parsed
}

func deepseekTimePricing() *model.ModelTimePricing {
	return &model.ModelTimePricing{
		Enabled:  true,
		Timezone: "Asia/Shanghai",
		Weekdays: []int{1, 2, 3, 4, 5},
		PeakWindows: []model.ModelPriceWindow{
			{Start: "09:00", End: "12:00"},
			{Start: "14:00", End: "18:00"},
		},
		Peak:    model.ModelPriceSet{Input: 2, Output: 8, Cache: 0.04, CacheWrite: 2},
		OffPeak: model.ModelPriceSet{Input: 1, Output: 4, Cache: 0.02, CacheWrite: 1},
	}
}

func TestModelTimePriceSetPeakWindow(t *testing.T) {
	// 2026-12-14 是星期一。
	cases := []struct {
		name       string
		at         string
		wantPeak   bool
		wantInput  float64
		wantOutput float64
	}{
		{name: "高峰内上午", at: "2026-12-14 10:00", wantPeak: true, wantInput: 2, wantOutput: 8},
		{name: "高峰起点左闭", at: "2026-12-14 09:00", wantPeak: true, wantInput: 2, wantOutput: 8},
		{name: "高峰终点右开", at: "2026-12-14 12:00", wantPeak: false, wantInput: 1, wantOutput: 4},
		{name: "午休空闲", at: "2026-12-14 12:30", wantPeak: false, wantInput: 1, wantOutput: 4},
		{name: "高峰内下午", at: "2026-12-14 15:00", wantPeak: true, wantInput: 2, wantOutput: 8},
		{name: "傍晚空闲", at: "2026-12-14 19:00", wantPeak: false, wantInput: 1, wantOutput: 4},
		{name: "凌晨空闲", at: "2026-12-14 03:00", wantPeak: false, wantInput: 1, wantOutput: 4},
		{name: "周六全天空闲", at: "2026-12-19 10:00", wantPeak: false, wantInput: 1, wantOutput: 4},
		{name: "周日全天空闲", at: "2026-12-20 15:00", wantPeak: false, wantInput: 1, wantOutput: 4},
	}
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			prices, active := modelTimePriceSet(deepseekTimePricing(), mustTime(t, testCase.at))
			if !active {
				t.Fatalf("应启用时段定价")
			}
			if prices.Input != testCase.wantInput || prices.Output != testCase.wantOutput {
				t.Fatalf("价格不符: 得到 input=%v output=%v, 期望 input=%v output=%v",
					prices.Input, prices.Output, testCase.wantInput, testCase.wantOutput)
			}
		})
	}
}

func TestModelTimePriceSetDisabled(t *testing.T) {
	if _, active := modelTimePriceSet(nil, mustTime(t, "2026-12-14 10:00")); active {
		t.Fatalf("nil 配置不应启用")
	}
	disabled := deepseekTimePricing()
	disabled.Enabled = false
	if _, active := modelTimePriceSet(disabled, mustTime(t, "2026-12-14 10:00")); active {
		t.Fatalf("Enabled=false 不应启用")
	}
}

func TestModelTimePriceSetNoWindowsMeansOffPeak(t *testing.T) {
	config := deepseekTimePricing()
	config.PeakWindows = nil
	prices, active := modelTimePriceSet(config, mustTime(t, "2026-12-14 10:00"))
	if !active {
		t.Fatalf("应启用")
	}
	if prices.Input != 1 {
		t.Fatalf("没有高峰时段时应全天按空闲价, 得到 %v", prices.Input)
	}
}

func TestModelTimePriceSetWeekdaysEmptyMeansEveryDay(t *testing.T) {
	config := deepseekTimePricing()
	config.Weekdays = nil
	prices, _ := modelTimePriceSet(config, mustTime(t, "2026-12-19 10:00")) // 周六
	if prices.Input != 2 {
		t.Fatalf("未限定星期时周六也应命中高峰, 得到 %v", prices.Input)
	}
}

func TestApplyModelTimePriceSetPartialOverride(t *testing.T) {
	// 只覆盖输入价，其余沿用基础价。
	base := [4]float64{10, 20, 30, 40}
	got := applyModelTimePriceSet(base, model.ModelPriceSet{Input: 5})
	if got != [4]float64{5, 20, 30, 40} {
		t.Fatalf("部分覆盖结果不符: %v", got)
	}
	plain := applyModelTimePriceSet(base, model.ModelPriceSet{})
	if plain != base {
		t.Fatalf("空价格集不应改变基础价: %v", plain)
	}
}

func TestModelTimePriceSetTimezone(t *testing.T) {
	config := deepseekTimePricing()
	config.Timezone = "Asia/Shanghai"
	// UTC 01:00 等于北京时间 09:00，应命中高峰起点。
	prices, _ := modelTimePriceSet(config, time.Date(2026, 12, 14, 1, 0, 0, 0, time.UTC))
	if prices.Input != 2 {
		t.Fatalf("UTC 01:00 应换算成北京 09:00 命中高峰, 得到 %v", prices.Input)
	}
	// UTC 04:00 等于北京时间 12:00，高峰右开，应为空闲价。
	prices, _ = modelTimePriceSet(config, time.Date(2026, 12, 14, 4, 0, 0, 0, time.UTC))
	if prices.Input != 1 {
		t.Fatalf("UTC 04:00 应换算成北京 12:00 为空闲, 得到 %v", prices.Input)
	}
}

func timePricingSnapshot(cost model.ModelCost) modelGroupSnapshot {
	return modelGroupSnapshot{
		billing: model.ModelBillingSnapshot{Group: "t"},
		settings: model.Settings{Public: model.PublicSetting{ModelChannel: model.PublicModelChannelSetting{
			ModelCosts: []model.ModelCost{cost},
			Pricing:    model.PricingSetting{CreditRate: 1, Groups: []model.ModelGroup{{ID: "t", Ratio: 0.5}}},
		}}},
	}
}

func TestResolveTokenPricesUsesTimePricing(t *testing.T) {
	cost := model.ModelCost{
		Model: "m", BillingMode: model.BillingModeToken,
		InputPrice: 9, OutputPrice: 9, CachePrice: 9, CacheWritePrice: 9,
		TimePricing: deepseekTimePricing(),
	}
	cases := []struct {
		name     string
		at       string
		wantIn   float64
		wantOut  float64
	}{
		{name: "高峰按高峰价乘倍率", at: "2026-12-14 10:00", wantIn: 1, wantOut: 4},
		{name: "空闲按空闲价乘倍率", at: "2026-12-14 03:00", wantIn: 0.5, wantOut: 2},
		{name: "周末按空闲价", at: "2026-12-19 10:00", wantIn: 0.5, wantOut: 2},
	}
	original := modelTimeNow
	defer func() { modelTimeNow = original }()
	for _, testCase := range cases {
		t.Run(testCase.name, func(t *testing.T) {
			fixed := mustTime(t, testCase.at)
			modelTimeNow = func() time.Time { return fixed }
			ctx := context.WithValue(context.Background(), modelGroupContextKey{}, timePricingSnapshot(cost))
			prices, err := resolveTokenPricesInContext(ctx, "m", -1)
			if err != nil {
				t.Fatalf("解析失败: %v", err)
			}
			if prices.Input != testCase.wantIn || prices.Output != testCase.wantOut {
				t.Fatalf("价格不符: 得到 input=%v output=%v, 期望 input=%v output=%v",
					prices.Input, prices.Output, testCase.wantIn, testCase.wantOut)
			}
		})
	}
}

func TestResolveTokenPricesWithoutTimePricingUsesBasePrice(t *testing.T) {
	cost := model.ModelCost{
		Model: "m", BillingMode: model.BillingModeToken,
		InputPrice: 4, OutputPrice: 4, CachePrice: 4, CacheWritePrice: 4,
	}
	ctx := context.WithValue(context.Background(), modelGroupContextKey{}, timePricingSnapshot(cost))
	prices, err := resolveTokenPricesInContext(ctx, "m", -1)
	if err != nil {
		t.Fatalf("解析失败: %v", err)
	}
	// 基础价 4 × 倍率 0.5 = 2
	if prices.Input != 2 || prices.Output != 2 {
		t.Fatalf("未启用时段定价时应使用基础价, 得到 input=%v output=%v", prices.Input, prices.Output)
	}
}
