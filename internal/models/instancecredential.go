package models

// InstanceCredential is a dedicated instance's own secret as this server knows it: its SHA-256 only, and the one
// organization it is accepted for. licence-server registers it and removes it (INSTANCE-MODREPO-SECRET).
type InstanceCredential struct {
	InstanceID string `gorm:"primaryKey;size:64"`
	OrgID      string `gorm:"size:64;not null;index"`
	SecretHash string `gorm:"size:64;not null;uniqueIndex"` // hex
}
