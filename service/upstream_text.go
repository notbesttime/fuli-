package service

import (
	"regexp"
	"strings"
)

// upstreamRedactedPlaceholder 是上游地址脱敏后的统一占位文案。
const upstreamRedactedPlaceholder = "[上游调用失败]"

// upstreamRateLimitText 是上游“繁忙/限流”类报错的统一文案。
const upstreamRateLimitText = "上游限流"

// ownSiteHosts 是我们自己的域名，日志里保留（例如生成图片的直链），其余上游域名一律脱敏。
var ownSiteHosts = []string{"touchmile.cn", "localhost", "127.0.0.1"}

var (
	upstreamURLPattern  = regexp.MustCompile(`(?i)\bhttps?://[^\s"'<>()\[\]{}，。；、]+`)
	upstreamHostPattern = regexp.MustCompile(`(?i)\b[a-z0-9][a-z0-9-]{0,62}(?:\.[a-z0-9-]{1,63})*\.(?:com|cn|net|org|top|io|ai|xyz|dev|cc|me|co|info|site|online|shop|vip|app|cloud|pro|link|live|tech|store|fun|space|icu|biz)(?::\d{1,5})?(?:/[^\s"'<>()\[\]{}，。；、]*)?`)
	upstreamIPPattern   = regexp.MustCompile(`\b\d{1,3}(?:\.\d{1,3}){3}(?::\d{1,5})?\b`)
)

// RedactUpstreamText 把文本里的上游地址（URL、域名、IP）替换为固定占位文案。
// 所有写日志或展示给用户的上游返回内容都要先过这里，避免暴露上游信息。
func RedactUpstreamText(value string) string {
	if value == "" {
		return ""
	}
	value = upstreamURLPattern.ReplaceAllStringFunc(value, func(match string) string {
		if isOwnSiteAddress(match) {
			return match
		}
		return upstreamRedactedPlaceholder
	})
	value = upstreamHostPattern.ReplaceAllStringFunc(value, func(match string) string {
		if isOwnSiteAddress(match) {
			return match
		}
		return upstreamRedactedPlaceholder
	})
	return upstreamIPPattern.ReplaceAllString(value, upstreamRedactedPlaceholder)
}

// UpstreamRateLimitText 返回上游繁忙/限流的统一对外文案。
func UpstreamRateLimitText() string {
	return upstreamRateLimitText
}

// UpstreamRateLimitReason 判断上游报错是否属于繁忙/限流，是则统一成「上游限流」。
func UpstreamRateLimitReason(value string) string {
	lower := strings.ToLower(value)
	for _, word := range []string{"upstream_busy", "service is busy", "server is busy", "is busy right now", "系统繁忙", "服务繁忙", "负载已饱和", "overloaded"} {
		if strings.Contains(lower, word) {
			return upstreamRateLimitText
		}
	}
	return ""
}

// isOwnSiteAddress 判断地址是否属于我们自己的站点（自己的域名不脱敏）。
func isOwnSiteAddress(address string) bool {
	lower := strings.ToLower(address)
	for _, host := range ownSiteHosts {
		if strings.Contains(lower, host) {
			return true
		}
	}
	return false
}
