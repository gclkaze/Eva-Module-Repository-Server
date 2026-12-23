package repositories

import (
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"gorm.io/gorm"
)

// ReleaseLayoutRef is a stored release with what its folder name is made of.
type ReleaseLayoutRef struct {
	ModuleID uint
	Version  string
	OwnerID  uint
	Repr     string
}

type ReleaseLayoutRepository interface {
	// ListReleases answers every release of every module that is not deleted
	ListReleases() ([]ReleaseLayoutRef, error)
	MoveRecorded(moduleID uint, version string) (bool, error)
	RecordMove(move *models.ReleaseLayoutMove) error
}

type releaseLayoutRepository struct {
	db *gorm.DB
}

func NewReleaseLayoutRepository(db *gorm.DB) ReleaseLayoutRepository {
	return &releaseLayoutRepository{db: db}
}

func (r releaseLayoutRepository) ListReleases() ([]ReleaseLayoutRef, error) {
	var refs []ReleaseLayoutRef
	err := r.db.Raw("SELECT module_releases.module_id AS module_id, module_releases.version AS version, modules.owner_id AS owner_id, modules.repr AS repr FROM module_releases JOIN modules ON modules.id = module_releases.module_id WHERE module_releases.deleted_at IS NULL AND modules.deleted_at IS NULL ORDER BY module_releases.id").Scan(&refs).Error
	return refs, err
}

func (r releaseLayoutRepository) MoveRecorded(moduleID uint, version string) (bool, error) {
	var n int64
	err := r.db.Model(&models.ReleaseLayoutMove{}).Where("module_id = ? AND version = ?", moduleID, version).Count(&n).Error
	return n > 0, err
}

func (r releaseLayoutRepository) RecordMove(move *models.ReleaseLayoutMove) error {
	return r.db.Create(move).Error
}
