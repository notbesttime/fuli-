package service

import (
	"crypto/rand"
	"crypto/sha256"
	"encoding/base64"
	"encoding/hex"
	"encoding/json"
	"errors"
	"fmt"
	"net"
	"strings"
	"time"
	"unicode/utf8"

	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/repository"
)

var ErrInvalidAPIKey = errors.New("invalid api key")

func ListAPIKeys(userID string) ([]model.APIKeySummary, error) {
	keys, err := repository.ListUserAPIKeys(userID)
	if err != nil {
		return nil, err
	}
	items := make([]model.APIKeySummary, 0, len(keys))
	for _, key := range keys {
		items = append(items, key.Summary())
	}
	return items, nil
}

type CreateAPIKeyInput struct {
	Name          string   `json:"name"`
	Group         string   `json:"group"`
	Groups        []string `json:"groups"`
	Provider      string   `json:"provider"`
	SmartRoute    bool     `json:"smartRoute"`
	ExpiresAt     string   `json:"expiresAt"`
	Quantity      int      `json:"quantity"`
	QuotaLimit    float64  `json:"quotaLimit"`
	AllowedModels []string `json:"allowedModels"`
	AllowedIPs    []string `json:"allowedIPs"`
	PackageKey    bool     `json:"packageKey"` // 套餐独立密钥：只能调用套餐绑定分组
}

func CreateAPIKey(userID, name, group string) (model.APIKeyCreated, error) {
	return CreateAPIKeys(userID, CreateAPIKeyInput{Name: name, Group: group})
}

