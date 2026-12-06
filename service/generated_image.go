package service

import (
	"bytes"
	"crypto/rand"
	"encoding/base64"
	"encoding/hex"
	"errors"
	"image"
	"image/color"
	"image/draw"
	"image/jpeg"
	"os"
	"path/filepath"
	"regexp"
	"strings"

	_ "image/gif"
	_ "image/png"
)

// generatedImageDir 生成图落盘目录（相对后端工作目录）。
var generatedImageDir = filepath.Join("data", "generated")

var generatedImageNamePattern = regexp.MustCompile("^[a-f0-9]{32}.jpg$")

// ArchiveGeneratedImageJPEG 把上游返回的内联图片转成 JPEG（质量 88）后落盘，返回文件名。
// 原图只保留在浏览器本地缓存，服务器只保存压缩后的 JPEG，避免历史记录被 base64 撑大。
func ArchiveGeneratedImageJPEG(dataURL string) (string, int64, error) {
	raw, err := decodeInlineImage(dataURL)
	if err != nil {
		return "", 0, err
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", 0, err
	}
	bounds := decoded.Bounds()
	canvas := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(canvas, canvas.Bounds(), decoded, bounds.Min, draw.Over)
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, canvas, &jpeg.Options{Quality: 88}); err != nil {
		return "", 0, err
	}
	if err := os.MkdirAll(generatedImageDir, 0o755); err != nil {
		return "", 0, err
	}
	seed := make([]byte, 16)
	if _, err := rand.Read(seed); err != nil {
		return "", 0, err
	}
	name := hex.EncodeToString(seed) + ".jpg"
	if err := os.WriteFile(filepath.Join(generatedImageDir, name), encoded.Bytes(), 0o644); err != nil {
		return "", 0, err
	}
	return name, int64(encoded.Len()), nil
}

// GeneratedImageFile 返回生成图文件路径；名称不合法或文件不存在时返回 false。
func GeneratedImageFile(name string) (string, bool) {
	if !generatedImageNamePattern.MatchString(name) {
		return "", false
	}
	full := filepath.Join(generatedImageDir, name)
	info, err := os.Stat(full)
	if err != nil || info.IsDir() {
		return "", false
	}
	return full, true
}

// GeneratedImageURL 生成图对外访问地址。
func GeneratedImageURL(name string) string {
	return "/api/generated-images/" + name
}

func decodeInlineImage(value string) ([]byte, error) {
	text := strings.TrimSpace(value)
	if !strings.HasPrefix(text, "data:") {
		return nil, errors.New("不是内联图片")
	}
	comma := strings.Index(text, ",")
	if comma < 0 {
		return nil, errors.New("图片编码无效")
	}
	if !strings.Contains(text[len("data:"):comma], ";base64") {
		return nil, errors.New("图片编码不受支持")
	}
	raw, err := base64.StdEncoding.DecodeString(text[comma+1:])
	if err != nil {
		return nil, err
	}
	if len(raw) == 0 {
		return nil, errors.New("图片内容为空")
	}
	return raw, nil
}
