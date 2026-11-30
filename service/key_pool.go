package service

import (
	"strings"
	"sync"
	"time"

	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/repository"
)

// Key 池：一个渠道可配置多个 API Key（逗号 / 换行 / 分号分隔），按轮询使用；
// 某个 Key 失败（401/402/403/429）时只冷却该 Key，不影响同渠道其它 Key。

type keyStat struct {
	Uses       int64
	Failures   int64
	LastStatus int
	LastFailAt time.Time
}

var (
	keyPoolMu        sync.Mutex
	keyRoundRobin    = map[string]uint64{}
	keyCooldownUntil = map[string]time.Time{}
	keyStats         = map[string]*keyStat{}
)

func keyStatFor(channelID, key string) *keyStat {
	bucket := channelID + "\x00" + key
	if stat, ok := keyStats[bucket]; ok {
		return stat
	}
	stat := &keyStat{}
	keyStats[bucket] = stat
	return stat
}

// ChannelAPIKeys 解析渠道配置里的多个 Key。
func ChannelAPIKeys(channel model.ModelChannel) []string {
	fields := strings.FieldsFunc(channel.APIKey, func(r rune) bool {
		return r == ',' || r == '\n' || r == '\r' || r == ';' || r == '|'
	})
	keys := make([]string, 0, len(fields))
	seen := map[string]bool{}
	for _, field := range fields {
		key := strings.TrimSpace(field)
		if key == "" || seen[key] {
			continue
		}
		seen[key] = true
		keys = append(keys, key)
	}
	return keys
}

// PickChannelAPIKey 选择一个可用 Key：跳过冷却中的 Key，轮询分配。
func PickChannelAPIKey(channel model.ModelChannel) string {
	keys := ChannelAPIKeys(channel)
	if len(keys) == 0 {
		return ""
	}
	if len(keys) == 1 {
		return keys[0]
	}
	keyPoolMu.Lock()
	defer keyPoolMu.Unlock()
	now := time.Now()
	start := keyRoundRobin[channel.ID]
	for offset := uint64(0); offset < uint64(len(keys)); offset++ {
		index := (start + offset) % uint64(len(keys))
		key := keys[index]
		if until, ok := keyCooldownUntil[channel.ID+"\x00"+key]; ok && now.Before(until) {
			continue
		}
		keyRoundRobin[channel.ID] = index + 1
		keyStatFor(channel.ID, key).Uses++
		return key
	}
	// 全部冷却：仍返回轮询到的那个，避免整渠道不可用
	index := start % uint64(len(keys))
	keyRoundRobin[channel.ID] = index + 1
	return keys[index]
}

// MarkChannelAPIKeyFailed 标记某个 Key 进入冷却。
func MarkChannelAPIKeyFailed(channelID, apiKey string, status int) {
	key := normalizeAPIKeyValue(apiKey)
	if key == "" {
		return
	}
	cooldown := 60 * time.Second
	switch status {
	case 401, 403:
		cooldown = 300 * time.Second
	case 402:
		cooldown = 300 * time.Second
	case 429:
		cooldown = 60 * time.Second
	default:
		return
	}
	keyPoolMu.Lock()
	defer keyPoolMu.Unlock()
	keyCooldownUntil[channelID+"\x00"+key] = time.Now().Add(cooldown)
	stat := keyStatFor(channelID, key)
	stat.Failures++
	stat.LastStatus = status
	stat.LastFailAt = time.Now()
}

// KeyStatus 单把 Key 的运行状态。
type KeyStatus struct {
	Label             string  `json:"label"`
	Masked            string  `json:"masked"`
	Available         bool    `json:"available"`
	CooldownRemainSec float64 `json:"cooldownRemainSec"`
	Uses              int64   `json:"uses"`
	Failures          int64   `json:"failures"`
	LastStatus        int     `json:"lastStatus"`
	LastFailAt        string  `json:"lastFailAt"`
}

// ChannelKeyPoolStatus 返回渠道内每个 Key 的状态，供后台展示。
func ChannelKeyPoolStatus(channel model.ModelChannel) []KeyStatus {
	keys := ChannelAPIKeys(channel)
	result := make([]KeyStatus, 0, len(keys))
	keyPoolMu.Lock()
	defer keyPoolMu.Unlock()
	now := time.Now()
	for index, key := range keys {
		status := KeyStatus{Label: "key#" + itoa(index+1), Masked: maskAPIKey(key), Available: true}
		if until, ok := keyCooldownUntil[channel.ID+"\x00"+key]; ok && now.Before(until) {
			status.Available = false
			status.CooldownRemainSec = until.Sub(now).Seconds()
		}
		if stat, ok := keyStats[channel.ID+"\x00"+key]; ok {
			status.Uses = stat.Uses
			status.Failures = stat.Failures
			status.LastStatus = stat.LastStatus
			if !stat.LastFailAt.IsZero() {
				status.LastFailAt = stat.LastFailAt.Format(time.RFC3339)
			}
		}
		result = append(result, status)
	}
	return result
}

func maskAPIKey(key string) string {
	if len(key) <= 8 {
		return "****"
	}
	return key[:6] + "****" + key[len(key)-4:]
}

func normalizeAPIKeyValue(raw string) string {
	value := strings.TrimSpace(raw)
	value = strings.TrimPrefix(value, "Bearer ")
	value = strings.TrimPrefix(value, "bearer ")
	return strings.TrimSpace(value)
}

func itoa(value int) string {
	if value == 0 {
		return "0"
	}
	digits := make([]byte, 0, 4)
	for value > 0 {
		digits = append([]byte{byte('0' + value%10)}, digits...)
		value /= 10
	}
	return string(digits)
}

// IsKeyPoolError 判断是否属于「Key 本身」的错误，可换 Key 重试。
func IsKeyPoolError(status int) bool {
	switch status {
	case 401, 402, 403, 429:
		return true
	}
	return false
}

// ChannelHasAvailableKey 渠道是否还有未冷却的 Key（且配置了多个 Key）。
func ChannelHasAvailableKey(channel model.ModelChannel) bool {
	keys := ChannelAPIKeys(channel)
	if len(keys) < 2 {
		return false
	}
	keyPoolMu.Lock()
	defer keyPoolMu.Unlock()
	now := time.Now()
	for _, key := range keys {
		if until, ok := keyCooldownUntil[channel.ID+"\x00"+key]; ok && now.Before(until) {
			continue
		}
		return true
	}
	return false
}

// ChannelKeyPoolAll 返回所有渠道的 Key 池状态。
func ChannelKeyPoolAll() (map[string][]KeyStatus, error) {
	settings, err := repository.GetSettings()
	if err != nil {
		return nil, err
	}
	channels := normalizePrivateSetting(settings.Private).Channels
	result := make(map[string][]KeyStatus)
	for _, channel := range channels {
		if len(ChannelAPIKeys(channel)) == 0 {
			continue
		}
		result[channel.ID] = ChannelKeyPoolStatus(channel)
	}
	return result, nil
}
