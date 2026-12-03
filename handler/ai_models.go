package handler

import (
	"encoding/json"
	"log"
	"net/http"

	"github.com/tigerowo/infinite-canvas/service"
)

// AIModels OpenAI 兼容的模型列表接口，按 API Key 绑定的调用分组返回。
func AIModels(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "无效的 API 密钥")
		return
	}
	models, err := service.APIModelsForGroup(user.PreferredGroup, service.APIKeyAllowedModelList(user.APIKey))
	if err != nil {
		log.Printf("list api models failed: %v", err)
		FailWithStatus(w, http.StatusInternalServerError, "读取模型列表失败")
		return
	}
	data := make([]map[string]any, 0, len(models))
	for _, name := range models {
		data = append(data, map[string]any{"id": name, "object": "model", "created": 0, "owned_by": "fuli"})
	}
	w.Header().Set("Content-Type", "application/json")
	if err := json.NewEncoder(w).Encode(map[string]any{"object": "list", "data": data}); err != nil {
		log.Printf("write api models failed: %v", err)
	}
}
