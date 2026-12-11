package repository

import (
	"errors"

	"gorm.io/gorm"

	"github.com/tigerowo/infinite-canvas/model"
)

// ListUserPackages 查询用户全部套餐实例。
func ListUserPackages(userID string) ([]model.UserPackage, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var items []model.UserPackage
	if err := db.Where("user_id = ?", userID).Order("created_at DESC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// ListPackagePeriods 查询套餐的全部周期。
func ListPackagePeriods(packageIDs []string) ([]model.UserPackagePeriod, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	if len(packageIDs) == 0 {
		return nil, nil
	}
	var items []model.UserPackagePeriod
	if err := db.Where("package_id IN ?", packageIDs).Order("period_index ASC").Find(&items).Error; err != nil {
		return nil, err
	}
	return items, nil
}

// ActiveUserPackage 当前生效且未过期的套餐（同一套餐有效期内限购一张）。
func ActiveUserPackage(userID, planKey, now string) (model.UserPackage, bool, error) {
	db, err := DB()
	if err != nil {
		return model.UserPackage{}, false, err
	}
	var item model.UserPackage
	err = db.Where("user_id = ? AND plan_key = ? AND expires_at > ?", userID, planKey, now).
		Order("expires_at DESC").First(&item).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.UserPackage{}, false, nil
		}
		return model.UserPackage{}, false, err
	}
	return item, true, nil
}

// InsertUserPackageNoCharge 管理员发放：写入套餐与周期，不扣钱包、不写扣款流水。
func InsertUserPackageNoCharge(userID string, pkg model.UserPackage, periods []model.UserPackagePeriod) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Create(&pkg).Error; err != nil {
			return err
		}
		if len(periods) > 0 {
			return tx.Create(&periods).Error
		}
		return nil
	})
}

// ExtendUserPackage 延长套餐有效期并追加周期，不扣钱包（购买时已在外部扣款）。
func ExtendUserPackage(pkgID, expiresAt string, periods []model.UserPackagePeriod) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Transaction(func(tx *gorm.DB) error {
		if err := tx.Model(&model.UserPackage{}).Where("id = ?", pkgID).
			UpdateColumn("expires_at", expiresAt).Error; err != nil {
			return err
		}
		if len(periods) > 0 {
			return tx.Create(&periods).Error
		}
		return nil
	})
}

// ListPackagePeriodIndex 取套餐已有周期数量，用于叠加时续接序号。
func LastPackagePeriodIndex(pkgID string) (int, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var maxIndex *int
	if err := db.Model(&model.UserPackagePeriod{}).Where("package_id = ?", pkgID).
		Select("MAX(period_index)").Scan(&maxIndex).Error; err != nil {
		return 0, err
	}
	if maxIndex == nil {
		return -1, nil
	}
	return *maxIndex, nil
}

// ChargeWalletForPackage 购买套餐时从钱包扣款并写流水。
func ChargeWalletForPackage(userID, logID, remark string, price float64, now string) (model.User, error) {
	db, err := DB()
	if err != nil {
		return model.User{}, err
	}
	var user model.User
	err = db.Transaction(func(tx *gorm.DB) error {
		update := tx.Model(&model.User{}).
			Where("id = ? AND credits >= CAST(? AS DECIMAL(20,4))", userID, price).
			Updates(map[string]any{
				"credits":    gorm.Expr("ROUND(credits - CAST(? AS DECIMAL(20,4)), 4)", price),
				"updated_at": now,
			})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected == 0 {
			return errInsufficientCredits
		}
		current, found, err := findUser(tx, "id = ?", userID)
		if err != nil {
			return err
		}
		if !found {
			return gorm.ErrRecordNotFound
		}
		user = current
		return tx.Save(&model.CreditLog{
			ID: logID, UserID: userID, Type: model.CreditLogTypePackagePurchase,
			Amount: -price, Balance: user.Credits, Remark: remark, CreatedAt: now,
		}).Error
	})
	return user, err
}

