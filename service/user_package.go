package service

import (
	"math"
	"strings"
	"time"

	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/repository"
)

// ListUserPackages 用户套餐列表：当前周期额度、周用量、月用量。
func ListUserPackages(userID string) (model.UserPackageList, error) {
	result := model.UserPackageList{Items: []model.UserPackageView{}}
	packages, err := repository.ListUserPackages(userID)
	if err != nil {
		return result, err
	}
	ids := make([]string, 0, len(packages))
	for _, item := range packages {
		ids = append(ids, item.ID)
	}
	periods, err := repository.ListPackagePeriods(ids)
	if err != nil {
		return result, err
	}
	byPackage := map[string][]model.UserPackagePeriod{}
	for _, period := range periods {
		byPackage[period.PackageID] = append(byPackage[period.PackageID], period)
	}
	current := time.Now()
	for _, item := range packages {
		view := model.UserPackageView{
			ID:        item.ID,
			PlanKey:   string(item.PlanKey),
			PlanName:  item.PlanName,
			Group:     item.Group,
			StartedAt: item.StartedAt,
			ExpiresAt: item.ExpiresAt,
		}
		expiresAt, err := time.Parse(time.RFC3339, item.ExpiresAt)
		if err == nil {
			view.Expired = !expiresAt.After(current)
		}
		for _, period := range byPackage[item.ID] {
			view.TotalCredits += period.Credits
			view.TotalUsed += period.Used
		}
		if !view.Expired {
			result.ActiveCount++
			if period, ok := currentPeriodOf(byPackage[item.ID], current); ok {
				view.PeriodStart = period.PeriodStart
				view.PeriodEnd = period.PeriodEnd
				view.PeriodCredits = period.Credits
				view.PeriodUsed = period.Used
				view.PeriodLeft = math.Max(0, roundCredits(period.Credits-period.Used))
			}
		}
		result.Items = append(result.Items, view)
	}
	weekStart := current.AddDate(0, 0, -7).Format(time.RFC3339)
	monthStart := current.AddDate(0, 0, -30).Format(time.RFC3339)
	if result.WeekUsed, err = repository.SumPackageUsed(userID, weekStart); err != nil {
		return result, err
	}
	if result.MonthUsed, err = repository.SumPackageUsed(userID, monthStart); err != nil {
		return result, err
	}
	return result, nil
}

func currentPeriodOf(periods []model.UserPackagePeriod, current time.Time) (model.UserPackagePeriod, bool) {
	for _, period := range periods {
		start, errStart := time.Parse(time.RFC3339, period.PeriodStart)
		end, errEnd := time.Parse(time.RFC3339, period.PeriodEnd)
		if errStart != nil || errEnd != nil {
			continue
		}
		if !current.Before(start) && current.Before(end) {
			return period, true
		}
	}
	return model.UserPackagePeriod{}, false
}

