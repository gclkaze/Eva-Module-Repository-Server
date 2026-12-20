package dto

import "time"

// LatestVersionDTO is the highest accepted version of a module, as answered by GET /api/modules/latest.
type LatestVersionDTO struct {
	Name       string     `json:"name"`
	Version    string     `json:"version"`
	ReleaseID  uint       `json:"releaseId"`
	ReleasedAt *time.Time `json:"releasedAt"`
}
