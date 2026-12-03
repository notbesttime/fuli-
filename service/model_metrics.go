package service

import (
	"log"
	"sort"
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
func RecordModelMetric(userID, modelName string, status int, durationMs int64, responseChars int, credits float64) {
	name := strings.TrimSpace(modelName)
	if name == "" {
		return
	}
	event := model.ModelMetricEvent{
		ID:            uuid.NewString(),
		UserID:        userID,
		Model:         name,
		Status:        status,
		Credits:       credits,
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
	until := time.Now().UTC()
	since := until.Add(-window).Format(time.RFC3339)
	events, err := repository.ListModelMetricEvents("", since, until.Format(time.RFC3339))
	if err != nil {
		return nil, err
	}
	type aggregate struct {
		sample       ModelMetricSample
		totalLatency int64
		throughput   float64
		throughputN  int
	}
	byModel := map[string]*aggregate{}
	for _, event := range events {
		item, ok := byModel[event.Model]
		if !ok {
			item = &aggregate{sample: ModelMetricSample{Model: event.Model}}
			byModel[event.Model] = item
		}
		item.sample.Calls++
		if event.Status == 0 || event.Status >= 400 {
			item.sample.Failed++
		}
		item.totalLatency += event.DurationMs
		if event.OutputTokens >= 32 && event.DurationMs > 0 {
			item.throughput += float64(event.OutputTokens) * 1000 / float64(event.DurationMs)
			item.throughputN++
		}
	}
	result := make(map[string]ModelMetricSample, len(byModel))
	for name, item := range byModel {
		item.sample.SuccessRate = 1
		if item.sample.Calls > 0 {
			item.sample.SuccessRate = float64(item.sample.Calls-item.sample.Failed) / float64(item.sample.Calls)
			item.sample.AvgLatencyMs = float64(item.totalLatency) / float64(item.sample.Calls)
		}
		if item.throughputN > 0 {
			item.sample.AvgThroughput = item.throughput / float64(item.throughputN)
		}
		result[name] = item.sample
	}
	return result, nil
}

// UserTokenSeries 用户 token 用量明细聚合。
type UserDailyPoint struct {
	Date         string  `json:"date"`
	Calls        int64   `json:"calls"`
	InputTokens  int64   `json:"inputTokens"`
	OutputTokens int64   `json:"outputTokens"`
	CacheTokens  int64   `json:"cacheTokens"`
	Credits      float64 `json:"credits"`
}

type UserModelPoint struct {
	Model        string  `json:"model"`
	Calls        int64   `json:"calls"`
	InputTokens  int64   `json:"inputTokens"`
	OutputTokens int64   `json:"outputTokens"`
	CacheTokens  int64   `json:"cacheTokens"`
	Credits      float64 `json:"credits"`
}

// BuildUserTokenAnalytics 按 CST 日期与模型聚合事件。
func BuildUserTokenAnalytics(userID string, since, until time.Time) ([]UserDailyPoint, []UserModelPoint, error) {
	events, err := repository.ListModelMetricEvents(userID, since.UTC().Format(time.RFC3339), until.UTC().Format(time.RFC3339))
	if err != nil {
		return nil, nil, err
	}
	cst := time.FixedZone("CST", 8*3600)
	daily := map[string]*UserDailyPoint{}
	byModel := map[string]*UserModelPoint{}
	for _, event := range events {
		stamp, parseErr := time.Parse(time.RFC3339, event.CreatedAt)
		day := event.CreatedAt
		if parseErr == nil {
			day = stamp.In(cst).Format("2006-01-02")
		} else if len(event.CreatedAt) >= 10 {
			day = event.CreatedAt[:10]
		}
		point, ok := daily[day]
		if !ok {
			point = &UserDailyPoint{Date: day}
			daily[day] = point
		}
		point.Calls++
		point.InputTokens += int64(event.InputTokens)
		point.OutputTokens += int64(event.OutputTokens)
		point.CacheTokens += int64(event.CacheTokens)
		point.Credits += event.Credits

		modelPoint, ok := byModel[event.Model]
		if !ok {
			modelPoint = &UserModelPoint{Model: event.Model}
			byModel[event.Model] = modelPoint
		}
		modelPoint.Calls++
		modelPoint.InputTokens += int64(event.InputTokens)
		modelPoint.OutputTokens += int64(event.OutputTokens)
		modelPoint.CacheTokens += int64(event.CacheTokens)
		modelPoint.Credits += event.Credits
	}
	dailyList := make([]UserDailyPoint, 0, len(daily))
	for _, point := range daily {
		dailyList = append(dailyList, *point)
	}
	sort.Slice(dailyList, func(i, j int) bool { return dailyList[i].Date < dailyList[j].Date })
	modelList := make([]UserModelPoint, 0, len(byModel))
	for _, point := range byModel {
		modelList = append(modelList, *point)
	}
	sort.Slice(modelList, func(i, j int) bool {
		left := modelList[i].InputTokens + modelList[i].OutputTokens
		right := modelList[j].InputTokens + modelList[j].OutputTokens
		if left != right {
			return left > right
		}
		return modelList[i].Calls > modelList[j].Calls
	})
	return dailyList, modelList, nil
}
