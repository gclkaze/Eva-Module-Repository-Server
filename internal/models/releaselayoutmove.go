package models

import (
	"time"

	"gorm.io/gorm"
)

// ReleaseLayoutMove records the move of one release folder from the old layout (<repo>/<version>)
// to the owner layout (owner-<owner id>/<repo>/<version>); a release has at most one.
type ReleaseLayoutMove struct {
	gorm.Model
	ModuleID uint      `gorm:"uniqueIndex:idx_release_layout_move,priority:1"`
	Version  string    `gorm:"type:varchar(100);uniqueIndex:idx_release_layout_move,priority:2"`
	FromPath string    `gorm:"type:varchar(500)"`
	ToPath   string    `gorm:"type:varchar(500)"`
	MovedAt  time.Time `gorm:"type:datetime"`
}
