package services

import (
	"errors"
	"fmt"

	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
)

// Organization roles as the Wizard sends them; the server keeps no member list, it trusts them
// on the internal port only.
const (
	OrgRoleOwner  = "owner"
	OrgRoleAdmin  = "admin"
	OrgRoleMember = "member"
)

// ErrOrgModuleNoSource is the answer where an organization-owned module meets code that needs the source folder
// or the creating developer of a developer-owned module.
var ErrOrgModuleNoSource = errors.New("this module is owned by an organization: it has no developer source folder")

// Caller is who asks. A login on the public port sets only UserID (a developer id); the internal port sets
// OrgID and OrgRole from the Wizard. The public port never sets OrgID, so it never matches an organization.
type Caller struct {
	UserID  uint
	OrgID   string
	OrgRole string
}

// CanManage is the one ownership check: the developer who owns the module, or a member of the owning organization.
func (c Caller) CanManage(mod *models.Module) bool {
	if mod.Owner.IsOrganization() {
		return c.OrgID != "" && c.OrgID == mod.Owner.OrgRef
	}
	return mod.Owner.Type.Label == models.Dev.String() && c.UserID != 0 && mod.Owner.EntityID == c.UserID
}

// IsAdminOf tells whether the caller is an owner or admin of the organization that owns the module.
func (c Caller) IsAdminOf(mod *models.Module) bool {
	return mod.Owner.IsOrganization() && c.CanManage(mod) && (c.OrgRole == OrgRoleOwner || c.OrgRole == OrgRoleAdmin)
}

// ErrNotOwner is wrapped by the refusal of a caller who is neither the owning developer nor a member of the owning organization
var ErrNotOwner = errors.New("the caller is not an owner or a member of the owner of the module")

func (c Caller) refusal(mod *models.Module) error {
	return fmt.Errorf("module %d, user %d: %w", mod.ID, c.UserID, ErrNotOwner)
}

// scopedModule is a module as a read route may see it. org is the channel of the call: "" is General (the public port,
// or the internal port without an organization): no organization-owned module. An organization id is the Org channel
// (internal port only): that organization's modules and nothing else. Out of scope answers nil, like an unknown id.
// Name lookups and searches are scoped inside the SQL query (repositories.ownerScope); this is the same rule for a module
// already loaded by id.
func scopedModule(mod *models.Module, err error, org string) (*models.Module, error) {
	if err != nil || mod == nil {
		return nil, err
	}
	if org == "" && mod.Owner.IsOrganization() || org != "" && !(mod.Owner.IsOrganization() && mod.Owner.OrgRef == org) {
		return nil, nil
	}
	return mod, nil
}

// developerOwnerOf is FindDeveloperModuleOwner for the code that needs the developer's source folder:
// an organization-owned module has none, and answers ErrOrgModuleNoSource instead of a nil owner.
func (s ModuleOwnershipService) developerOwnerOf(mod *models.Module) (*models.DeveloperModuleOwner, error) {
	dmo, err := s.FindDeveloperModuleOwner(&mod.Owner)
	if err != nil {
		return nil, err
	}
	if dmo == nil {
		if mod.Owner.IsOrganization() {
			return nil, ErrOrgModuleNoSource
		}
		return nil, fmt.Errorf("module %d has no developer owner", mod.ID)
	}
	return dmo, nil
}
