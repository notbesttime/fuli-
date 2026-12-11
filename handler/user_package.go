package handler

import (
	"encoding/json"
	"net/http"

	"github.com/tigerowo/infinite-canvas/model"
	"github.com/tigerowo/infinite-canvas/service"
)

// UserPackages 返回当前用户的套餐列表与周/月用量。
func UserPackages(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "未登录或权限不足")
		return
	}
	w.Header().Set("Cache-Control", "no-store")
	result, err := service.ListUserPackages(user.ID)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, struct {
		Plans any `json:"plans"`
		*model.UserPackageList
	}{Plans: model.PackagePlans, UserPackageList: &result})
}

// PurchasePackage 使用钱包余额购买套餐。
func PurchasePackage(w http.ResponseWriter, r *http.Request) {
	user, ok := service.UserFromContext(r.Context())
	if !ok {
		FailWithStatus(w, http.StatusUnauthorized, "未登录或权限不足")
		return
	}
	var input struct {
		PlanKey string `json:"planKey"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		Fail(w, "请求参数无效")
		return
	}
	view, updated, err := service.PurchasePackage(user.ID, input.PlanKey)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, struct {
		Package model.UserPackageView `json:"package"`
		User    model.User            `json:"user"`
	}{Package: view, User: updated})
}

// AdminGrantPackage 管理员给用户发放套餐（不扣钱包）。
func AdminGrantPackage(w http.ResponseWriter, r *http.Request, userID string) {
	var input struct {
		PlanKey string `json:"planKey"`
	}
	if err := json.NewDecoder(http.MaxBytesReader(w, r.Body, 4096)).Decode(&input); err != nil {
		Fail(w, "请求参数无效")
		return
	}
	view, err := service.GrantPackage(userID, input.PlanKey)
	if err != nil {
		FailError(w, err)
		return
	}
	OK(w, struct {
		Package model.UserPackageView `json:"package"`
	}{Package: view})
}
