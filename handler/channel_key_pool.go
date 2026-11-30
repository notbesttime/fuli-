package handler

import (
	"net/http"

	"github.com/tigerowo/infinite-canvas/service"
)

// AdminChannelKeyPool 返回各渠道 Key 池状态（含冷却、使用与失败计数）。
func AdminChannelKeyPool(w http.ResponseWriter, r *http.Request) {
	result, err := service.ChannelKeyPoolAll()
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, result)
}