// InsertUserPackage 事务写入套餐实例与其周期，并从钱包扣款。
func InsertUserPackage(userID string, pkg model.UserPackage, periods []model.UserPackagePeriod, price float64, now string) (model.User, error) {
	db, err := DB()
	if err != nil {
		return model.User{}, err
	}
	var user model.User
	err = db.Transaction(func(tx *gorm.DB) error {
		update := tx.Model(&model.User{}).
			Where("id = ? AND credits >= CAST(? AS DECIMAL(20,4))", userID, price).
			Updates(map[string]any{
				"credits":    gorm.Expr("ROUND(credits - CAST(? AS DECIMAL(20,4)), 4)", price),
				"updated_at": now,
			})
		if update.Error != nil {
			return update.Error
		}
		if update.RowsAffected == 0 {
			return errInsufficientCredits
		}
		if err := tx.Create(&pkg).Error; err != nil {
			return err
		}
		if len(periods) > 0 {
			if err := tx.Create(&periods).Error; err != nil {
				return err
			}
		}
		current, found, err := findUser(tx, "id = ?", userID)
		if err != nil {
			return err
		}
		if !found {
			return gorm.ErrRecordNotFound
		}
		user = current
		log := model.CreditLog{
			ID:        pkg.ID,
			UserID:    userID,
			Type:      model.CreditLogTypePackagePurchase,
			Amount:    -price,
			Balance:   user.Credits,
			RelatedID: pkg.ID,
			Remark:    "购买套餐 " + pkg.PlanName,
			CreatedAt: now,
		}
		return tx.Save(&log).Error
	})
	return user, err
}

var errInsufficientCredits = errors.New("insufficient credits")

// IsInsufficientCredits 判断是否余额不足。
func IsInsufficientCredits(err error) bool { return errors.Is(err, errInsufficientCredits) }

// ConsumePackagePeriod 扣减当前周期额度；额度不足时返回 false，交由钱包扣费。
func ConsumePackagePeriod(periodID string, credits float64, now string) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	update := db.Model(&model.UserPackagePeriod{}).
		Where("id = ? AND period_end > ? AND used + CAST(? AS DECIMAL(20,6)) <= user_package_periods.credits + 0.000001", periodID, now, credits).
		UpdateColumn("used", gorm.Expr("ROUND(used + CAST(? AS DECIMAL(20,6)), 6)", credits))
	if update.Error != nil {
		return false, update.Error
	}
	return update.RowsAffected > 0, nil
}

// RefundPackagePeriod 套餐扣费失败或退费时归还周期额度。
func RefundPackagePeriod(periodID string, credits float64) error {
	db, err := DB()
	if err != nil {
		return err
	}
	// CASE WHEN 兼容 SQLite/MySQL/PostgreSQL（GREATEST 在 SQLite 不存在）。
	return db.Model(&model.UserPackagePeriod{}).Where("id = ?", periodID).
		UpdateColumn("used", gorm.Expr("CASE WHEN used - CAST(? AS DECIMAL(20,6)) > 0 THEN ROUND(used - CAST(? AS DECIMAL(20,6)), 6) ELSE 0 END", credits, credits)).Error
}

// SumPackageUsed 统计套餐用量：since 为空统计全部。
func SumPackageUsed(userID, since string) (float64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	// 统计与窗口有交集的周期（当前周期即使早已开始，其用量也属于本周）。
	tx := db.Model(&model.UserPackagePeriod{}).Where("user_id = ?", userID)
	if since != "" {
		tx = tx.Where("period_end > ?", since)
	}
	var total float64
	if err := tx.Select("COALESCE(SUM(used), 0)").Scan(&total).Error; err != nil {
		return 0, err
	}
	return total, nil
}

// CurrentPackagePeriod 取套餐当前周期（period_start <= now < period_end）。
func CurrentPackagePeriod(packageID, now string) (model.UserPackagePeriod, bool, error) {
	db, err := DB()
	if err != nil {
		return model.UserPackagePeriod{}, false, err
	}
	var item model.UserPackagePeriod
	err = db.Where("package_id = ? AND period_start <= ? AND period_end > ?", packageID, now, now).
		Order("period_index ASC").First(&item).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.UserPackagePeriod{}, false, nil
		}
		return model.UserPackagePeriod{}, false, err
	}
	return item, true, nil
}

// InsertPackageUsage 记录套餐扣费流水。
func InsertPackageUsage(usage model.UserPackageUsage) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Create(&usage).Error
}

// LatestUnrefundedPackageUsage 取最近一条未退费的套餐流水，退费时只归还一次。
func LatestUnrefundedPackageUsage(userID, modelName string, credits float64) (model.UserPackageUsage, bool, error) {
	db, err := DB()
	if err != nil {
		return model.UserPackageUsage{}, false, err
	}
	var item model.UserPackageUsage
	err = db.Where("user_id = ? AND model = ? AND refunded = ?", userID, modelName, false).
		Order("created_at DESC").First(&item).Error
	if err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return model.UserPackageUsage{}, false, nil
		}
		return model.UserPackageUsage{}, false, err
	}
	if credits > 0 && item.Credits+0.000001 < credits {
		return model.UserPackageUsage{}, false, nil
	}
	return item, true, nil
}

// MarkPackageUsageRefunded 标记流水已退费，避免重复归还。
func MarkPackageUsageRefunded(id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.UserPackageUsage{}).Where("id = ?", id).
		Updates(map[string]any{"refunded": true}).Error
}
