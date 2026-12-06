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
	"sort"
	"strings"
	"sync"
	"time"

	_ "image/gif"
	_ "image/png"
)

// generatedImageDir 生成图落盘目录（相对后端工作目录）。
var generatedImageDir = filepath.Join("data", "generated")

var generatedImageNamePattern = regexp.MustCompile("^[a-f0-9]{32}.jpg$")

// 原图只在服务器内存里短暂保留，供浏览器生成后立刻拉取一次并保存到本地；
// 服务器不落盘原图，也不长期持有。
const (
	generatedOriginalTTL   = 30 * time.Minute
	generatedOriginalLimit = 256 << 20
)

type generatedOriginal struct {
	data      []byte
	mimeType  string
	expiresAt time.Time
}

var (
	generatedOriginalMu    sync.Mutex
	generatedOriginals     = map[string]generatedOriginal{}
	generatedOriginalBytes int
)

// ArchiveGeneratedImageJPEG 把上游返回的内联图片转成 JPEG（质量 88）后落盘。
// 同时返回原图字节与 MIME，供调用方放进内存短期缓存。
func ArchiveGeneratedImageJPEG(dataURL string) (string, int64, []byte, string, error) {
	raw, mimeType, err := decodeInlineImage(dataURL)
	if err != nil {
		return "", 0, nil, "", err
	}
	decoded, _, err := image.Decode(bytes.NewReader(raw))
	if err != nil {
		return "", 0, nil, "", err
	}
	bounds := decoded.Bounds()
	canvas := image.NewRGBA(image.Rect(0, 0, bounds.Dx(), bounds.Dy()))
	draw.Draw(canvas, canvas.Bounds(), image.NewUniform(color.White), image.Point{}, draw.Src)
	draw.Draw(canvas, canvas.Bounds(), decoded, bounds.Min, draw.Over)
	var encoded bytes.Buffer
	if err := jpeg.Encode(&encoded, canvas, &jpeg.Options{Quality: 88}); err != nil {
		return "", 0, nil, "", err
	}
	if err := os.MkdirAll(generatedImageDir, 0o755); err != nil {
		return "", 0, nil, "", err
	}
	seed := make([]byte, 16)
	if _, err := rand.Read(seed); err != nil {
		return "", 0, nil, "", err
	}
	name := hex.EncodeToString(seed) + ".jpg"
	if err := os.WriteFile(filepath.Join(generatedImageDir, name), encoded.Bytes(), 0o644); err != nil {
		return "", 0, nil, "", err
	}
	return name, int64(encoded.Len()), raw, mimeType, nil
}

// RememberGeneratedImageOriginal 把原图放进短期内存缓存，供浏览器拉取一次。
func RememberGeneratedImageOriginal(name string, data []byte, mimeType string) {
	if !generatedImageNamePattern.MatchString(name) || len(data) == 0 {
		return
	}
	if mimeType == "" {
		mimeType = "image/png"
	}
	generatedOriginalMu.Lock()
	defer generatedOriginalMu.Unlock()
	now := time.Now()
	for key, item := range generatedOriginals {
		if now.After(item.expiresAt) {
			generatedOriginalBytes -= len(item.data)
			delete(generatedOriginals, key)
		}
	}
	if existing, ok := generatedOriginals[name]; ok {
		generatedOriginalBytes -= len(existing.data)
		delete(generatedOriginals, name)
	}
	for generatedOriginalBytes+len(data) > generatedOriginalLimit && len(generatedOriginals) > 0 {
		oldestKey := ""
		var oldest time.Time
		for key, item := range generatedOriginals {
			if oldestKey == "" || item.expiresAt.Before(oldest) {
				oldestKey, oldest = key, item.expiresAt
			}
		}
		generatedOriginalBytes -= len(generatedOriginals[oldestKey].data)
		delete(generatedOriginals, oldestKey)
	}
	generatedOriginals[name] = generatedOriginal{data: data, mimeType: mimeType, expiresAt: now.Add(generatedOriginalTTL)}
	generatedOriginalBytes += len(data)
}

// GeneratedImageOriginal 取回仍在内存缓存中的原图。
func GeneratedImageOriginal(name string) ([]byte, string, bool) {
	if !generatedImageNamePattern.MatchString(name) {
		return nil, "", false
	}
	generatedOriginalMu.Lock()
	defer generatedOriginalMu.Unlock()
	item, ok := generatedOriginals[name]
	if !ok {
		return nil, "", false
	}
	if time.Now().After(item.expiresAt) {
		generatedOriginalBytes -= len(item.data)
		delete(generatedOriginals, name)
		return nil, "", false
	}
	return item.data, item.mimeType, true
}

// CleanupGeneratedImageFiles 删除超过保留期的 JPEG，并在目录超限时按最旧优先清理。
func CleanupGeneratedImageFiles(before time.Time, maxBytes int64) (int, error) {
	entries, err := os.ReadDir(generatedImageDir)
	if err != nil {
		if os.IsNotExist(err) {
			return 0, nil
		}
		return 0, err
	}
	type fileEntry struct {
		name    string
		size    int64
		modTime time.Time
	}
	files := make([]fileEntry, 0, len(entries))
	var total int64
	removed := 0
	for _, entry := range entries {
		if entry.IsDir() {
			continue
		}
		info, err := entry.Info()
		if err != nil {
			continue
		}
		if info.ModTime().Before(before) {
			if os.Remove(filepath.Join(generatedImageDir, entry.Name())) == nil {
				removed++
			}
			continue
		}
		files = append(files, fileEntry{name: entry.Name(), size: info.Size(), modTime: info.ModTime()})
		total += info.Size()
	}
	if maxBytes > 0 && total > maxBytes && len(files) > 0 {
		sort.Slice(files, func(i, j int) bool { return files[i].modTime.Before(files[j].modTime) })
		for _, file := range files {
			if total <= maxBytes {
				break
			}
			if os.Remove(filepath.Join(generatedImageDir, file.name)) == nil {
				total -= file.size
				removed++
			}
		}
	}
	return removed, nil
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

func decodeInlineImage(value string) ([]byte, string, error) {
	text := strings.TrimSpace(value)
	if !strings.HasPrefix(text, "data:") {
		return nil, "", errors.New("不是内联图片")
	}
	comma := strings.Index(text, ",")
	if comma < 0 {
		return nil, "", errors.New("图片编码无效")
	}
	meta := text[len("data:"):comma]
	if !strings.Contains(meta, ";base64") {
		return nil, "", errors.New("图片编码不受支持")
	}
	mimeType := strings.TrimSpace(strings.TrimSuffix(meta, ";base64"))
	if !strings.HasPrefix(mimeType, "image/") {
		mimeType = "image/png"
	}
	raw, err := base64.StdEncoding.DecodeString(text[comma+1:])
	if err != nil {
		return nil, "", err
	}
	if len(raw) == 0 {
		return nil, "", errors.New("图片内容为空")
	}
	return raw, mimeType, nil
}
