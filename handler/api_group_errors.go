package handler

import (
	"fmt"
	"net/http"
	"strings"
)

// apiGroupError 保存单个调用组的失败原因（已脱敏），用于多组兜底汇总。
type apiGroupError struct {
	Group   string
	Message string
}

// sanitizedAPIErrorMessage 把上游/渠道的原始报错映射为固定文案，绝不泄露上游地址、Key 或原文。
// 中文版用于 Fail(w, ...) 的用户可见错误；英文版供前端按语言切换时展示。
func sanitizedAPIErrorMessage(status int, upstream string) (zh, en string) {
	text := strings.ToLower(strings.TrimSpace(upstream))
	switch {
	case status == http.StatusUnauthorized, status == http.StatusPaymentRequired, status == http.StatusForbidden,
		strings.Contains(text, "invalid api key"), strings.Contains(text, "quota"), strings.Contains(text, "insufficient"), strings.Contains(text, "balance"), strings.Contains(text, "credit"):
		return "密钥无效或额度不足", "Invalid API key or insufficient quota"
	case status == http.StatusTooManyRequests, strings.Contains(text, "rate limit"), strings.Contains(text, "too many"):
		return "请求过于频繁", "Too many requests"
	case status == 408, status == 504, strings.Contains(text, "timeout"), strings.Contains(text, "timed out"):
		return "请求超时", "Request timed out"
	case status >= http.StatusInternalServerError:
		return "服务暂时不可用", "Service temporarily unavailable"
	case strings.Contains(text, "model not found"), strings.Contains(text, "does not support"), strings.Contains(text, "not supported"):
		return "当前分组不支持该模型", "This group does not support the model"
	case strings.Contains(text, "裸露"), strings.Contains(text, "色情"), strings.Contains(text, "情色"),
		strings.Contains(text, "content policy"), strings.Contains(text, "moderation"),
		strings.Contains(text, "upstream_text_reply"), strings.Contains(text, "safety"), strings.Contains(text, "violat"):
		return "提示词可能触发上游内容安全限制，请修改后重试", "The prompt may violate the upstream content safety policy. Please adjust and retry."
	case status == 0:
		return "网络连接失败", "Network connection failed"
	default:
		return "调用失败", "Request failed"
	}
}

// formatGroupFailures 把多组失败汇总成用户可见文案（不泄露上游信息）。
func formatGroupFailures(failures []apiGroupError) (zh, en string) {
	if len(failures) == 0 {
		return "所有调用分组均不可用，请稍后重试", "All routing groups are unavailable. Please try again later."
	}
	zhParts := make([]string, 0, len(failures))
	enParts := make([]string, 0, len(failures))
	for _, item := range failures {
		zhParts = append(zhParts, fmt.Sprintf("%s：%s", item.Group, item.Message))
		enParts = append(enParts, fmt.Sprintf("%s: %s", item.Group, item.Message))
	}
	return strings.Join(zhParts, "；"), strings.Join(enParts, "; ")
}