func CreateAPIKeys(userID string, input CreateAPIKeyInput) (model.APIKeyCreated, error) {
	name := strings.TrimSpace(input.Name)
	if name == "" || utf8.RuneCountInString(name) > 191 {
		return model.APIKeyCreated{}, safeMessageError{message: "密钥名称不能为空且不能超过 191 个字符"}
	}
	quantity := input.Quantity
	if quantity <= 0 {
		quantity = 1
	}
	if quantity > 20 {
		return model.APIKeyCreated{}, safeMessageError{message: "一次最多创建 20 个密钥"}
	}
	provider := strings.ToLower(strings.TrimSpace(input.Provider))
	if provider == "" {
		provider = "openai"
	}
	if provider != "openai" && provider != "anthropic" && provider != "other" {
		return model.APIKeyCreated{}, safeMessageError{message: "不支持的密钥类型"}
	}
	group := strings.TrimSpace(input.Group)
	// 兼容前端只传 groups 的情况：第一项为主动力分组。
	if group == "" && len(input.Groups) > 0 {
		group = strings.TrimSpace(input.Groups[0])
	}
	if input.SmartRoute {
		group = "auto"
	}
	// 套餐独立密钥强制锁定套餐分组，不允许智能路由或其他分组。
	if input.PackageKey {
		if input.SmartRoute {
			return model.APIKeyCreated{}, safeMessageError{message: "套餐密钥不支持智能路由"}
		}
		group = model.PackageGroup
		input.Groups = nil
	}
	if group == "" {
		return model.APIKeyCreated{}, safeMessageError{message: "请选择调用分组"}
	}
	settings, err := repository.GetSettings()
	if err != nil {
		return model.APIKeyCreated{}, err
	}
	settings = normalizeSettings(settings)
	// 有序兜底分组：最多 5 个（含主力），逐项校验分组有效。
	fallbackGroups := make([]string, 0, 5)
	if !input.SmartRoute {
		if _, err := configuredGroupRatio(settings.Public.ModelChannel.Pricing.Groups, group); err != nil {
			return model.APIKeyCreated{}, err
		}
		seen := map[string]bool{group: true}
		for _, raw := range input.Groups {
			id := strings.TrimSpace(raw)
			if id == "" || id == group || seen[id] {
				continue
			}
			if _, err := configuredGroupRatio(settings.Public.ModelChannel.Pricing.Groups, id); err != nil {
				return model.APIKeyCreated{}, err
			}
			seen[id] = true
			fallbackGroups = append(fallbackGroups, id)
			if len(fallbackGroups) >= 4 {
				break
			}
		}
	}
	fallbackJSON, _ := json.Marshal(fallbackGroups)
	expiresAt := ""
	if raw := strings.TrimSpace(input.ExpiresAt); raw != "" {
		parsed, parseErr := time.Parse(time.RFC3339, raw)
		if parseErr != nil {
			return model.APIKeyCreated{}, safeMessageError{message: "到期时间格式无效"}
		}
		if !parsed.After(time.Now()) {
			return model.APIKeyCreated{}, safeMessageError{message: "到期时间必须晚于当前时间"}
		}
		expiresAt = parsed.UTC().Format(time.RFC3339)
	}
	if input.QuotaLimit < 0 {
		return model.APIKeyCreated{}, safeMessageError{message: "额度不能为负数"}
	}
	allowedModels, err := normalizeAPIKeyAllowedModels(settings, input.AllowedModels)
	if err != nil {
		return model.APIKeyCreated{}, err
	}
	allowedIPs, err := normalizeAPIKeyAllowedIPs(input.AllowedIPs)
	if err != nil {
		return model.APIKeyCreated{}, err
	}
	modelsJSON, _ := json.Marshal(allowedModels)
	ipsJSON, _ := json.Marshal(allowedIPs)
	items := make([]model.APIKeyCreated, 0, quantity)
	for index := 0; index < quantity; index++ {
		keyName := name
		if quantity > 1 {
			keyName = fmt.Sprintf("%s-%d", name, index+1)
		}
		secret, err := generateAPIKeySecret()
		if err != nil {
			return model.APIKeyCreated{}, err
		}
		createdAt := now()
		key := model.APIKey{
			ID: newID("apikey"), UserID: userID, Name: keyName, KeyHash: hashAPIKeySecret(secret), Prefix: secret[:12],
			Group: group, FallbackGroups: string(fallbackJSON), Provider: provider, SmartRoute: input.SmartRoute, PackageKey: input.PackageKey, Active: true, ExpiresAt: expiresAt,
			QuotaLimit: input.QuotaLimit, AllowedModels: string(modelsJSON), AllowedIPs: string(ipsJSON), CreatedAt: createdAt,
		}
		if err := repository.CreateAPIKey(key); err != nil {
			return model.APIKeyCreated{}, err
		}
		items = append(items, model.APIKeyCreated{
			ID: key.ID, Name: key.Name, Secret: secret, Group: key.Group,
			Groups: model.APIKeyGroupList(key.Group, key.FallbackGroups), Provider: key.Provider,
			SmartRoute: key.SmartRoute, PackageKey: key.PackageKey, ExpiresAt: key.ExpiresAt, QuotaLimit: key.QuotaLimit,
			AllowedModels: allowedModels, AllowedIPs: allowedIPs, CreatedAt: key.CreatedAt,
		})
	}
	result := items[0]
	result.Items = items
	return result, nil
}

func normalizeAPIKeyAllowedModels(settings model.Settings, raw []string) ([]string, error) {
	if len(raw) == 0 {
		return nil, nil
	}
	available := map[string]bool{}
	for _, name := range settings.Public.ModelChannel.AvailableModels {
		available[strings.TrimSpace(name)] = true
	}
	seen := map[string]bool{}
	result := make([]string, 0, len(raw))
	for _, name := range raw {
		name = strings.TrimSpace(name)
		if name == "" || seen[name] {
			continue
		}
		if !available[name] {
			return nil, safeMessageError{message: "模型不在可用列表中：" + name}
		}
		seen[name] = true
		result = append(result, name)
	}
	return result, nil
}

func normalizeAPIKeyAllowedIPs(raw []string) ([]string, error) {
	seen := map[string]bool{}
	result := make([]string, 0, len(raw))
	for _, value := range raw {
		value = strings.TrimSpace(value)
		if value == "" || seen[value] {
			continue
		}
		if strings.Contains(value, "/") {
			if _, _, err := net.ParseCIDR(value); err != nil {
				return nil, safeMessageError{message: "IP 白名单格式无效：" + value}
			}
		} else if net.ParseIP(value) == nil {
			return nil, safeMessageError{message: "IP 白名单格式无效：" + value}
		}
		seen[value] = true
		result = append(result, value)
	}
	return result, nil
}

