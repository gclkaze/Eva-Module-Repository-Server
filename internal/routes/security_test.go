package routes_test

import (
	"bytes"
	"encoding/json"
	"net/http"
	"net/http/httptest"
	"strings"
	"testing"
	"time"

	"github.com/gclkaze/evamodulerepositoryserver/internal/handlers"
	"github.com/gclkaze/evamodulerepositoryserver/internal/middleware"
	"github.com/gclkaze/evamodulerepositoryserver/internal/models"
	"github.com/gclkaze/evamodulerepositoryserver/internal/repositories"
	"github.com/gclkaze/evamodulerepositoryserver/internal/routes"
	"github.com/gclkaze/evamodulerepositoryserver/internal/services"
	"github.com/gin-gonic/gin"
	"github.com/golang-jwt/jwt/v5"
	"github.com/magiconair/properties"
	"golang.org/x/crypto/bcrypt"
	"gorm.io/gorm"
)

// in-memory stand-ins for the repositories; the handlers, services and middleware are the real ones
type fakeAccounts struct {
	repositories.UserAccountRepository
	byEmail map[string]*models.UserAccount
	byID    map[uint]*models.UserAccount
}

func (f *fakeAccounts) FindByEmail(email string) (*models.UserAccount, error) {
	return f.byEmail[email], nil
}
func (f *fakeAccounts) FindByID(id uint) (*models.UserAccount, error) { return f.byID[id], nil }
func (f *fakeAccounts) GetByID(id uint) (*models.UserAccount, error)  { return f.byID[id], nil }
func (f *fakeAccounts) GetFirstWithRole(r *models.UserRole) (*models.UserAccount, error) {
	for _, a := range f.byID {
		if a.RoleID == r.ID {
			return a, nil
		}
	}
	return nil, nil
}
func (f *fakeAccounts) Create(a *models.UserAccount) error {
	a.ID = uint(len(f.byID) + 1)
	f.byID[a.ID] = a
	f.byEmail[a.Email] = a
	return nil
}

type fakeDevelopers struct {
	repositories.DeveloperRepository
	handles map[string]bool
	created []*models.Developer
}

func (f *fakeDevelopers) FindByHandle(h string) (*models.Developer, error) {
	if f.handles[h] {
		return &models.Developer{Handle: h}, nil
	}
	return nil, nil
}
func (f *fakeDevelopers) Create(d *models.Developer) error {
	f.created = append(f.created, d)
	d.ID = uint(len(f.handles) + 1)
	f.handles[d.Handle] = true
	return nil
}

type fakeRoles struct {
	repositories.UserRoleRepository
	roles map[string]*models.UserRole
}

func (f *fakeRoles) FindByValue(name string) (*models.UserRole, error) { return f.roles[name], nil }
func (f *fakeRoles) FindByID(id uint) (*models.UserRole, error) {
	for _, r := range f.roles {
		if r.ID == id {
			return r, nil
		}
	}
	return nil, nil
}
func (f *fakeRoles) Update(*models.UserRole) error { return nil }
func (f *fakeRoles) Initialize() error             { return nil }

type fakePermissions struct {
	repositories.UserPermissionRepository
}

func (f *fakePermissions) FindByValue(v string) (*models.UserPermission, error) {
	return &models.UserPermission{Value: v}, nil
}
func (f *fakePermissions) Initialize() error { return nil }

const testSecret = "unit-test-signing-key"
const userEmail = "someone@example.com"
const userPassword = "a-test-password"

type env struct {
	r          *gin.Engine
	accounts   *fakeAccounts
	developers *fakeDevelopers
}

// newEnv wires the real auth routes plus one protected route the way router.go does
func newEnv(t *testing.T, props map[string]string) *env {
	t.Setenv("MODREPO_ADMIN_EMAIL", "")
	t.Setenv("MODREPO_ADMIN_PASSWORD", "")
	return startEnv(t, props, newAccounts())
}

func newAccounts() *fakeAccounts {
	return &fakeAccounts{byEmail: map[string]*models.UserAccount{}, byID: map[uint]*models.UserAccount{}}
}

