package handler

import (
	"net/http"
	"path"
	"strings"

	"github.com/tigerowo/infinite-canvas/service"
)

// GeneratedImage 提供落盘的生成图（JPEG）。文件名是不可枚举的 32 位十六进制，带长期缓存头。
func GeneratedImage(w http.ResponseWriter, r *http.Request) {
	name := strings.TrimSpace(path.Base(r.URL.Path))
	file, ok := service.GeneratedImageFile(name)
	if !ok {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", "image/jpeg")
	w.Header().Set("Cache-Control", "public, max-age=31536000, immutable")
	http.ServeFile(w, r, file)
}

// GeneratedImageOriginal 提供内存中的原图（生成后 30 分钟内可拉取一次），服务器不落盘。
func GeneratedImageOriginal(w http.ResponseWriter, r *http.Request) {
	rest := strings.TrimPrefix(r.URL.Path, "/api/generated-images/")
	name := strings.TrimSuffix(strings.Trim(rest, "/"), "/original")
	data, mimeType, ok := service.GeneratedImageOriginal(name)
	if !ok || len(data) == 0 {
		http.NotFound(w, r)
		return
	}
	w.Header().Set("Content-Type", mimeType)
	w.Header().Set("Cache-Control", "no-store")
	w.WriteHeader(http.StatusOK)
	_, _ = w.Write(data)
}