func RevokeAPIKey(id, userID string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return safeMessageError{message: "密钥不存在"}
	}
	ok, err := repository.RevokeUserAPIKey(id, userID)
	if err != nil {
		return err
	}
	if !ok {
		return safeMessageError{message: "密钥不存在"}
	}
	return nil
}

// UpdateAPIKeyInput 用户可编辑的密钥字段。
type UpdateAPIKeyInput struct {
	Name          string   `json:"name"`
	Group         string   `json:"group"`
	Groups        []string `json:"groups"`
	AllowedModels []string `json:"allowedModels"`
	AllowedIPs    []string `json:"allowedIPs"`
}

// UpdateUserAPIKey 用户编辑自己的密钥：名称、调用组、模型限制、IP 白名单。
func UpdateUserAPIKey(id, userID string, input UpdateAPIKeyInput) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return safeMessageError{message: "密钥不存在"}
	}
	keys, err := repository.ListUserAPIKeys(userID)
	if err != nil {
		return err
	}
	var current model.APIKey
	found := false
	for _, key := range keys {
		if key.ID == id {
			current, found = key, true
			break
		}
	}
	if !found {
		return safeMessageError{message: "密钥不存在"}
	}
	// 套餐独立密钥固定绑定套餐分组，不允许改组。
	if current.PackageKey {
		if strings.TrimSpace(input.Group) != "" && strings.TrimSpace(input.Group) != current.Group {
			return safeMessageError{message: "套餐密钥的调用分组不可修改"}
		}
		if len(input.Groups) > 1 {
			return safeMessageError{message: "套餐密钥不支持兜底分组"}
		}
	}
	settings, err := repository.GetSettings()
	if err != nil {
		return err
	}
	settings = normalizeSettings(settings)
	updates := map[string]any{}
	if name := strings.TrimSpace(input.Name); name != "" {
		if utf8.RuneCountInString(name) > 191 {
			return safeMessageError{message: "密钥名称不能超过 191 个字符"}
		}
		updates["name"] = name
	}
	if !current.PackageKey {
		group := strings.TrimSpace(input.Group)
		if group == "" && len(input.Groups) > 0 {
			group = strings.TrimSpace(input.Groups[0])
		}
		if group != "" && group != current.Group {
			if _, err := configuredGroupRatio(settings.Public.ModelChannel.Pricing.Groups, group); err != nil {
				return err
			}
			updates["calling_group"] = group
			fallbacks := make([]string, 0, 4)
			seen := map[string]bool{group: true}
			for _, raw := range input.Groups {
				item := strings.TrimSpace(raw)
				if item == "" || seen[item] {
					continue
				}
				if _, err := configuredGroupRatio(settings.Public.ModelChannel.Pricing.Groups, item); err != nil {
					return err
				}
				seen[item] = true
				fallbacks = append(fallbacks, item)
				if len(fallbacks) >= 4 {
					break
				}
			}
			fallbackJSON, _ := json.Marshal(fallbacks)
			updates["calling_group_fallbacks"] = string(fallbackJSON)
		}
	}
	if input.AllowedModels != nil {
		allowedModels, err := normalizeAPIKeyAllowedModels(settings, input.AllowedModels)
		if err != nil {
			return err
		}
		modelsJSON, _ := json.Marshal(allowedModels)
		updates["allowed_models"] = string(modelsJSON)
	}
	if input.AllowedIPs != nil {
		allowedIPs, err := normalizeAPIKeyAllowedIPs(input.AllowedIPs)
		if err != nil {
			return err
		}
		ipsJSON, _ := json.Marshal(allowedIPs)
		updates["allowed_ips"] = string(ipsJSON)
	}
	if len(updates) == 0 {
		return nil
	}
	ok, err := repository.UpdateUserAPIKey(id, userID, updates)
	if err != nil {
		return err
	}
	if !ok {
		return safeMessageError{message: "密钥不存在"}
	}
	return nil
}

