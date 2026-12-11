package repository

import (
	"errors"
	"strings"

	"github.com/tigerowo/infinite-canvas/model"
	"gorm.io/gorm"
)

func CreateAPIKey(key model.APIKey) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Create(&key).Error
}
func ListUserAPIKeys(userID string) ([]model.APIKey, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	var keys []model.APIKey
	err = db.Where("user_id = ?", userID).Order("created_at desc").Find(&keys).Error
	return keys, err
}
func GetActiveAPIKeyByHash(hash string) (model.APIKey, bool, error) {
	db, err := DB()
	if err != nil {
		return model.APIKey{}, false, err
	}
	var key model.APIKey
	err = db.Where("key_hash = ? AND active = ?", hash, true).First(&key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.APIKey{}, false, nil
	}
	return key, err == nil, err
}
func TouchAPIKey(id, usedAt string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.APIKey{}).Where("id = ? AND active = ?", id, true).Update("last_used_at", usedAt).Error
}

// AddAPIKeyQuotaUsage 增减单个 API Key 的已用额度，不会低于 0。
func AddAPIKeyQuotaUsage(id string, delta float64) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.APIKey{}).Where("id = ?", id).
		UpdateColumn("quota_used", gorm.Expr("GREATEST(quota_used + ?, 0)", delta)).Error
}

func RevokeUserAPIKey(id, userID string) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	var key model.APIKey
	if err := db.Select("id", "active").Where("id = ? AND user_id = ?", id, userID).First(&key).Error; err != nil {
		if errors.Is(err, gorm.ErrRecordNotFound) {
			return false, nil
		}
		return false, err
	}
	return true, db.Model(&key).Update("active", false).Error
}

// DeleteRevokedUserAPIKey 物理删除已停用的密钥；仅停用状态可删，启用中的密钥返回 false。
func DeleteRevokedUserAPIKey(id, userID string) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	result := db.Where("id = ? AND user_id = ? AND active = ?", id, userID, false).Delete(&model.APIKey{})
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

// BulkDeleteRevokedUserAPIKeys 批量物理删除已停用的密钥；启用中或不属于该用户的 ID 会被跳过并返回。
func BulkDeleteRevokedUserAPIKeys(ids []string, userID string) (int64, []string, error) {
	db, err := DB()
	if err != nil {
		return 0, nil, err
	}
	if len(ids) == 0 {
		return 0, nil, nil
	}
	var keys []model.APIKey
	if err := db.Select("id", "active").Where("id IN ? AND user_id = ?", ids, userID).Find(&keys).Error; err != nil {
		return 0, nil, err
	}
	owned := make(map[string]bool, len(keys))
	deletable := make([]string, 0, len(keys))
	skipped := make([]string, 0, len(ids))
	for _, key := range keys {
		owned[key.ID] = true
		if key.Active {
			skipped = append(skipped, key.ID)
			continue
		}
		deletable = append(deletable, key.ID)
	}
	for _, id := range ids {
		if !owned[id] {
			skipped = append(skipped, id)
		}
	}
	if len(deletable) == 0 {
		return 0, skipped, nil
	}
	result := db.Where("id IN ? AND user_id = ? AND active = ?", deletable, userID, false).Delete(&model.APIKey{})
	if result.Error != nil {
		return 0, nil, result.Error
	}
	return result.RowsAffected, skipped, nil
}

