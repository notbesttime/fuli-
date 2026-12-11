package model

import (
	"encoding/json"
	"strings"
)

type APIKey struct {
	ID            string  `json:"-" gorm:"primaryKey;size:64"`
	UserID        string  `json:"-" gorm:"size:64;index:idx_api_keys_user_created,priority:1"`
	Name          string  `json:"-" gorm:"size:191"`
	KeyHash       string  `json:"-" gorm:"size:64;uniqueIndex"`
	Prefix        string  `json:"-" gorm:"size:32"`
	Group         string  `json:"-" gorm:"column:calling_group;size:64"`
	FallbackGroups string  `json:"-" gorm:"column:calling_group_fallbacks;type:text"` // 有序兜底分组 JSON 数组
	Provider      string  `json:"-" gorm:"size:32"`
	SmartRoute    bool    `json:"-" gorm:"not null;default:false"`
	PackageKey    bool    `json:"-" gorm:"column:package_key;not null;default:false"`
	Active        bool    `json:"-" gorm:"not null;default:true"`
	ExpiresAt     string  `json:"-" gorm:"size:64"`
	QuotaLimit    float64 `json:"-" gorm:"type:decimal(20,6);not null;default:0"`
	QuotaUsed     float64 `json:"-" gorm:"type:decimal(20,6);not null;default:0"`
	AllowedModels string  `json:"-" gorm:"type:text"`
	AllowedIPs    string  `json:"-" gorm:"type:text"`
	CreatedAt     string  `json:"-" gorm:"size:64;index:idx_api_keys_user_created,priority:2"`
	LastUsedAt    string  `json:"-" gorm:"size:64"`
}

// AdminAPIKey 后台视角的 API Key 摘要，永不包含密钥哈希或明文。
type AdminAPIKey struct {
	ID              string `json:"id" gorm:"column:id"`
	UserID          string `json:"userId" gorm:"column:user_id"`
	Username        string `json:"username" gorm:"column:username"`
	UserDisplayName string `json:"userDisplayName" gorm:"column:user_display_name"`
	Name            string `json:"name" gorm:"column:name"`
	Prefix          string `json:"prefix" gorm:"column:prefix"`
	Group           string `json:"group" gorm:"column:calling_group"`
	Active          bool   `json:"active" gorm:"column:active"`
	ExpiresAt       string  `json:"expiresAt" gorm:"column:expires_at"`
	QuotaLimit      float64 `json:"quotaLimit" gorm:"column:quota_limit"`
	QuotaUsed       float64 `json:"quotaUsed" gorm:"column:quota_used"`
	CreatedAt       string  `json:"createdAt" gorm:"column:created_at"`
	LastUsedAt      string `json:"lastUsedAt" gorm:"column:last_used_at"`
	Expired         bool   `json:"expired" gorm:"-"`
}

type AdminAPIKeyList struct {
	Items []AdminAPIKey `json:"items"`
	Total int64         `json:"total"`
}

type APIKeySummary struct {
	ID            string   `json:"id"`
	Name          string   `json:"name"`
	Prefix        string   `json:"prefix"`
	Group         string   `json:"group"`
	Groups        []string `json:"groups,omitempty"`
	Provider      string   `json:"provider"`
	SmartRoute    bool     `json:"smartRoute"`
	PackageKey    bool     `json:"packageKey"`
	Active        bool     `json:"active"`
	ExpiresAt     string   `json:"expiresAt,omitempty"`
	QuotaLimit    float64  `json:"quotaLimit"`
	QuotaUsed     float64  `json:"quotaUsed"`
	AllowedModels []string `json:"allowedModels,omitempty"`
	AllowedIPs    []string `json:"allowedIPs,omitempty"`
	CreatedAt     string   `json:"createdAt"`
	LastUsedAt    string   `json:"lastUsedAt,omitempty"`
}

type APIKeyCreated struct {
	ID            string          `json:"id"`
	Name          string          `json:"name"`
	Secret        string          `json:"secret"`
	Group         string          `json:"group"`
	Groups        []string        `json:"groups,omitempty"`
	Provider      string          `json:"provider"`
	SmartRoute    bool            `json:"smartRoute"`
	PackageKey    bool            `json:"packageKey"`
	ExpiresAt     string          `json:"expiresAt,omitempty"`
	QuotaLimit    float64         `json:"quotaLimit"`
	AllowedModels []string        `json:"allowedModels,omitempty"`
	AllowedIPs    []string        `json:"allowedIPs,omitempty"`
	CreatedAt     string          `json:"createdAt"`
	Items         []APIKeyCreated `json:"items,omitempty"`
}

func (key APIKey) Summary() APIKeySummary {
	return APIKeySummary{
		ID: key.ID, Name: key.Name, Prefix: key.Prefix, Group: key.Group,
		Groups: APIKeyGroupList(key.Group, key.FallbackGroups), Provider: key.Provider, SmartRoute: key.SmartRoute, PackageKey: key.PackageKey, Active: key.Active,
		ExpiresAt: key.ExpiresAt, QuotaLimit: key.QuotaLimit, QuotaUsed: key.QuotaUsed,
		AllowedModels: apiKeyJSONList(key.AllowedModels), AllowedIPs: apiKeyJSONList(key.AllowedIPs),
		CreatedAt: key.CreatedAt, LastUsedAt: key.LastUsedAt,
	}
}

// apiKeyGroupList 返回有序调用组列表：主分组在前，兜底分组在后；旧数据没有兜底字段时只返回主分组。
func APIKeyGroupList(group, fallbackRaw string) []string {
	result := make([]string, 0, 5)
	if group = strings.TrimSpace(group); group != "" {
		result = append(result, group)
	}
	for _, item := range apiKeyJSONList(fallbackRaw) {
		if item != "" && item != group && !containsKeyGroup(result, item) && len(result) < 5 {
			result = append(result, item)
		}
	}
	return result
}

func containsKeyGroup(values []string, target string) bool {
	for _, value := range values {
		if value == target {
			return true
		}
	}
	return false
}

func apiKeyJSONList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var values []string
	if json.Unmarshal([]byte(raw), &values) != nil {
		return nil
	}
	result := make([]string, 0, len(values))
	for _, value := range values {
		if value = strings.TrimSpace(value); value != "" {
			result = append(result, value)
		}
	}
	return result
}
