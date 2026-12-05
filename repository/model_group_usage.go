package repository

import (
	"errors"
	"time"

	"github.com/tigerowo/infinite-canvas/model"
	"gorm.io/gorm"
	"gorm.io/gorm/clause"
)

func GetModelGroupUsage(groupID string) (int64, error) {
	db, err := DB()
	if err != nil {
		return 0, err
	}
	var row model.ModelGroupUsage
	err = db.Where("group_id = ?", groupID).First(&row).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return 0, nil
	}
	return row.Used, err
}

// AddModelGroupUsage 原子增减分组共享次数；limit>0 时超限返回 false。
func AddModelGroupUsage(groupID string, delta, limit int64) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	exhausted := false
	err = db.Transaction(func(tx *gorm.DB) error {
		var row model.ModelGroupUsage
		err := tx.Clauses(clause.Locking{Strength: "UPDATE"}).Where("group_id = ?", groupID).First(&row).Error
		if errors.Is(err, gorm.ErrRecordNotFound) {
			row = model.ModelGroupUsage{GroupID: groupID}
			if err := tx.Create(&row).Error; err != nil {
				return err
			}
		} else if err != nil {
			return err
		}
		next := row.Used + delta
		if next < 0 {
			next = 0
		}
		if limit > 0 && delta > 0 && next > limit {
			exhausted = true
			return nil
		}
		return tx.Model(&model.ModelGroupUsage{}).Where("group_id = ?", groupID).
			Updates(map[string]any{"used": next, "updated_at": time.Now().UTC().Format(time.RFC3339)}).Error
	})
	return !exhausted, err
}
