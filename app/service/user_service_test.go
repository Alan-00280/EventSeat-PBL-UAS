package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/service"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/middleware"
	"github.com/gofiber/fiber/v2"
)

var _ repository.UserRepository = (*fakeUserRepo)(nil)

type fakeUserRepo struct {
	repository.UserRepository
	mu         sync.Mutex
	users      map[int]model.User
	findCalls  int
	deleteIDs  []int
}

func newFakeUserRepo(seed ...model.User) *fakeUserRepo {
	m := make(map[int]model.User, len(seed))
	for _, u := range seed {
		m[u.ID] = u
	}
	return &fakeUserRepo{users: m}
}

func (f *fakeUserRepo) FindAll(_ context.Context, q model.ListQuery) ([]model.User, int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	all := make([]model.User, 0, len(f.users))
	for _, u := range f.users {
		if q.UserFilter != nil && q.UserFilter.Role != "" && u.Role != q.UserFilter.Role {
			continue
		}
		all = append(all, u)
	}
	return all, len(all), nil
}

func (f *fakeUserRepo) FindByID(_ context.Context, id int) (model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	f.findCalls++
	u, ok := f.users[id]
	if !ok {
		return model.User{}, repository.ErrNotFound
	}
	return u, nil
}

func (f *fakeUserRepo) Update(_ context.Context, u model.User) (model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.users[u.ID]; !ok {
		return model.User{}, repository.ErrNotFound
	}
	f.users[u.ID] = u
	return u, nil
}

func (f *fakeUserRepo) Delete(_ context.Context, id int) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.users[id]; !ok {
		return repository.ErrNotFound
	}
	delete(f.users, id)
	f.deleteIDs = append(f.deleteIDs, id)
	return nil
}

func (f *fakeUserRepo) UpdateRole(_ context.Context, id int, role string) (model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	u, ok := f.users[id]
	if !ok {
		return model.User{}, repository.ErrNotFound
	}
	u.Role = role
	f.users[id] = u
	return u, nil
}

func newTestErrorHandler() fiber.ErrorHandler {
	return func(c *fiber.Ctx, err error) error {
		var appErr *model.AppError
		if errors.As(err, &appErr) {
			return c.Status(appErr.StatusCode).JSON(model.ErrorResponse{
				Success: false,
				Code:    appErr.Code,
				Message: appErr.Message,
				Fields:  appErr.Fields,
			})
		}
		return c.Status(http.StatusInternalServerError).JSON(model.ErrorResponse{
			Success: false,
			Code:    "INTERNAL_ERROR",
			Message: err.Error(),
		})
	}
}

func newTestValidator(t *testing.T) *helper.AppValidator {
	t.Helper()
	common := helper.PasswordCommonSet{}
	return helper.NewValidator(&common)
}

func newTestPermissions() *helper.PermissionSet {
	return helper.NewPermissionSet(map[string][]string{
		helper.RoleAdmin: {
			helper.PermUserList,
			helper.PermUserReadAny,
			helper.PermUserUpdateAny,
			helper.PermUserDelete,
			helper.PermRoleAssign,
			helper.PermEventCreate,
			helper.PermEventUpdateAny,
			helper.PermEventDelete,
		},
		helper.RoleStaff: {
			helper.PermEventCreate,
			helper.PermEventUpdateAny,
		},
	})
}

func mustToken(t *testing.T, jwtMgr *helper.JWTManager, id int, role string) string {
	t.Helper()
	tok, err := jwtMgr.GenerateAccessToken(model.User{
		ID:       id,
		Username: "user_" + role,
		Role:     role,
	})
	if err != nil {
		t.Fatalf("gagal membuat token test: %v", err)
	}
	return tok
}

func doJSONRequest(t *testing.T, app *fiber.App, method, path, token, body string) *http.Response {
	t.Helper()
	req := httptest.NewRequest(method, path, strings.NewReader(body))
	if token != "" {
		req.Header.Set("Authorization", "Bearer "+token)
	}
	if body != "" {
		req.Header.Set("Content-Type", "application/json")
	}
	resp, err := app.Test(req, -1)
	if err != nil {
		t.Fatalf("app.Test(%s %s) gagal: %v", method, path, err)
	}
	return resp
}

