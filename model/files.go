package model

import (
	"time"

	"github.com/google/uuid"
)

// File 文件 / 目录记录。ChannelID 标识所属频道，每个频道的文件目录相互独立，
// 根目录节点通过 (channel_id, parent_id IS NULL) 区分。
// 移入回收站的文件通过 TrashedAt 标记，此时对列目录、下载、预览、访客与 WebDAV 等常规读取路径不可见。
type File struct {
	BaseModel
	ID        uuid.UUID   `json:"id" gorm:"primaryKey;type:uuid;comment:文件UUID"`
	Name      string      `json:"name" gorm:"not null;comment:文件名"`
	ParentID  *uuid.UUID  `json:"parent_id" gorm:"type:uuid;index;comment:父级ID"`
	ChannelID int64       `json:"channel_id" gorm:"not null;default:0;index;comment:所属频道ID"`
	IsDir     bool        `json:"is_dir" gorm:"not null;default:false;comment:是否是文件夹"`
	Size      int64       `json:"size" gorm:"not null;default:0;comment:文件大小"`
	MimeType  string      `json:"mime_type" gorm:"comment:文件类型"`
	// TrashedAt 移入回收站的时间，NULL 表示未删除
	TrashedAt *time.Time `json:"trashed_at,omitempty" gorm:"index;comment:移入回收站时间"`
	// TrashGroupID 回收站分组ID：指向同批移入回收站的顶层条目自身ID，用于整组恢复与彻底删除
	TrashGroupID *uuid.UUID `json:"trash_group_id,omitempty" gorm:"type:uuid;index;comment:回收站分组ID"`
	Parent       *File      `json:"parent,omitempty" gorm:"foreignKey:ParentID;references:ID;constraint:OnDelete:CASCADE;comment:父级文件"`
	Chunks       []FileChunk `json:"chunks,omitempty" gorm:"foreignKey:FileID;references:ID;comment:文件分片"`
}

func (File) TableName() string {
	return "files"
}
