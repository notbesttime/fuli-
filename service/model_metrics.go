package service

import (
	"log"
	"strings"
	"time"

	"github.com/google/uuid"
	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/repository"
)

// ModelMetricSample 模型级运行指标（用于模型广场展示）。
type ModelMetricSample struct {
	Model         string  `json:"model"`
	Calls         int64   `json:"calls"`
	Failed        int64   `json:"failed"`
	SuccessRate   float64 `json:"successRate"`
	AvgLatencyMs  float64 `json:"avgLatencyMs"`
	AvgThroughput float64 `json:"avgThroughput"`
	Idle          bool    `json:"idle"`
}

// RecordModelMetric 记录一次调用（落库，重启不丢）。
func RecordModelMetric(userID, modelName string, status int, durationMs int64, responseChars int) {
	name := strings.TrimSpace(modelName)
	if name == "" {
		return
	}
	event := model.ModelMetricEvent{
		ID:            uuid.NewString(),
		UserID:        userID,
		Model:         name,
		Status:        status,
		DurationMs:    durationMs,
		ResponseChars: responseChars,
		CreatedAt:     now(),
	}
	if err := repository.InsertModelMetricEvent(event); err != nil {
		log.Printf("record model metric failed: model=%s err=%v", name, err)
	}
}

// RecordModelTokenUsage 回填最近一次调用的真实 token 数，用于精确吞吐。
func RecordModelTokenUsage(userID, modelName string, inputTokens, outputTokens, cacheTokens int) {
	if inputTokens <= 0 && outputTokens <= 0 && cacheTokens <= 0 {
		return
	}
	if err := repository.UpdateLatestModelMetricTokens(userID, strings.TrimSpace(modelName), inputTokens, outputTokens, cacheTokens); err != nil {
		log.Printf("record model tokens failed: model=%s err=%v", modelName, err)
	}
}

// ModelMetricSnapshot 聚合窗口内指标；窗口内无调用的模型标记 Idle。
func ModelMetricSnapshot(window time.Duration) (map[string]ModelMetricSample, error) {
	since := time.Now().Add(-window).UTC().Format(time.RFC3339)
	rows, err := repository.AggregateModelMetrics(since)
	if err != nil {
		return nil, err
	}
	result := make(map[string]ModelMetricSample, len(rows))
	for _, row := range rows {
		sample := ModelMetricSample{Model: row.Model, Calls: row.Calls, Failed: row.Failed, SuccessRate: 1}
		if row.Calls > 0 {
			sample.SuccessRate = float64(row.Calls-row.Failed) / float64(row.Calls)
		}
		sample.AvgLatencyMs = row.AvgDurationMs
		// 优先用真实输出 token；没有则按响应字符估算。
		tokens := float64(row.SumOutTokens)
		if tokens <= 0 {
			tokens = float64(row.SumChars) / 2
		}
		if sample.AvgLatencyMs > 0 && row.Calls > 0 {
			sample.AvgThroughput = (tokens / float64(row.Calls)) / (sample.AvgLatencyMs / 1000)
		}
		result[row.Model] = sample
	}
	return result, nil
}
