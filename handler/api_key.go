package handler

import (
	"encoding/json"
	"net/http"

	"github.com/tigerowo/infinite-canvas/service"
)

func UserAPIKeys(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "未登录或权限不足")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	items, err := service.ListAPIKeys(user.ID)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, struct {
		Items any `json:"items"`
	}{Items: items})
}

func CreateUserAPIKey(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "未登录或权限不足")
		return
	}
	var input service.CreateAPIKeyInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&input); err != nil {
		Fail(w, "请求参数无效")
		return
	}
	created, err := service.CreateAPIKeys(user.ID, input)
	if err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, created)
}

// UpdateUserAPIKey 用户编辑自己的密钥。
func UpdateUserAPIKey(w http.ResponseWriter, r *http.Request, id string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "未登录或权限不足")
		return
	}
	var input service.UpdateAPIKeyInput
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&input); err != nil {
		Fail(w, "请求参数无效")
		return
	}
	if err := service.UpdateUserAPIKey(id, user.ID, input); err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, map[string]bool{"updated": true})
}

func RevokeUserAPIKey(w http.ResponseWriter, r *http.Request, id string) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "未登录或权限不足")
		return
	}
	// 启用中 → 停用；已停用 → 物理删除，避免列表堆积。
	action, err := service.RemoveAPIKey(id, user.ID)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, map[string]string{"action": action})
}

// BulkDeleteUserAPIKeys 批量删除已停用的密钥。
func BulkDeleteUserAPIKeys(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "未登录或权限不足")
		return
	}
	var input struct {
		IDs []string `json:"ids"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 64*1024)).Decode(&input); err != nil {
		Fail(w, "请求参数无效")
		return
	}
	result, err := service.BulkRemoveAPIKeys(input.IDs, user.ID)
	if err != nil {
		FailError(w, err)
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	OK(w, result)
}
