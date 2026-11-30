package service

import (
	"strings"
	"sync"
	"sync/atomic"

	"github.com/tigerowo/infinite-canvas/model"
)

// ChannelBaseURLs 解析渠道的多地址配置。
// 多个地址用换行 / 逗号 / 分号 / 竖线 / 空格分隔，自动去掉空项与重复项。
func ChannelBaseURLs(value string) []string {
	fields := strings.FieldsFunc(value, func(r rune) bool {
		switch r {
		case '\n', '\r', ',', ';', '|', ' ', '\t':
			return true
		}
		return false
	})
	urls := make([]string, 0, len(fields))
	seen := make(map[string]struct{}, len(fields))
	for _, field := range fields {
		field = strings.TrimRight(strings.TrimSpace(field), "/")
		if field == "" {
			continue
		}
		if _, exists := seen[field]; exists {
			continue
		}
		seen[field] = struct{}{}
		urls = append(urls, field)
	}
	return urls
}

// FirstChannelBaseURL 取第一个地址，供只能使用单个地址的场景（探活、拉模型、轮询等）兜底。
func FirstChannelBaseURL(value string) string {
	urls := ChannelBaseURLs(value)
	if len(urls) == 0 {
		return strings.TrimSpace(value)
	}
	return urls[0]
}

var channelURLCounters sync.Map // channelID -> *uint64

func nextChannelURLIndex(channelID string, total int) int {
	if total <= 1 {
		return 0
	}
	value, _ := channelURLCounters.LoadOrStore(channelID, new(uint64))
	counter, ok := value.(*uint64)
	if !ok {
		return 0
	}
	return int((atomic.AddUint64(counter, 1) - 1) % uint64(total))
}

// PickChannelBaseURL 多地址轮询：返回把 BaseURL 收敛成单个地址的渠道副本。
func PickChannelBaseURL(channel model.ModelChannel) model.ModelChannel {
	urls := ChannelBaseURLs(channel.BaseURL)
	if len(urls) == 0 {
		return channel
	}
	channel.BaseURL = urls[nextChannelURLIndex(channel.ID, len(urls))]
	return channel
}

// ExpandChannelBaseURLs 把「一个渠道配置多个地址」展开成多个同 ID 的候选渠道，
// 便于调用失败时在同一渠道内顺序切换地址；单地址渠道原样保留。
func ExpandChannelBaseURLs(channels []model.ModelChannel) []model.ModelChannel {
	result := make([]model.ModelChannel, 0, len(channels))
	for _, channel := range channels {
		urls := ChannelBaseURLs(channel.BaseURL)
		if len(urls) <= 1 {
			if len(urls) == 1 {
				channel.BaseURL = urls[0]
			}
			result = append(result, channel)
			continue
		}
		start := nextChannelURLIndex(channel.ID, len(urls))
		for offset := 0; offset < len(urls); offset++ {
			copied := channel
			copied.BaseURL = urls[(start+offset)%len(urls)]
			result = append(result, copied)
		}
	}
	return result
}
