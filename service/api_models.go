package service

import (
	"sort"
	"strings"

	"github.com/tigerowo/infinite-canvas/model"
)

// APIModelsForGroup 返回某个调用分组下已定价、已启用渠道可用的模型。
// 用于 OpenAI 兼容的 GET /v1/models，让第三方客户端能发现模型。
func APIModelsForGroup(group string, allowedModels []string) ([]string, error) {
	group = strings.TrimSpace(group)
	if group == "" {
		group = model.DefaultUserGroup
	}
	settings, err := PublicSettings()
	if err != nil {
		return nil, err
	}
	allowedSet := map[string]bool{}
	for _, name := range allowedModels {
		allowedSet[strings.TrimSpace(name)] = true
	}
	seen := map[string]bool{}
	result := []string{}
	for _, channel := range settings.ModelChannel.Channels {
		if !channel.Enabled {
			continue
		}
		allowed := group == "auto" || len(channel.Groups) == 0
		if group != "auto" {
			for _, item := range channel.Groups {
				if item == group {
					allowed = true
					break
				}
			}
		}
		if !allowed {
			continue
		}
		for _, name := range channel.Models {
			name = strings.TrimSpace(name)
			if name == "" || seen[name] || (len(allowedSet) > 0 && !allowedSet[name]) {
				continue
			}
			seen[name] = true
			result = append(result, name)
		}
	}
	sort.Strings(result)
	return result, nil
}