// startEnv runs the startup (user service Initialize) on the given account store
func startEnv(t *testing.T, props map[string]string, accounts *fakeAccounts) *env {
	gin.SetMode(gin.TestMode)
	p := properties.LoadMap(props)

	role := &models.UserRole{Model: gorm.Model{ID: 1}, Name: models.User.String()}
	roles := &fakeRoles{roles: map[string]*models.UserRole{
		models.User.String():       role,
		models.Maintainer.String(): {Model: gorm.Model{ID: 2}, Name: models.Maintainer.String()},
		models.Admin.String():      {Model: gorm.Model{ID: 3}, Name: models.Admin.String()},
	}}
	developers := &fakeDevelopers{handles: map[string]bool{}}
	userService := services.NewUserService(developers, accounts, &fakePermissions{}, roles, p)
	role.Permissions = userService.GetRolePermissions(models.User)
	if err := userService.Initialize(); err != nil {
		t.Fatalf("user service: %v", err)
	}

	authService := services.NewAuthService(accounts, &fakeDevelopers{handles: map[string]bool{}}, userService, p, testSecret)
	authHandler := handlers.NewAuthHandler(authService, userService)
	mw := middleware.NewAuthMiddleware(userService)

	r := gin.New()
	api := r.Group(routes.APIGroup)
	auth := api.Group(routes.AuthGroup)
	auth.POST(routes.LoginEndpoint, authHandler.Login)
	auth.POST(routes.RefreshEndpoint, authHandler.Refresh)
	auth.POST(routes.RegisterEndpoint, authHandler.Register)
	api.GET("/protected", mw.AuthMiddleware(authService.GetJWTSecret()),
		mw.PreAuthorize(mw.HasPermissions([]models.UserPermissionTypeDef{models.CreateMyModule})),
		func(c *gin.Context) { c.Status(http.StatusOK) })
	addAccountRoutes(api, authHandler, handlers.NewSuperviseHandler(userService), mw, authService.GetJWTSecret())
	return &env{r: r, accounts: accounts, developers: developers}
}

func (e *env) addUser(t *testing.T) {
	hash, err := bcrypt.GenerateFromPassword([]byte(userPassword), bcrypt.MinCost)
	if err != nil {
		t.Fatal(err)
	}
	if err := e.accounts.Create(&models.UserAccount{Email: userEmail, Password: string(hash), RoleID: 1, UserRole: models.UserRole{Name: models.User.String()}}); err != nil {
		t.Fatal(err)
	}
}

func (e *env) post(path string, body any) *httptest.ResponseRecorder {
	b, _ := json.Marshal(body)
	req, _ := http.NewRequest(http.MethodPost, path, bytes.NewBuffer(b))
	req.Header.Set("Content-Type", "application/json")
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	return w
}

func (e *env) login(t *testing.T, email string, password string) (*httptest.ResponseRecorder, models.LoginResponse) {
	w := e.post(routes.APIGroup+routes.AuthGroup+routes.LoginEndpoint, map[string]string{"email": email, "password": password})
	var rr models.RequestResult[models.LoginResponse]
	_ = json.Unmarshal(w.Body.Bytes(), &rr)
	return w, rr.Value
}

func (e *env) getProtected(token string) int {
	req, _ := http.NewRequest(http.MethodGet, routes.APIGroup+"/protected", nil)
	req.Header.Set("Authorization", "Bearer "+token)
	w := httptest.NewRecorder()
	e.r.ServeHTTP(w, req)
	return w.Code
}

func TestRefreshTokenIsNotAnAccessToken(t *testing.T) {
	e := newEnv(t, map[string]string{})
	e.addUser(t)
	w, tokens := e.login(t, userEmail, userPassword)
	if w.Code != http.StatusOK {
		t.Fatalf("login: want 200, got %d", w.Code)
	}
	if got := e.getProtected(tokens.AccessToken); got != http.StatusOK {
		t.Fatalf("access token on a protected route: want 200, got %d", got)
	}
	if got := e.getProtected(tokens.RefreshToken); got != http.StatusUnauthorized {
		t.Errorf("refresh token on a protected route: want 401, got %d", got)
	}
}

func TestOnlyHS256TokensAreAccepted(t *testing.T) {
	e := newEnv(t, map[string]string{})
	e.addUser(t)
	claims := jwt.MapClaims{"sub": 1, "exp": time.Now().Add(time.Hour).Unix()}
	for _, tc := range []struct {
		method jwt.SigningMethod
		want   int
	}{
		{jwt.SigningMethodHS256, http.StatusOK},
		{jwt.SigningMethodHS512, http.StatusUnauthorized},
	} {
		signed, err := jwt.NewWithClaims(tc.method, claims).SignedString([]byte(testSecret))
		if err != nil {
			t.Fatal(err)
		}
		if got := e.getProtected(signed); got != tc.want {
			t.Errorf("%s token on a protected route: want %d, got %d", tc.method.Alg(), tc.want, got)
		}
	}
}

