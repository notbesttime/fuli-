package service

import (
	"encoding/json"
	"net"
	"sort"
	"strings"

	"github.com/tigerowo/infinite-canvas/model"
)

func apiKeyList(raw string) []string {
	raw = strings.TrimSpace(raw)
	if raw == "" {
		return nil
	}
	var values []string
	if json.Unmarshal([]byte(raw), &values) != nil {
		return nil
	}
	return values
}

// APIKeyAllowedModelList 返回密钥限制的模型列表；空表示不限制。
func APIKeyAllowedModelList(key *model.APIKey) []string {
	if key == nil {
		return nil
	}
	return apiKeyList(key.AllowedModels)
}

// APIKeyAllowsModel 判断 API Key 是否允许调用某模型；空列表表示不限制。
func APIKeyAllowsModel(user model.AuthUser, modelName string) bool {
	if user.APIKey == nil {
		return true
	}
	allowed := apiKeyList(user.APIKey.AllowedModels)
	if len(allowed) == 0 {
		return true
	}
	modelName = strings.TrimSpace(modelName)
	for _, item := range allowed {
		if strings.TrimSpace(item) == modelName {
			return true
		}
	}
	return false
}

// APIKeyAllowsIP 判断请求来源 IP 是否命中白名单；空列表表示不限制。
func APIKeyAllowsIP(key model.APIKey, clientIP string) bool {
	allowed := apiKeyList(key.AllowedIPs)
	if len(allowed) == 0 {
		return true
	}
	host := strings.TrimSpace(clientIP)
	if parsedHost, _, err := net.SplitHostPort(host); err == nil {
		host = parsedHost
	}
	ip := net.ParseIP(host)
	if ip == nil {
		return false
	}
	for _, rule := range allowed {
		rule = strings.TrimSpace(rule)
		if strings.Contains(rule, "/") {
			_, network, err := net.ParseCIDR(rule)
			if err == nil && network.Contains(ip) {
				return true
			}
			continue
		}
		if target := net.ParseIP(rule); target != nil && target.Equal(ip) {
			return true
		}
	}
	return false
}

// ResolveSmartGroupForModel 为“智能路由”选择支持该模型且倍率最低的分组。
func ResolveSmartGroupForModel(modelName string) string {
	settings, err := PublicSettings()
	if err != nil {
		return model.DefaultUserGroup
	}
	groupRatio := map[string]float64{}
	for _, group := range settings.ModelChannel.Pricing.Groups {
		groupRatio[group.ID] = group.Ratio
	}
	candidates := map[string]bool{}
	for _, channel := range settings.ModelChannel.Channels {
		if !channel.Enabled || !containsString(channel.Models, modelName) {
			continue
		}
		groups := channel.Groups
		if len(groups) == 0 {
			groups = []string{model.DefaultUserGroup}
		}
		for _, group := range groups {
			if group != "" {
				candidates[group] = true
			}
		}
	}
	if len(candidates) == 0 {
		return model.DefaultUserGroup
	}
	if candidates[model.DefaultUserGroup] {
		return model.DefaultUserGroup
	}
	result := model.DefaultUserGroup
	best := groupRatio[result]
	if best <= 0 {
		best = 1
	}
	list := make([]string, 0, len(candidates))
	for group := range candidates {
		list = append(list, group)
	}
	sort.Strings(list)
	for _, group := range list {
		ratio := groupRatio[group]
		if ratio <= 0 {
			continue
		}
		if ratio < best {
			best = ratio
			result = group
		}
	}
	return result
}

func containsString(values []string, target string) bool {
	target = strings.TrimSpace(target)
	for _, value := range values {
		if strings.TrimSpace(value) == target {
			return true
		}
	}
	return false
}