// RemoveAPIKey 按状态分流：启用中 → 停用；已停用 → 物理删除。
func RemoveAPIKey(id, userID string) (string, error) {
	id = strings.TrimSpace(id)
	if id == "" {
		return "", safeMessageError{message: "密钥不存在"}
	}
	keys, err := repository.ListUserAPIKeys(userID)
	if err != nil {
		return "", err
	}
	found := false
	active := false
	for _, key := range keys {
		if key.ID == id {
			found, active = true, key.Active
			break
		}
	}
	if !found {
		return "", safeMessageError{message: "密钥不存在"}
	}
	if active {
		if err := RevokeAPIKey(id, userID); err != nil {
			return "", err
		}
		return "revoked", nil
	}
	if err := DeleteRevokedAPIKey(id, userID); err != nil {
		return "", err
	}
	return "deleted", nil
}

// MaxBulkDeleteAPIKeys 单次批量删除上限，防止误操作一次清空。
const MaxBulkDeleteAPIKeys = 100

// BulkRemoveAPIKeysResult 批量删除结果。
type BulkRemoveAPIKeysResult struct {
	Deleted int      `json:"deleted"`
	Skipped []string `json:"skipped"`
}

// BulkRemoveAPIKeys 批量删除已停用的密钥；启用中或不属于该用户的 ID 会被跳过。
func BulkRemoveAPIKeys(ids []string, userID string) (BulkRemoveAPIKeysResult, error) {
	result := BulkRemoveAPIKeysResult{Skipped: []string{}}
	unique := make([]string, 0, len(ids))
	seen := map[string]bool{}
	for _, raw := range ids {
		id := strings.TrimSpace(raw)
		if id == "" || seen[id] {
			continue
		}
		seen[id] = true
		unique = append(unique, id)
	}
	if len(unique) == 0 {
		return result, safeMessageError{message: "请选择要删除的密钥"}
	}
	if len(unique) > MaxBulkDeleteAPIKeys {
		return result, safeMessageError{message: "一次最多删除 100 个密钥"}
	}
	deleted, skipped, err := repository.BulkDeleteRevokedUserAPIKeys(unique, userID)
	if err != nil {
		return result, err
	}
	result.Deleted = int(deleted)
	if len(skipped) > 0 {
		result.Skipped = skipped
	}
	return result, nil
}

// DeleteRevokedAPIKey 删除已停用的密钥，避免列表堆积。启用中的密钥必须先停用。
func DeleteRevokedAPIKey(id, userID string) error {
	id = strings.TrimSpace(id)
	if id == "" {
		return safeMessageError{message: "密钥不存在"}
	}
	ok, err := repository.DeleteRevokedUserAPIKey(id, userID)
	if err != nil {
		return err
	}
	if !ok {
		return safeMessageError{message: "密钥不存在或仍在启用中，请先停用"}
	}
	return nil
}

func AuthenticateAPIKey(secret string) (model.AuthUser, error) {
	if !strings.HasPrefix(secret, "sk-fuli-") {
		return model.AuthUser{}, ErrInvalidAPIKey
	}
	key, ok, err := repository.GetActiveAPIKeyByHash(hashAPIKeySecret(secret))
	if err != nil {
		return model.AuthUser{}, err
	}
	if !ok {
		return model.AuthUser{}, ErrInvalidAPIKey
	}
	if apiKeyExpired(key.ExpiresAt) {
		return model.AuthUser{}, ErrInvalidAPIKey
	}
	user, ok, err := repository.GetUserByID(key.UserID)
	if err != nil {
		return model.AuthUser{}, err
	}
	if !ok || user.Status != model.UserStatusActive || user.Role == model.UserRoleGuest {
		return model.AuthUser{}, ErrInvalidAPIKey
	}
	if err := repository.TouchAPIKey(key.ID, now()); err != nil {
		return model.AuthUser{}, err
	}
	authUser := model.PublicUser(user)
	authUser.PreferredGroup = key.Group
	authUser.Groups = model.APIKeyGroupList(key.Group, key.FallbackGroups)
	authUser.APIKey = &key
	return authUser, nil
}

// AdminAPIKeyInput 后台可编辑的 API Key 字段。
type AdminAPIKeyInput struct {
	Name      string `json:"name"`
	Group     string `json:"group"`
	ExpiresAt string `json:"expiresAt"`
	Active    *bool  `json:"active"`
}

