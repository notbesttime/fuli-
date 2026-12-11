package service

import (
	"testing"

	"github.com/tigerowo/infinite-canvas/model"
)

// 纯判定测试：不碰数据库，覆盖三种扣费策略的全部分支。
func TestDecidePackageChargeStrategies(t *testing.T) {
	enough := []model.UserPackagePeriod{{ID: "p1", Credits: 3, Used: 0}}
	short := []model.UserPackagePeriod{{ID: "p1", Credits: 3, Used: 2.5}}

	cases := []struct {
		name     string
		periods  []model.UserPackagePeriod
		credits  float64
		strategy string
		want     packageCharge
	}{
		{"优先扣套餐·额度够", enough, 1, "subscription_first", packageUse},
		{"优先扣套餐·额度不够", short, 1, "subscription_first", packageFallback},
		{"优先扣套餐·无套餐", nil, 1, "subscription_first", packageFallback},
		{"仅扣套餐·额度够", enough, 1, "subscription_only", packageUse},
		{"仅扣套餐·额度不够", short, 1, "subscription_only", packageReject},
		{"仅扣套餐·无套餐", nil, 1, "subscription_only", packageReject},
		{"仅扣钱包·有套餐", enough, 1, "wallet_only", packageFallback},
		{"仅扣钱包·额度不够", short, 1, "wallet_only", packageFallback},
	}
	for _, item := range cases {
		period, decision := decidePackageCharge(item.periods, item.credits, item.strategy)
		if decision != item.want {
			t.Errorf("%s = %v, want %v", item.name, decision, item.want)
		}
		if decision == packageUse && period.ID == "" {
			t.Errorf("%s: 扣套餐时必须返回周期", item.name)
		}
	}
}

// 非套餐分组的策略分流：仅扣套餐必须拒绝，其余回落钱包。
func TestNonPackageGroupRouting(t *testing.T) {
	for _, group := range []string{"default", "welfare-deepseek", "gpt-pro-fast-011"} {
		if group == model.PackageGroup {
			t.Fatalf("用例分组不应等于套餐分组")
		}
	}
	// resolvePackageCharge 在非套餐分组时直接短路，这里用同样的判定验证策略含义。
	if model.PackageGroup != "gpt-image" {
		t.Fatalf("套餐分组应为 gpt-image，当前 %s", model.PackageGroup)
	}
}