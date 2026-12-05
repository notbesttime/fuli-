package model

// ModelGroupUsage 记录分组级共享用量，例如福利生图的 100 次全平台次数。
type ModelGroupUsage struct {
	GroupID   string `json:"groupId" gorm:"primaryKey;size:64"`
	Used      int64  `json:"used" gorm:"not null;default:0"`
	UpdatedAt string `json:"updatedAt" gorm:"size:64"`
}