// ListAdminAPIKeys 后台全站 API Key 列表，附带过期标记。
func ListAdminAPIKeys(q model.Query) (model.AdminAPIKeyList, error) {
	items, total, err := repository.ListAdminAPIKeys(q)
	if err != nil {
		return model.AdminAPIKeyList{}, err
	}
	for i := range items {
		items[i].Expired = apiKeyExpired(items[i].ExpiresAt)
	}
	return model.AdminAPIKeyList{Items: items, Total: total}, nil
}

// SaveAdminAPIKey 后台编辑 API Key 的名称、调用组、过期时间与启用状态。
func SaveAdminAPIKey(id string, input AdminAPIKeyInput) (model.AdminAPIKey, error) {
	id = strings.TrimSpace(id)
	if _, ok, err := repository.GetAPIKeyByID(id); err != nil {
		return model.AdminAPIKey{}, err
	} else if !ok {
		return model.AdminAPIKey{}, safeMessageError{message: "密钥不存在"}
	}
	updates := map[string]any{}
	if name := strings.TrimSpace(input.Name); name != "" {
		if utf8.RuneCountInString(name) > 191 {
			return model.AdminAPIKey{}, safeMessageError{message: "密钥名称不能超过 191 个字符"}
		}
		updates["name"] = name
	}
	if group := strings.TrimSpace(input.Group); group != "" {
		settings, err := repository.GetSettings()
		if err != nil {
			return model.AdminAPIKey{}, err
		}
		settings = normalizeSettings(settings)
		if _, err := configuredGroupRatio(settings.Public.ModelChannel.Pricing.Groups, group); err != nil {
			return model.AdminAPIKey{}, err
		}
		updates["calling_group"] = group
	}
	expiresAt := strings.TrimSpace(input.ExpiresAt)
	if expiresAt != "" {
		if _, err := time.Parse(time.RFC3339, expiresAt); err != nil {
			return model.AdminAPIKey{}, safeMessageError{message: "到期时间格式无效"}
		}
	}
	updates["expires_at"] = expiresAt
	if input.Active != nil {
		updates["active"] = *input.Active
	}
	if len(updates) > 0 {
		if err := repository.UpdateAdminAPIKey(id, updates); err != nil {
			return model.AdminAPIKey{}, err
		}
	}
	return adminAPIKeyByID(id)
}

// SetAdminAPIKeyActive 后台启用或禁用 API Key。
func SetAdminAPIKeyActive(id string, active bool) (model.AdminAPIKey, error) {
	id = strings.TrimSpace(id)
	if _, ok, err := repository.GetAPIKeyByID(id); err != nil {
		return model.AdminAPIKey{}, err
	} else if !ok {
		return model.AdminAPIKey{}, safeMessageError{message: "密钥不存在"}
	}
	if err := repository.UpdateAdminAPIKey(id, map[string]any{"active": active}); err != nil {
		return model.AdminAPIKey{}, err
	}
	return adminAPIKeyByID(id)
}

// DeleteAdminAPIKey 后台删除 API Key。
func DeleteAdminAPIKey(id string) error {
	return repository.DeleteAPIKey(strings.TrimSpace(id))
}

func adminAPIKeyByID(id string) (model.AdminAPIKey, error) {
	item, ok, err := repository.GetAdminAPIKey(id)
	if err != nil {
		return model.AdminAPIKey{}, err
	}
	if !ok {
		return model.AdminAPIKey{}, safeMessageError{message: "密钥不存在"}
	}
	item.Expired = apiKeyExpired(item.ExpiresAt)
	return item, nil
}

func apiKeyExpired(expiresAt string) bool {
	expiresAt = strings.TrimSpace(expiresAt)
	if expiresAt == "" {
		return false
	}
	expireTime, err := time.Parse(time.RFC3339, expiresAt)
	if err != nil {
		return false
	}
	return time.Now().After(expireTime)
}

func generateAPIKeySecret() (string, error) {
	entropy := make([]byte, 32)
	if _, err := rand.Read(entropy); err != nil {
		return "", err
	}
	return "sk-fuli-" + base64.RawURLEncoding.EncodeToString(entropy), nil
}
func hashAPIKeySecret(secret string) string {
	hash := sha256.Sum256([]byte(secret))
	return hex.EncodeToString(hash[:])
}
