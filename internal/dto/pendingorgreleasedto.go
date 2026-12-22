package dto

// PendingOrgReleaseDTO is one release waiting for the approval of its organization's owner or admin
type PendingOrgReleaseDTO struct {
	ReleaseID   uint   `json:"releaseId"`
	Module      string `json:"module"`
	Title       string `json:"title"`
	Version     string `json:"version"`
	Developer   string `json:"developer"`   // the handle of the developer who suggested it
	SubmittedAt string `json:"submittedAt"` // RFC 3339, UTC
}
