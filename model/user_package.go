package model

// 套餐固定绑定的调用组：GPT生图（倍率 ×1）。
const PackageGroup = "gpt-image"

// PackagePlanKey 套餐标识。
type PackagePlanKey string

const (
	PackagePlanTrial PackagePlanKey = "trial"  // 体验生图
	PackagePlanDaily PackagePlanKey = "daily"  // 日常生图
)

// PackagePlan 套餐规格。
type PackagePlan struct {
	Key            PackagePlanKey `json:"key"`
	Name           string         `json:"name"`
	Price          float64        `json:"price"`
	ValidDays      int            `json:"validDays"`
	PeriodDays     int            `json:"periodDays"`
	CreditsPerPeriod float64      `json:"creditsPerPeriod"`
	PeriodCount    int            `json:"periodCount"`
}

// PackagePlans 全部可购套餐。1 元 = 1 算力点（creditRate = 1）。
var PackagePlans = []PackagePlan{
	{Key: PackagePlanTrial, Name: "体验生图", Price: 1.9, ValidDays: 7, PeriodDays: 7, CreditsPerPeriod: 1.9, PeriodCount: 1},
	{Key: PackagePlanDaily, Name: "日常生图", Price: 9.9, ValidDays: 28, PeriodDays: 7, CreditsPerPeriod: 3, PeriodCount: 4},
}

// PackagePlanByKey 按标识取套餐规格。
func PackagePlanByKey(key string) (PackagePlan, bool) {
	for _, plan := range PackagePlans {
		if string(plan.Key) == key {
			return plan, true
		}
	}
	return PackagePlan{}, false
}

// UserPackage 用户已购套餐实例。
type UserPackage struct {
	ID        string         `json:"id" gorm:"primaryKey;size:64"`
	UserID    string         `json:"userId" gorm:"size:64;index"`
	PlanKey   PackagePlanKey `json:"planKey" gorm:"size:32"`
	PlanName  string         `json:"planName" gorm:"size:64"`
	Price     float64        `json:"price" gorm:"type:decimal(20,6);not null;default:0"`
	Group     string         `json:"group" gorm:"size:64"`
	StartedAt string         `json:"startedAt" gorm:"size:64"`
	ExpiresAt string         `json:"expiresAt" gorm:"size:64;index"`
	CreatedAt string         `json:"createdAt" gorm:"size:64"`
}

// UserPackagePeriod 套餐周期额度。未用完的额度在周期结束后作废，不累计到下一周期。
type UserPackagePeriod struct {
	ID          string  `json:"id" gorm:"primaryKey;size:64"`
	PackageID   string  `json:"packageId" gorm:"size:64;index"`
	UserID      string  `json:"userId" gorm:"size:64;index"`
	PeriodIndex int     `json:"periodIndex"`
	PeriodStart string  `json:"periodStart" gorm:"size:64"`
	PeriodEnd   string  `json:"periodEnd" gorm:"size:64"`
	Credits     float64 `json:"credits" gorm:"type:decimal(20,6);not null;default:0"`
	Used        float64 `json:"used" gorm:"type:decimal(20,6);not null;default:0"`
}

// UserPackageView 展示给用户的套餐状态。
type UserPackageView struct {
	ID             string  `json:"id"`
	PlanKey        string  `json:"planKey"`
	PlanName       string  `json:"planName"`
	Group          string  `json:"group"`
	StartedAt      string  `json:"startedAt"`
	ExpiresAt      string  `json:"expiresAt"`
	Expired        bool    `json:"expired"`
	PeriodStart    string  `json:"periodStart"`
	PeriodEnd      string  `json:"periodEnd"`
	PeriodCredits  float64 `json:"periodCredits"`
	PeriodUsed     float64 `json:"periodUsed"`
	PeriodLeft     float64 `json:"periodLeft"`
	TotalCredits   float64 `json:"totalCredits"`
	TotalUsed      float64 `json:"totalUsed"`
}

// UserPackageUsage 套餐扣费流水，用于失败退费时还回正确周期。
type UserPackageUsage struct {
	ID        string  `json:"id" gorm:"primaryKey;size:64"`
	UserID    string  `json:"userId" gorm:"size:64;index"`
	PeriodID  string  `json:"periodId" gorm:"size:64;index"`
	Model     string  `json:"model" gorm:"size:191"`
	Path      string  `json:"path" gorm:"size:191"`
	Group     string  `json:"group" gorm:"size:64"`
	Credits   float64 `json:"credits" gorm:"type:decimal(20,6);not null;default:0"`
	Refunded  bool    `json:"refunded" gorm:"not null;default:false"`
	CreatedAt string  `json:"createdAt" gorm:"size:64"`
}

// UserPackageList 套餐列表结果。
type UserPackageList struct {
	Items        []UserPackageView `json:"items"`
	WeekUsed     float64           `json:"weekUsed"`
	MonthUsed    float64           `json:"monthUsed"`
	ActiveCount  int               `json:"activeCount"`
}