// PurchasePackage 余额支付购买套餐。同一套餐有效期内不可重复购买。
// PurchasePackage 购买套餐；同一套餐有效期内再次购买会叠加时长与额度（不重置）。
func PurchasePackage(userID, planKey string) (model.UserPackageView, model.User, error) {
	plan, ok := model.PackagePlanByKey(strings.TrimSpace(planKey))
	if !ok {
		return model.UserPackageView{}, model.User{}, safeMessageError{message: "套餐不存在"}
	}
	nowTime := time.Now()
	now := nowTime.Format(time.RFC3339)

	// 已有生效套餐：延长有效期并追加周期，实现叠加。
	existing, active, err := repository.ActiveUserPackage(userID, string(plan.Key), now)
	if err != nil {
		return model.UserPackageView{}, model.User{}, err
	}
	if active {
		oldExpiry, parseErr := time.Parse(time.RFC3339, existing.ExpiresAt)
		if parseErr != nil {
			return model.UserPackageView{}, model.User{}, parseErr
		}
		newExpiry := oldExpiry.AddDate(0, 0, plan.ValidDays)
		lastIndex, idxErr := repository.LastPackagePeriodIndex(existing.ID)
		if idxErr != nil {
			return model.UserPackageView{}, model.User{}, idxErr
		}
		periods := make([]model.UserPackagePeriod, 0, plan.PeriodCount)
		for i := 0; i < plan.PeriodCount; i++ {
			start := oldExpiry.AddDate(0, 0, i*plan.PeriodDays)
			periodEnd := start.AddDate(0, 0, plan.PeriodDays)
			if periodEnd.After(newExpiry) {
				periodEnd = newExpiry
			}
			periods = append(periods, model.UserPackagePeriod{
				ID: newID("pkgp"), PackageID: existing.ID, UserID: userID,
				PeriodIndex: lastIndex + 1 + i,
				PeriodStart: start.Format(time.RFC3339), PeriodEnd: periodEnd.Format(time.RFC3339),
				Credits: plan.CreditsPerPeriod,
			})
		}
		user, chargeErr := repository.ChargeWalletForPackage(userID, newID("credit"), "叠加购买套餐 "+plan.Name, plan.Price, now)
		if chargeErr != nil {
			if repository.IsInsufficientCredits(chargeErr) {
				return model.UserPackageView{}, model.User{}, safeMessageError{message: "算力点不足，无法购买套餐"}
			}
			return model.UserPackageView{}, model.User{}, chargeErr
		}
		if err := repository.ExtendUserPackage(existing.ID, newExpiry.Format(time.RFC3339), periods); err != nil {
			return model.UserPackageView{}, model.User{}, err
		}
		return packageViewFrom(existing, newExpiry, periods[0], plan, true), user, nil
	}

	// 首次购买。
	expiresAt := nowTime.AddDate(0, 0, plan.ValidDays)
	pkg := model.UserPackage{
		ID: newID("pkg"), UserID: userID, PlanKey: plan.Key, PlanName: plan.Name,
		Price: plan.Price, Group: model.PackageGroup,
		StartedAt: now, ExpiresAt: expiresAt.Format(time.RFC3339), CreatedAt: now,
	}
	periods := make([]model.UserPackagePeriod, 0, plan.PeriodCount)
	for index := 0; index < plan.PeriodCount; index++ {
		start := nowTime.AddDate(0, 0, index*plan.PeriodDays)
		periodEnd := start.AddDate(0, 0, plan.PeriodDays)
		if periodEnd.After(expiresAt) {
			periodEnd = expiresAt
		}
		periods = append(periods, model.UserPackagePeriod{
			ID: newID("pkgp"), PackageID: pkg.ID, UserID: userID, PeriodIndex: index,
			PeriodStart: start.Format(time.RFC3339), PeriodEnd: periodEnd.Format(time.RFC3339),
			Credits: plan.CreditsPerPeriod,
		})
	}
	user, err := repository.InsertUserPackage(userID, pkg, periods, plan.Price, now)
	if err != nil {
		if repository.IsInsufficientCredits(err) {
			return model.UserPackageView{}, model.User{}, safeMessageError{message: "算力点不足，无法购买套餐"}
		}
		return model.UserPackageView{}, model.User{}, err
	}
	return packageViewFrom(pkg, expiresAt, periods[0], plan, false), user, nil
}

// GrantPackage 管理员发放套餐（不扣钱包），同样支持叠加。
func GrantPackage(userID, planKey string) (model.UserPackageView, error) {
	plan, ok := model.PackagePlanByKey(strings.TrimSpace(planKey))
	if !ok {
		return model.UserPackageView{}, safeMessageError{message: "套餐不存在"}
	}
	nowTime := time.Now()
	now := nowTime.Format(time.RFC3339)
	existing, active, err := repository.ActiveUserPackage(userID, string(plan.Key), now)
	if err != nil {
		return model.UserPackageView{}, err
	}
	if active {
		oldExpiry, parseErr := time.Parse(time.RFC3339, existing.ExpiresAt)
		if parseErr != nil {
			return model.UserPackageView{}, parseErr
		}
		newExpiry := oldExpiry.AddDate(0, 0, plan.ValidDays)
		lastIndex, idxErr := repository.LastPackagePeriodIndex(existing.ID)
		if idxErr != nil {
			return model.UserPackageView{}, idxErr
		}
		periods := make([]model.UserPackagePeriod, 0, plan.PeriodCount)
		for i := 0; i < plan.PeriodCount; i++ {
			start := oldExpiry.AddDate(0, 0, i*plan.PeriodDays)
			periodEnd := start.AddDate(0, 0, plan.PeriodDays)
			if periodEnd.After(newExpiry) {
				periodEnd = newExpiry
			}
			periods = append(periods, model.UserPackagePeriod{
				ID: newID("pkgp"), PackageID: existing.ID, UserID: userID,
				PeriodIndex: lastIndex + 1 + i,
				PeriodStart: start.Format(time.RFC3339), PeriodEnd: periodEnd.Format(time.RFC3339),
				Credits: plan.CreditsPerPeriod,
			})
		}
		if err := repository.ExtendUserPackage(existing.ID, newExpiry.Format(time.RFC3339), periods); err != nil {
			return model.UserPackageView{}, err
		}
		return packageViewFrom(existing, newExpiry, periods[0], plan, true), nil
	}
	expiresAt := nowTime.AddDate(0, 0, plan.ValidDays)
	pkg := model.UserPackage{
		ID: newID("pkg"), UserID: userID, PlanKey: plan.Key, PlanName: plan.Name,
		Price: plan.Price, Group: model.PackageGroup,
		StartedAt: now, ExpiresAt: expiresAt.Format(time.RFC3339), CreatedAt: now,
	}
	periods := make([]model.UserPackagePeriod, 0, plan.PeriodCount)
	for index := 0; index < plan.PeriodCount; index++ {
		start := nowTime.AddDate(0, 0, index*plan.PeriodDays)
		periodEnd := start.AddDate(0, 0, plan.PeriodDays)
		if periodEnd.After(expiresAt) {
			periodEnd = expiresAt
		}
		periods = append(periods, model.UserPackagePeriod{
			ID: newID("pkgp"), PackageID: pkg.ID, UserID: userID, PeriodIndex: index,
			PeriodStart: start.Format(time.RFC3339), PeriodEnd: periodEnd.Format(time.RFC3339),
			Credits: plan.CreditsPerPeriod,
		})
	}
	if err := repository.InsertUserPackageNoCharge(userID, pkg, periods); err != nil {
		return model.UserPackageView{}, err
	}
	return packageViewFrom(pkg, expiresAt, periods[0], plan, false), nil
}

