package service

import (
	"log"
	"sync"
	"time"

	"github.com/robfig/cron/v3"
	"github.com/tigerowo/infinite-canvas/repository"
)

const generatedImageCleanupCron = "30 4 * * *"

const (
	generatedImageRetention = 60 * 24 * time.Hour
	generatedImageDiskLimit = int64(12) << 30
)

var (
	generatedImageCron     *cron.Cron
	generatedImageCronOnce sync.Once
)

// StartGeneratedImageCleanupScheduler 每天清理超过 60 天的生成图 JPEG 与历史记录，
// 并在目录超过磁盘上限时按最旧优先清理。
func StartGeneratedImageCleanupScheduler() {
	generatedImageCronOnce.Do(func() {
		generatedImageCron = cron.New()
		if _, err := generatedImageCron.AddFunc(generatedImageCleanupCron, cleanupExpiredGeneratedImages); err != nil {
			log.Printf("add generated image cleanup cron failed err=%v", err)
			return
		}
		generatedImageCron.Start()
	})
	cleanupExpiredGeneratedImages()
}

func cleanupExpiredGeneratedImages() {
	before := time.Now().Add(-generatedImageRetention)
	removed, err := CleanupGeneratedImageFiles(before, generatedImageDiskLimit)
	if err != nil {
		log.Printf("cleanup generated image files failed err=%v", err)
	} else if removed > 0 {
		log.Printf("cleanup generated image files removed=%d", removed)
	}
	rows, err := repository.CleanupExpiredImageGenerationLogs(before.UTC().Format(time.RFC3339Nano))
	if err != nil {
		log.Printf("cleanup expired image generation logs failed err=%v", err)
	} else if rows > 0 {
		log.Printf("cleanup expired image generation logs rows=%d", rows)
	}
}
