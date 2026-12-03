package repository

import (
	"time"

	"github.com/tigerowo/infinite-canvas/model"
)

func InsertModelMetricEvent(event model.ModelMetricEvent) error {
	db, err := DB()
	if err != nil {
		return err
	}
	return db.Create(&event).Error
}

// UpdateLatestModelMetricTokens 回填最近一次同用户同模型事件的 token 数。
func UpdateLatestModelMetricTokens(userID, modelName string, inputTokens, outputTokens, cacheTokens int) error {
	db, err := DB()
	if err != nil {
		return err
	}
	var latest model.ModelMetricEvent
	query := db.Where("model = ? AND created_at >= ?", modelName, time.Now().Add(-2*time.Minute).UTC().Format(time.RFC3339))
	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}
	if err := query.Order("created_at desc").First(&latest).Error; err != nil {
		return err
	}
	return db.Model(&model.ModelMetricEvent{}).Where("id = ?", latest.ID).
		Updates(map[string]any{"input_tokens": inputTokens, "output_tokens": outputTokens, "cache_tokens": cacheTokens}).Error
}

// AggregateModelMetrics 聚合窗口内的指标（全站）。
func AggregateModelMetrics(since string) ([]model.ModelMetricAggregate, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	rows := make([]model.ModelMetricAggregate, 0)
	err = db.Model(&model.ModelMetricEvent{}).
		Select("model, COUNT(*) as calls, SUM(CASE WHEN status = 0 OR status >= 400 THEN 1 ELSE 0 END) as failed, AVG(duration_ms) as avg_duration_ms, SUM(response_chars) as sum_chars, SUM(output_tokens) as sum_out_tokens, AVG(CASE WHEN output_tokens >= 32 AND duration_ms > 0 THEN output_tokens * 1000.0 / duration_ms END) as avg_throughput").
		Where("created_at >= ?", since).
		Group("model").
		Scan(&rows).Error
	return rows, err
}

// UserTokenAggregate 单个用户在时间范围内的 token 汇总。
type UserTokenAggregate struct {
	Calls         int64 `json:"calls"`
	InputTokens   int64 `json:"inputTokens"`
	OutputTokens  int64 `json:"outputTokens"`
	CacheTokens   int64 `json:"cacheTokens"`
	TotalDuration int64 `json:"totalDurationMs"`
}

// AggregateUserTokenUsage 统计某用户在 [since, until) 内的调用与 token 用量。
func AggregateUserTokenUsage(userID, since, until string) (UserTokenAggregate, error) {
	db, err := DB()
	if err != nil {
		return UserTokenAggregate{}, err
	}
	result := UserTokenAggregate{}
	query := db.Model(&model.ModelMetricEvent{}).Where("created_at >= ? AND created_at < ?", since, until)
	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}
	err = query.Select("COUNT(*) as calls, COALESCE(SUM(input_tokens),0) as input_tokens, COALESCE(SUM(output_tokens),0) as output_tokens, COALESCE(SUM(cache_tokens),0) as cache_tokens, COALESCE(SUM(duration_ms),0) as total_duration").Scan(&result).Error
	return result, err
}

// ListModelMetricEvents 读取某用户在 [since, until) 的事件，供按日/按模型聚合。
func ListModelMetricEvents(userID, since, until string) ([]model.ModelMetricEvent, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	items := make([]model.ModelMetricEvent, 0)
	query := db.Where("created_at >= ? AND created_at < ?", since, until)
	if userID != "" {
		query = query.Where("user_id = ?", userID)
	}
	err = query.Order("created_at asc").Find(&items).Error
	return items, err
}