// ListAdminAPIKeys 后台分页查询全站 API Key，联表带出用户名，不返回密钥哈希。
func ListAdminAPIKeys(q model.Query) ([]model.AdminAPIKey, int64, error) {
	db, err := DB()
	if err != nil {
		return nil, 0, err
	}
	q.Normalize()
	tx := db.Table("api_keys").Joins("LEFT JOIN users ON users.id = api_keys.user_id")
	if keyword := strings.TrimSpace(q.Keyword); keyword != "" {
		like := "%" + keyword + "%"
		tx = tx.Where("api_keys.name LIKE ? OR api_keys.prefix LIKE ? OR users.username LIKE ? OR users.display_name LIKE ?", like, like, like, like)
	}
	if group := strings.TrimSpace(q.Group); group != "" {
		tx = tx.Where("api_keys.calling_group = ?", group)
	}
	switch strings.TrimSpace(q.Status) {
	case "active":
		tx = tx.Where("api_keys.active = ?", true)
	case "disabled":
		tx = tx.Where("api_keys.active = ?", false)
	}
	var total int64
	if err := tx.Count(&total).Error; err != nil {
		return nil, 0, err
	}
	items := []model.AdminAPIKey{}
	err = tx.Select("api_keys.id AS id, api_keys.user_id AS user_id, users.username AS username, COALESCE(NULLIF(users.display_name, ''), users.username) AS user_display_name, api_keys.name AS name, api_keys.prefix AS prefix, api_keys.calling_group AS calling_group, api_keys.active AS active, api_keys.expires_at AS expires_at, api_keys.quota_limit AS quota_limit, api_keys.quota_used AS quota_used, api_keys.created_at AS created_at, api_keys.last_used_at AS last_used_at").
		Order("api_keys.created_at desc, api_keys.id desc").Offset(q.Offset()).Limit(q.PageSize).Scan(&items).Error
	return items, total, err
}

// GetAdminAPIKey 后台按 ID 查询单条 API Key（联表带用户名，不含哈希）。
func GetAdminAPIKey(id string) (model.AdminAPIKey, bool, error) {
	db, err := DB()
	if err != nil {
		return model.AdminAPIKey{}, false, err
	}
	var item model.AdminAPIKey
	err = db.Table("api_keys").Joins("LEFT JOIN users ON users.id = api_keys.user_id").
		Select("api_keys.id AS id, api_keys.user_id AS user_id, users.username AS username, COALESCE(NULLIF(users.display_name, ''), users.username) AS user_display_name, api_keys.name AS name, api_keys.prefix AS prefix, api_keys.calling_group AS calling_group, api_keys.active AS active, api_keys.expires_at AS expires_at, api_keys.quota_limit AS quota_limit, api_keys.quota_used AS quota_used, api_keys.created_at AS created_at, api_keys.last_used_at AS last_used_at").
		Where("api_keys.id = ?", id).Limit(1).Scan(&item).Error
	if err != nil {
		return model.AdminAPIKey{}, false, err
	}
	if item.ID == "" {
		return model.AdminAPIKey{}, false, nil
	}
	return item, true, nil
}

// GetAPIKeyByID 后台按 ID 查询 API Key（含哈希，仅供内部修改/鉴权使用）。
func GetAPIKeyByID(id string) (model.APIKey, bool, error) {
	db, err := DB()
	if err != nil {
		return model.APIKey{}, false, err
	}
	var key model.APIKey
	err = db.Where("id = ?", id).First(&key).Error
	if errors.Is(err, gorm.ErrRecordNotFound) {
		return model.APIKey{}, false, nil
	}
	return key, err == nil, err
}

// UpdateAdminAPIKey 后台按字段更新 API Key。
func UpdateAdminAPIKey(id string, updates map[string]any) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Model(&model.APIKey{}).Where("id = ?", id).Updates(updates).Error
}

// UpdateUserAPIKey 用户更新自己的密钥；仅限指定字段，且必须属于该用户。
func UpdateUserAPIKey(id, userID string, updates map[string]any) (bool, error) {
	db, err := DB()
	if err != nil {
		return false, err
	}
	if len(updates) == 0 {
		return true, nil
	}
	result := db.Model(&model.APIKey{}).Where("id = ? AND user_id = ?", id, userID).Updates(updates)
	if result.Error != nil {
		return false, result.Error
	}
	return result.RowsAffected > 0, nil
}

// DeleteAPIKey 物理删除 API Key。
func DeleteAPIKey(id string) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Delete(&model.APIKey{}, "id = ?", id).Error
}
