package model

// ModelMetricEvent 单次调用的指标事件，用于模型广场的状态/延迟/吞吐展示。
type ModelMetricEvent struct {
	ID            string  `json:"id" gorm:"primaryKey"`
	UserID        string  `json:"userId" gorm:"size:64;index"`
	Model         string  `json:"model" gorm:"size:191;index"`
	Status        int     `json:"status"`
	DurationMs    int64   `json:"durationMs"`
	ResponseChars int     `json:"responseChars"`
	Credits       float64 `json:"credits"`
	InputTokens   int     `json:"inputTokens"`
	OutputTokens  int     `json:"outputTokens"`
	CacheTokens   int     `json:"cacheTokens"`
	CreatedAt     string  `json:"createdAt" gorm:"index"`
}

// ModelMetricAggregate 按模型聚合后的指标。
type ModelMetricAggregate struct {
	Model         string  `json:"model"`
	Calls         int64   `json:"calls"`
	Failed        int64   `json:"failed"`
	AvgDurationMs float64 `json:"avgDurationMs"`
	SumChars      int64   `json:"sumChars"`
	SumOutTokens  int64   `json:"sumOutTokens"`
	AvgThroughput float64 `json:"avgThroughput"`
}