func setupUserTestApp(t *testing.T, repo *fakeUserRepo) (*fiber.App, *helper.JWTManager) {
	t.Helper()
	jwtMgr := helper.NewJWTManager("test-secret-key-min-32-chars-long!", "eventseat-test", 15*time.Minute)
	perms := newTestPermissions()
	svc := service.NewUserService(repo, perms, newTestValidator(t))

	app := fiber.New(fiber.Config{ErrorHandler: newTestErrorHandler()})
	api := app.Group("/api/v1")
	users := api.Group("/users", middleware.RequireAuth(jwtMgr))
	users.Get("/", middleware.RequirePermission(perms, helper.PermUserList), svc.ListUsers)
	users.Get("/:id", svc.GetUserByID)
	users.Patch("/:id", middleware.RequireJSON, svc.PatchUser)
	users.Delete("/:id", middleware.RequirePermission(perms, helper.PermUserDelete), svc.DeleteUser)
	users.Patch("/:id/role", middleware.RequireJSON, middleware.RequirePermission(perms, helper.PermRoleAssign), svc.AssignRole)

	return app, jwtMgr
}

func TestUserServiceEndpoints(t *testing.T) {
	seed := []model.User{
		{ID: 1, Username: "admin1", Email: "admin1@test.local", Role: helper.RoleAdmin, IsActive: true},
		{ID: 2, Username: "budi", Email: "budi@test.local", Role: helper.RoleUser, IsActive: true},
		{ID: 3, Username: "siti", Email: "siti@test.local", Role: helper.RoleUser, IsActive: true},
	}

	t.Run("GET /users admin 200 vs user 403", func(t *testing.T) {
		repo := newFakeUserRepo(seed...)
		app, jwtMgr := setupUserTestApp(t, repo)

		respAdmin := doJSONRequest(t, app, http.MethodGet, "/api/v1/users", mustToken(t, jwtMgr, 1, helper.RoleAdmin), "")
		defer respAdmin.Body.Close()
		if respAdmin.StatusCode != http.StatusOK {
			t.Fatalf("status admin = %d, want 200", respAdmin.StatusCode)
		}

		respUser := doJSONRequest(t, app, http.MethodGet, "/api/v1/users", mustToken(t, jwtMgr, 2, helper.RoleUser), "")
		defer respUser.Body.Close()
		if respUser.StatusCode != http.StatusForbidden {
			t.Fatalf("status user = %d, want 403", respUser.StatusCode)
		}
	})

	t.Run("GET /users/:id ownership vs anti-timing attack", func(t *testing.T) {
		repo := newFakeUserRepo(seed...)
		app, jwtMgr := setupUserTestApp(t, repo)
		userToken := mustToken(t, jwtMgr, 2, helper.RoleUser)

		// Akses milik sendiri -> 200
		respSelf := doJSONRequest(t, app, http.MethodGet, "/api/v1/users/2", userToken, "")
		defer respSelf.Body.Close()
		if respSelf.StatusCode != http.StatusOK {
			t.Fatalf("status self = %d, want 200", respSelf.StatusCode)
		}

		// Akses user lain -> 403 TANPA memanggil FindByID
		callsBefore := repo.findCalls
		respOther := doJSONRequest(t, app, http.MethodGet, "/api/v1/users/999", userToken, "")
		defer respOther.Body.Close()
		if respOther.StatusCode != http.StatusForbidden {
			t.Fatalf("status other = %d, want 403", respOther.StatusCode)
		}
		if repo.findCalls != callsBefore {
			t.Fatalf("FindByID dipanggil sebelum cek ownership (timing attack leak)")
		}
	})

	t.Run("DELETE /users/:id menolak self-delete 403", func(t *testing.T) {
		repo := newFakeUserRepo(seed...)
		app, jwtMgr := setupUserTestApp(t, repo)
		adminToken := mustToken(t, jwtMgr, 1, helper.RoleAdmin)

		resp := doJSONRequest(t, app, http.MethodDelete, "/api/v1/users/1", adminToken, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusForbidden {
			t.Fatalf("status self-delete = %d, want 403", resp.StatusCode)
		}
	})

	t.Run("PATCH /users/:id/role menolak self-role-change 422", func(t *testing.T) {
		repo := newFakeUserRepo(seed...)
		app, jwtMgr := setupUserTestApp(t, repo)
		adminToken := mustToken(t, jwtMgr, 1, helper.RoleAdmin)

		resp := doJSONRequest(t, app, http.MethodPatch, "/api/v1/users/1/role", adminToken, `{"role":"user"}`)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("status self-role-change = %d, want 422", resp.StatusCode)
		}

		var body model.ErrorResponse
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("gagal decode error response: %v", err)
		}
		if body.Code != "SELF_ROLE_CHANGE_FORBIDDEN" {
			t.Fatalf("error code = %q, want SELF_ROLE_CHANGE_FORBIDDEN", body.Code)
		}
	})
}
