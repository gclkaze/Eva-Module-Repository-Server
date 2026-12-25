package repositories

import (
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"gorm.io/gorm"
)

// InstanceCredentialRepository keeps the dedicated instances' secret hashes.
type InstanceCredentialRepository interface {
	// Put registers the instance's hash, replacing the one it had.
	Put(c models.InstanceCredential) error
	// Delete removes the instance's hash; an absent one is fine.
	Delete(instanceID string) error
	DeleteByOrg(orgID string) error
	// OrgBySecretHash is the organization the hash is registered for, "" when it is not registered.
	OrgBySecretHash(hash string) (string, error)
}

type instanceCredentialRepository struct{ db *gorm.DB }

func NewInstanceCredentialRepository(db *gorm.DB) InstanceCredentialRepository {
	return instanceCredentialRepository{db: db}
}

func (r instanceCredentialRepository) Put(c models.InstanceCredential) error {
	return r.db.Save(&c).Error
}

func (r instanceCredentialRepository) Delete(instanceID string) error {
	return r.db.Where("instance_id = ?", instanceID).Delete(&models.InstanceCredential{}).Error
}

func (r instanceCredentialRepository) DeleteByOrg(orgID string) error {
	return r.db.Where("org_id = ?", orgID).Delete(&models.InstanceCredential{}).Error
}

func (r instanceCredentialRepository) OrgBySecretHash(hash string) (string, error) {
	var found []models.InstanceCredential
	if err := r.db.Where("secret_hash = ?", hash).Limit(1).Find(&found).Error; err != nil || len(found) == 0 {
		return "", err
	}
	return found[0].OrgID, nil
}
