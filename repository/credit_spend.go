package repository

import (
	"database/sql"

	"github.com/tigerowo/infinite-canvas/model"
)

// UserTotalSpent 返回用户累计消费的算力点（只统计扣费，不抵扣退款）。
func UserTotalSpent(userID string) (float64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var total sql.NullFloat64
	err = db.Model(&model.CreditLog{}).Where("user_id = ?", userID).
		Select("COALESCE(SUM(CASE WHEN amount < 0 THEN -amount ELSE 0 END), 0)").Scan(&total).Error
	if err != nil {
		return 0, err
	}
	if !total.Valid {
		return 0, nil
	}
	return total.Float64, nil
}
