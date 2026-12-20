package routes_test

import (
	"github.com/gclkaze/evamodulerepositoryserver/internal/handlers"
	"github.com/gclkaze/evamodulerepositoryserver/internal/middleware"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"github.com/gin-gonic/gin"
)

func (f *fakeAccounts) SetPassword(id uint, hash string) error {
	f.byID[id].Password = hash
	f.byID[id].MustChangePassword = false
	return nil
}

// addAccountRoutes wires the two account routes the way router.go does
func addAccountRoutes(api *gin.RouterGroup, auth *handlers.AuthHandler, supervise *handlers.SuperviseHandler, mw *middleware.AuthMiddleWare, secret string) {
	api.POST(routes.AuthGroup+routes.ChangePasswordEndpoint, mw.AuthMiddlewareAllowPasswordChange(secret), auth.ChangePassword)
	api.POST(routes.SuperviseGroup+routes.SuperviseCreateDeveloperEndpoint, mw.AuthMiddleware(secret),
		mw.PreAuthorize(mw.HasPermissions([]models.UserPermissionTypeDef{models.BanUsers, models.UnbanUsers})),
		supervise.CreateDeveloper)
}
