package handler

import (
	"net/http"
	"time"

	"github.com/tigerowo/infinite-canvas/repository"
	"github.com/tigerowo/infinite-canvas/service"
)

// UserTokenUsage 当前用户在指定时间范围内的 token 用量。
// range: today | 24h | 7d | 30d | custom（custom 需 start/end，格式 YYYY-MM-DD）。
func UserTokenUsage(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		Fail(w, "未登录或权限不足")
		return
	}
	loc := time.FixedZone("CST", 8*3600)
	now := time.Now().In(loc)
	var since time.Time
	until := now
	switch r.URL.Query().Get("range") {
	case "24h":
		since = now.Add(-24 * time.Hour)
	case "7d":
		since = now.AddDate(0, 0, -7)
	case "30d":
		since = now.AddDate(0, 0, -30)
	case "custom":
		start, err1 := time.ParseInLocation("2006-01-02", r.URL.Query().Get("start"), loc)
		end, err2 := time.ParseInLocation("2006-01-02", r.URL.Query().Get("end"), loc)
		if err1 != nil || err2 != nil {
			Fail(w, "自定义范围需要 start/end 日期")
			return
		}
		since = start
		until = end.AddDate(0, 0, 1)
		if until.After(now) {
			until = now
		}
	default: // today
		since = time.Date(now.Year(), now.Month(), now.Day(), 0, 0, 0, 0, loc)
	}
	agg, err := repository.AggregateUserTokenUsage(user.ID, since.UTC().Format(time.RFC3339), until.UTC().Format(time.RFC3339))
	if err != nil {
		FailError(w, err)
		return
	}
	minutes := until.Sub(since).Minutes()
	avgRpm := 0.0
	avgTpm := 0.0
	if minutes > 0 {
		avgRpm = float64(agg.Calls) / minutes
		avgTpm = float64(agg.InputTokens+agg.OutputTokens) / minutes
	}
	daily, byModel, analyticsErr := service.BuildUserTokenAnalytics(user.ID, since, until)
	if analyticsErr != nil {
		daily, byModel = nil, nil
	}
	OK(w, map[string]any{
		"daily":        daily,
		"byModel":      byModel,
		"calls":        agg.Calls,
		"inputTokens":  agg.InputTokens,
		"outputTokens": agg.OutputTokens,
		"cacheTokens":  agg.CacheTokens,
		"totalTokens":  agg.InputTokens + agg.OutputTokens,
		"avgRpm":       avgRpm,
		"avgTpm":       avgTpm,
		"from":         since.Format(time.RFC3339),
		"to":           until.Format(time.RFC3339),
	})
}
