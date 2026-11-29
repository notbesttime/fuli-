package service

import (
	"strings"
	"sync"
	"time"
)

// ModelMetricSample 模型级运行指标（进程内滚动统计，用于模型广场展示）。
type ModelMetricSample struct {
	Model         string  `json:"model"`
	Calls         int64   `json:"calls"`
	Failed        int64   `json:"failed"`
	SuccessRate   float64 `json:"successRate"`
	AvgLatencyMs  float64 `json:"avgLatencyMs"`
	AvgThroughput float64 `json:"avgThroughput"`
	LastUsedAt    string  `json:"lastUsedAt"`
	Idle          bool    `json:"idle"`
}

type modelMetricState struct {
	mu         sync.Mutex
	calls      int64
	failed     int64
	totalMs    int64
	totalChars int64
	lastAt     time.Time
}

var modelMetricRegistry sync.Map // model -> *modelMetricState

// RecordModelMetric 记录一次调用结果，供模型广场状态/延迟/吞吐展示。
func RecordModelMetric(modelName string, status int, durationMs int64, responseChars int) {
	name := strings.TrimSpace(modelName)
	if name == "" {
		return
	}
	value, _ := modelMetricRegistry.LoadOrStore(name, &modelMetricState{})
	state := value.(*modelMetricState)
	state.mu.Lock()
	defer state.mu.Unlock()
	state.calls++
	if status == 0 || status >= 400 {
		state.failed++
	}
	if durationMs > 0 {
		state.totalMs += durationMs
	}
	if responseChars > 0 {
		state.totalChars += int64(responseChars)
	}
	state.lastAt = time.Now()
}

// ModelMetricSnapshot 返回指标快照；窗口内无调用的模型标记为 Idle。
func ModelMetricSnapshot(window time.Duration) map[string]ModelMetricSample {
	result := make(map[string]ModelMetricSample)
	cutoff := time.Now().Add(-window)
	modelMetricRegistry.Range(func(key, value any) bool {
		name, _ := key.(string)
		state := value.(*modelMetricState)
		state.mu.Lock()
		calls, failed, totalMs, totalChars, lastAt := state.calls, state.failed, state.totalMs, state.totalChars, state.lastAt
		state.mu.Unlock()
		if calls == 0 {
			return true
		}
		sample := ModelMetricSample{Model: name, Calls: calls, Failed: failed, SuccessRate: 1}
		if lastAt.Before(cutoff) {
			sample.Idle = true
			sample.LastUsedAt = lastAt.Format(time.RFC3339)
			result[name] = sample
			return true
		}
		if calls > 0 {
			sample.SuccessRate = float64(calls-failed) / float64(calls)
			sample.AvgLatencyMs = float64(totalMs) / float64(calls)
			if sample.AvgLatencyMs > 0 {
				// 粗估吞吐：响应字符数 / 2 作为输出 token 数。
				sample.AvgThroughput = (float64(totalChars) / 2) / (sample.AvgLatencyMs / 1000)
			}
		}
		sample.LastUsedAt = lastAt.Format(time.RFC3339)
		result[name] = sample
		return true
	})
	return result
}
