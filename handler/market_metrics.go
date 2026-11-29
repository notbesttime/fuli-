package handler

import (
	"net/http"
	"time"

	"github.com/tigerowo/infinite-canvas/service"
)

// MarketModelMetrics 公开模型广场指标：近 15 分钟状态/延迟/吞吐与冷却渠道。
func MarketModelMetrics(w http.ResponseWriter, r *http.Request) {
	snapshot := service.ModelMetricSnapshot(15 * time.Minute)
	cooling := make([]string, 0)
	for id, health := range service.ChannelHealthMap() {
		if service.IsChannelCooling(health) {
			cooling = append(cooling, id)
		}
	}
	OK(w, map[string]any{"models": snapshot, "coolingChannels": cooling, "windowMinutes": 15})
}