func TestRegistrationIsClosed(t *testing.T) {
	e := newEnv(t, map[string]string{})
	body := models.LoginRequest{Email: "new.person@example.com", Password: "a-test-password", Handle: "newperson", FirstName: "New", LastName: "Person"}
	w := e.post(routes.APIGroup+routes.AuthGroup+routes.RegisterEndpoint, body)
	if w.Code != http.StatusForbidden {
		t.Errorf("POST register: want 403 (closed), got %d", w.Code)
	}
	if e.accounts.byEmail[body.Email] != nil {
		t.Errorf("POST register created an account")
	}
}

func TestNoDefaultUsersWithoutDefaultPassword(t *testing.T) {
	// newEnv runs the user service's startup Initialize, which seeds the default users
	e := newEnv(t, map[string]string{})
	for _, email := range []string{"gclkaze@gmail.com", "michail.dorgiakis@gmail.com"} {
		if e.accounts.byEmail[email] != nil {
			t.Errorf("startup seeded the default user %s: want none", email)
		}
	}
	if len(e.accounts.byID) != 0 {
		t.Errorf("startup without admin variables: want no account, got %d", len(e.accounts.byID))
	}
}

const adminEmail = "first.admin@example.com"
const adminPassword = "a-first-admin-password"

func TestFirstAdminIsCreatedFromEnv(t *testing.T) {
	t.Setenv("MODREPO_ADMIN_EMAIL", adminEmail)
	t.Setenv("MODREPO_ADMIN_PASSWORD", adminPassword)
	e := startEnv(t, map[string]string{}, newAccounts())
	if e.accounts.byEmail[adminEmail] == nil {
		t.Fatalf("after startup with the admin variables set: want the admin account in the store, got none")
	}
	if e.accounts.byEmail[adminEmail].UserRole.Name != models.Admin.String() {
		t.Errorf("first admin role: want %s, got %s", models.Admin.String(), e.accounts.byEmail[adminEmail].UserRole.Name)
	}
	if w, tokens := e.login(t, adminEmail, adminPassword); w.Code != http.StatusOK || tokens.AccessToken == "" {
		t.Errorf("login as the first admin: want 200 with a token, got %d", w.Code)
	}
}

func TestPlaceholderAdminPasswordStopsStartOutsideDev(t *testing.T) {
	const placeholder = "REPLACE_WITH_AN_ADMIN_PASSWORD"
	for _, appEnv := range []string{"", "staging", "dev"} {
		t.Setenv("APP_ENV", appEnv)
		t.Setenv("MODREPO_ADMIN_EMAIL", adminEmail)
		t.Setenv("MODREPO_ADMIN_PASSWORD", placeholder)
		accounts := newAccounts()
		roles := &fakeRoles{roles: map[string]*models.UserRole{
			models.User.String():       {Model: gorm.Model{ID: 1}, Name: models.User.String()},
			models.Maintainer.String(): {Model: gorm.Model{ID: 2}, Name: models.Maintainer.String()},
			models.Admin.String():      {Model: gorm.Model{ID: 3}, Name: models.Admin.String()},
		}}
		userService := services.NewUserService(&fakeDevelopers{handles: map[string]bool{}}, accounts, &fakePermissions{}, roles, properties.LoadMap(map[string]string{}))

		err := userService.Initialize()
		if appEnv == "dev" {
			if err != nil {
				t.Errorf("APP_ENV=dev: want the start to go on, got: %v", err)
			}
			continue
		}
		if err == nil || !strings.Contains(err.Error(), "MODREPO_ADMIN_PASSWORD") || strings.Contains(err.Error(), placeholder) {
			t.Errorf("APP_ENV=%q: want an error naming MODREPO_ADMIN_PASSWORD only, got: %v", appEnv, err)
		}
		if len(accounts.byID) != 0 {
			t.Errorf("APP_ENV=%q: want no account, got %d", appEnv, len(accounts.byID))
		}
	}
}

func TestAdminVariablesAreIgnoredWhenAnAdminExists(t *testing.T) {
	t.Setenv("MODREPO_ADMIN_EMAIL", adminEmail)
	t.Setenv("MODREPO_ADMIN_PASSWORD", adminPassword)
	accounts := newAccounts()
	startEnv(t, map[string]string{}, accounts)

	t.Setenv("MODREPO_ADMIN_EMAIL", "second.admin@example.com")
	startEnv(t, map[string]string{}, accounts)
	if accounts.byEmail["second.admin@example.com"] != nil {
		t.Errorf("startup with an admin present: want the variables ignored, got a second admin")
	}
	if len(accounts.byID) != 1 {
		t.Errorf("accounts after two startups: want 1, got %d", len(accounts.byID))
	}
}
