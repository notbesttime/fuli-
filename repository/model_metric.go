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

// UpdateLatestModelMetricTokens 回填最近一次同模型事件的 token 数（token 计费在响应后才拿到 usage）。
func UpdateLatestModelMetricTokens(modelName string, outputTokens, cacheTokens int) error {
	db, err := DB()
	if err != nil {
		return err
	}
	var latest model.ModelMetricEvent
	if err := db.Where("model = ? AND created_at >= ?", modelName, time.Now().Add(-2*time.Minute).UTC().Format(time.RFC3339)).
		Order("created_at desc").First(&latest).Error; err != nil {
		return err
	}
	return db.Model(&model.ModelMetricEvent{}).Where("id = ?", latest.ID).
		Updates(map[string]any{"output_tokens": outputTokens, "cache_tokens": cacheTokens}).Error
}

// AggregateModelMetrics 聚合窗口内的指标。
func AggregateModelMetrics(since string) ([]model.ModelMetricAggregate, error) {
	db, err := DB()
	if err != nil {
		return nil, err
	}
	rows := make([]model.ModelMetricAggregate, 0)
	err = db.Model(&model.ModelMetricEvent{}).
		Select("model, COUNT(*) as calls, SUM(CASE WHEN status = 0 OR status >= 400 THEN 1 ELSE 0 END) as failed, AVG(duration_ms) as avg_duration_ms, SUM(response_chars) as sum_chars, SUM(output_tokens) as sum_out_tokens").
		Where("created_at >= ?", since).
		Group("model").
		Scan(&rows).Error
	return rows, err
}