func packageViewFrom(pkg model.UserPackage, expiry time.Time, firstPeriod model.UserPackagePeriod, plan model.PackagePlan, stacked bool) model.UserPackageView {
	view := model.UserPackageView{
		ID: pkg.ID, PlanKey: string(pkg.PlanKey), PlanName: pkg.PlanName, Group: pkg.Group,
		StartedAt: pkg.StartedAt, ExpiresAt: expiry.Format(time.RFC3339),
		PeriodStart: firstPeriod.PeriodStart, PeriodEnd: firstPeriod.PeriodEnd,
		PeriodCredits: firstPeriod.Credits, PeriodLeft: firstPeriod.Credits,
		TotalCredits: plan.CreditsPerPeriod * float64(plan.PeriodCount),
	}
	_ = stacked
	return view
}

// packageCharge 套餐扣费决策。
type packageCharge int

const (
	packageFallback packageCharge = iota // 回落钱包
	packageUse                           // 扣套餐周期
	packageReject                        // 拒绝调用（仅扣套餐策略）
)

// resolvePackageCharge 按扣费策略决定这次调用怎么扣。
//   - wallet_only：永远不碰套餐，直接扣钱包。
//   - subscription_first：套餐优先，额度不足或非套餐分组回落钱包。
//   - subscription_only：只能用套餐；非套餐分组或额度不足一律拒绝调用。
func resolvePackageCharge(userID, group string, credits float64, strategy string) (model.UserPackagePeriod, packageCharge) {
	if strategy == "wallet_only" {
		return model.UserPackagePeriod{}, packageFallback
	}
	if group != model.PackageGroup {
		if strategy == "subscription_only" {
			return model.UserPackagePeriod{}, packageReject
		}
		return model.UserPackagePeriod{}, packageFallback
	}
	now := time.Now().Format(time.RFC3339)
	packages, err := repository.ListUserPackages(userID)
	if err != nil {
		return model.UserPackagePeriod{}, packageFallback
	}
	candidates := make([]model.UserPackagePeriod, 0, len(packages))
	for _, item := range packages {
		if item.Group != group || item.ExpiresAt <= now {
			continue
		}
		period, ok, err := repository.CurrentPackagePeriod(item.ID, now)
		if err != nil || !ok {
			continue
		}
		candidates = append(candidates, period)
	}
	return decidePackageCharge(candidates, credits, strategy)
}

// decidePackageCharge 纯判定：给定可用周期与策略，决定扣套餐、回落钱包还是拒绝。
func decidePackageCharge(periods []model.UserPackagePeriod, credits float64, strategy string) (model.UserPackagePeriod, packageCharge) {
	// 仅扣钱包：任何情况下都不碰套餐。
	if strategy == "wallet_only" {
		return model.UserPackagePeriod{}, packageFallback
	}
	for _, period := range periods {
		if period.Used+credits <= period.Credits+0.000001 {
			return period, packageUse
		}
	}
	if strategy == "subscription_only" {
		return model.UserPackagePeriod{}, packageReject
	}
	return model.UserPackagePeriod{}, packageFallback
}

// userBillingStrategy 读取用户当前扣费策略；读不到时按默认策略处理。
func userBillingStrategy(userID string) string {
	user, found, err := repository.GetUserByID(userID)
	if err != nil || !found {
		return model.DefaultBillingStrategy
	}
	switch user.BillingStrategy {
	case "subscription_first", "subscription_only", "wallet_only":
		return user.BillingStrategy
	default:
		return model.DefaultBillingStrategy
	}
}

func roundCredits(value float64) float64 {
	return math.Round(value*1e6) / 1e6
}
