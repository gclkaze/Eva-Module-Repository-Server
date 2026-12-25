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

// ErrNoOrgLink is the answer to "for my organization" from a developer whose account is not linked to an organization.
var ErrNoOrgLink = errors.New("this developer account is not linked to an organization: ask an organization admin to link it before publishing for the organization")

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
	return mod.Owner.IsOrganization() && c.CanManage(mod) && c.IsOrgAdmin()
}

// IsOrgAdmin tells whether the caller is an owner or admin of the organization the Wizard sent
func (c Caller) IsOrgAdmin() bool {
	return c.OrgID != "" && (c.OrgRole == OrgRoleOwner || c.OrgRole == OrgRoleAdmin)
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
// a developer-owned module's owner link, or an error instead of a nil owner.
func (s ModuleOwnershipService) developerOwnerOf(mod *models.Module) (*models.DeveloperModuleOwner, error) {
	dmo, err := s.FindDeveloperModuleOwner(&mod.Owner)
	if err != nil {
		return nil, err
	}
	if dmo == nil {
		return nil, fmt.Errorf("module %d has no developer owner", mod.ID)
	}
	return dmo, nil
}

// linkedTo returns the caller with the organization of the developer's own record when the module is an organization's
// and the call names none (the public port): the link comes from the account, never from the request.
func (s *ModuleService) linkedTo(caller Caller, mod *models.Module) (Caller, error) {
	if caller.OrgID == "" && caller.UserID != 0 && mod.Owner.IsOrganization() {
		dev, err := s.developerService.FindByAccountID(caller.UserID)
		if err != nil {
			return caller, err
		}
		if dev != nil {
			caller.OrgID = dev.OrgID
		}
	}
	return caller, nil
}

// orgFolder is the folder of the organizations' source folders under the module folder: <orgFolder>/<org id>/<module id>
const orgFolder = "orgs"

func (s ModuleService) orgSourcePath(mod *models.Module) string {
	return fmt.Sprintf("%s/%s/%s/%d", s.moduleFolder, orgFolder, mod.Owner.OrgRef, mod.ID)
}

// sourcePath is the working folder of a module: the developer's (dev folder/<developer id>/<module id>) or,
// for an organization's module, the organization's.
func (s ModuleService) sourcePath(mod *models.Module) (string, error) {
	if mod.Owner.IsOrganization() {
		return s.orgSourcePath(mod), nil
	}
	dmo, err := s.ownershipService.developerOwnerOf(mod)
	if err != nil {
		return "", err
	}
	return s.GetModulePath(dmo, mod), nil
}
