package repository

import (
	"testing"
	"time"

	"github.com/tigerowo/infinite-canvas/model"
)

func setupPackageDB(t *testing.T) {
	t.Helper()
	resetTestDB(t, "packages.db")
	if _, err := SaveUser(model.User{ID: "user-pkg", Username: "pkguser", Credits: 20, CreatedAt: "2026-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
}

func TestPurchaseDeductsWalletAndBlocksRepurchase(t *testing.T) {
	setupPackageDB(t)
	now := time.Now()
	pkg := model.UserPackage{
		ID: "pkg-1", UserID: "user-pkg", PlanKey: model.PackagePlanTrial, PlanName: "体验生图",
		Price: 1.9, Group: model.PackageGroup,
		StartedAt: now.Format(time.RFC3339), ExpiresAt: now.AddDate(0, 0, 7).Format(time.RFC3339),
		CreatedAt: now.Format(time.RFC3339),
	}
	periods := []model.UserPackagePeriod{{
		ID: "pkgp-1", PackageID: "pkg-1", UserID: "user-pkg", PeriodIndex: 0,
		PeriodStart: now.Format(time.RFC3339), PeriodEnd: now.AddDate(0, 0, 7).Format(time.RFC3339),
		Credits: 1.9,
	}}
	user, err := InsertUserPackage("user-pkg", pkg, periods, 1.9, now.Format(time.RFC3339))
	if err != nil {
		t.Fatal(err)
	}
	if user.Credits != 18.1 {
		t.Fatalf("wallet after purchase = %v, want 18.1", user.Credits)
	}
	if _, active, err := ActiveUserPackage("user-pkg", "trial", now.Format(time.RFC3339)); err != nil || !active {
		t.Fatalf("active package lookup: active=%v err=%v", active, err)
	}
	// 有效期内的第二张必须被拒（余额充足也不允许）。
	_, err = InsertUserPackage("user-pkg", pkg, periods, 1.9, now.Format(time.RFC3339))
	if err == nil {
		t.Fatal("expected second purchase within validity to be blocked by service layer")
	}
}

func TestInsufficientCreditsRejected(t *testing.T) {
	setupPackageDB(t)
	if _, err := SaveUser(model.User{ID: "user-pkg", Username: "pkguser", Credits: 1, CreatedAt: "2026-01-01T00:00:00Z"}); err != nil {
		t.Fatal(err)
	}
	now := time.Now()
	pkg := model.UserPackage{ID: "pkg-2", UserID: "user-pkg", PlanKey: model.PackagePlanDaily, PlanName: "日常生图", Price: 9.9, Group: model.PackageGroup, StartedAt: now.Format(time.RFC3339), ExpiresAt: now.AddDate(0, 0, 28).Format(time.RFC3339), CreatedAt: now.Format(time.RFC3339)}
	_, err := InsertUserPackage("user-pkg", pkg, nil, 9.9, now.Format(time.RFC3339))
	if err == nil || !IsInsufficientCredits(err) {
		t.Fatalf("expected insufficient credits error, got %v", err)
	}
	user, _, _ := GetUserByID("user-pkg")
	if user.Credits != 1 {
		t.Fatalf("wallet must stay unchanged on failed purchase, got %v", user.Credits)
	}
}

func TestPeriodQuotaStopsAtLimit(t *testing.T) {
	setupPackageDB(t)
	now := time.Now().Format(time.RFC3339)
	period := model.UserPackagePeriod{
		ID: "pkgp-3", PackageID: "pkg-3", UserID: "user-pkg", PeriodIndex: 0,
		PeriodStart: now, PeriodEnd: time.Now().AddDate(0, 0, 7).Format(time.RFC3339), Credits: 3,
	}
	db, err := DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&period).Error; err != nil {
		t.Fatal(err)
	}
	ok, err := ConsumePackagePeriod("pkgp-3", 2, now)
	if err != nil || !ok {
		t.Fatalf("first charge: ok=%v err=%v", ok, err)
	}
	// 剩余 1，再扣 2 必须失败，交给钱包。
	ok, err = ConsumePackagePeriod("pkgp-3", 2, now)
	if err != nil || ok {
		t.Fatalf("over-quota charge must fail: ok=%v err=%v", ok, err)
	}
	ok, err = ConsumePackagePeriod("pkgp-3", 1, now)
	if err != nil || !ok {
		t.Fatalf("exact remaining charge: ok=%v err=%v", ok, err)
	}
	// 退费归还额度。
	if err := RefundPackagePeriod("pkgp-3", 1); err != nil {
		t.Fatal(err)
	}
	got, found, err := CurrentPackagePeriod("pkg-3", now)
	if err != nil || !found {
		t.Fatalf("current period: found=%v err=%v", found, err)
	}
	if got.Used != 2 {
		t.Fatalf("used after refund = %v, want 2", got.Used)
	}
}

func TestExpiredPeriodCannotCharge(t *testing.T) {
	setupPackageDB(t)
	past := time.Now().AddDate(0, 0, -10)
	period := model.UserPackagePeriod{
		ID: "pkgp-4", PackageID: "pkg-4", UserID: "user-pkg", PeriodIndex: 0,
		PeriodStart: past.Format(time.RFC3339), PeriodEnd: past.AddDate(0, 0, 7).Format(time.RFC3339), Credits: 3,
	}
	db, err := DB()
	if err != nil {
		t.Fatal(err)
	}
	if err := db.Create(&period).Error; err != nil {
		t.Fatal(err)
	}
	ok, err := ConsumePackagePeriod("pkgp-4", 1, time.Now().Format(time.RFC3339))
	if err != nil || ok {
		t.Fatalf("expired period must not charge: ok=%v err=%v", ok, err)
	}
}

func TestDeleteOnlyRevokedKey(t *testing.T) {
	setupPackageDB(t)
	key := model.APIKey{ID: "key-del", UserID: "user-pkg", Name: "k", KeyHash: "h1", Prefix: "sk-fuli-abc", Group: "gpt-image", Active: true, CreatedAt: "2026-01-01T00:00:00Z"}
	if err := CreateAPIKey(key); err != nil {
		t.Fatal(err)
	}
	if deleted, err := DeleteRevokedUserAPIKey("key-del", "user-pkg"); err != nil || deleted {
		t.Fatalf("active key must not be deletable: deleted=%v err=%v", deleted, err)
	}
	if _, err := RevokeUserAPIKey("key-del", "user-pkg"); err != nil {
		t.Fatal(err)
	}
	if deleted, err := DeleteRevokedUserAPIKey("key-del", "user-pkg"); err != nil || !deleted {
		t.Fatalf("revoked key should be deleted: deleted=%v err=%v", deleted, err)
	}
	keys, err := ListUserAPIKeys("user-pkg")
	if err != nil {
		t.Fatal(err)
	}
	for _, item := range keys {
		if item.ID == "key-del" {
			t.Fatal("deleted key still listed")
		}
	}
}
