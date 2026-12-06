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
