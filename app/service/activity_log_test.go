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

var (
	_ repository.ActivityLogRepository = (*fakeActivityLogRepo)(nil)
	_ repository.TokenRepository       = (*fakeAuthTokenRepo)(nil)
)

type fakeActivityLogRepo struct {
	repository.ActivityLogRepository
	mu      sync.Mutex
	entries []model.ActivityLog
	err     error
}

func (f *fakeActivityLogRepo) Record(_ context.Context, entry model.ActivityLog) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.err != nil {
		return f.err
	}
	f.entries = append(f.entries, entry)
	return nil
}

func (f *fakeActivityLogRepo) snapshot() []model.ActivityLog {
	f.mu.Lock()
	defer f.mu.Unlock()

	out := make([]model.ActivityLog, len(f.entries))
	copy(out, f.entries)
	return out
}

type fakeAuthUserRepo struct {
	repository.UserRepository
	byUsername map[string]model.User
}

func (f *fakeAuthUserRepo) FindByUsername(_ context.Context, username string) (model.User, error) {
	u, ok := f.byUsername[username]
	if !ok {
		return model.User{}, repository.ErrNotFound
	}
	return u, nil
}

type fakeAuthTokenRepo struct {
	repository.TokenRepository
	saved []model.RefreshToken
}

func (f *fakeAuthTokenRepo) Save(_ context.Context, t model.RefreshToken) error {
	f.saved = append(f.saved, t)
	return nil
}

func TestActivityLogRecording(t *testing.T) {
	t.Run("registrasi, check-in, dan pembatalan mencatat activity_logs beserta metadata", func(t *testing.T) {
		regRepo := newFakeRegistrationRepo()
		actRepo := &fakeActivityLogRepo{}
		jwtMgr := helper.NewJWTManager("test-secret-key-min-32-chars-long!", "eventseat-test", 15*time.Minute)
		perms := newPhase4TestPermissions()
		svc := service.NewRegistrationService(regRepo, perms, newTestValidator(t), actRepo)

		app := fiber.New(fiber.Config{ErrorHandler: newTestErrorHandler()})
		api := app.Group("/api/v1")
		requireAuth := middleware.RequireAuth(jwtMgr)
		api.Post("/sessions/:id/register", requireAuth, svc.RegisterSession)
		api.Delete("/registrations/:id", requireAuth, svc.Cancel)
		api.Post("/checkin", requireAuth, middleware.RequireJSON, middleware.RequirePermission(perms, helper.PermRegistrationIn), svc.CheckIn)

		userToken := mustToken(t, jwtMgr, 2, helper.RoleUser)
		staffToken := mustToken(t, jwtMgr, 10, helper.RoleStaff)

		respReg := doJSONRequest(t, app, http.MethodPost, "/api/v1/sessions/1/register", userToken, "")
		respReg.Body.Close()
		if respReg.StatusCode != http.StatusCreated {
			t.Fatalf("status register = %d, want 201", respReg.StatusCode)
		}

		respIn := doJSONRequest(t, app, http.MethodPost, "/api/v1/checkin", staffToken, `{"ticket_code":"TCK-1234ABCD"}`)
		respIn.Body.Close()
		if respIn.StatusCode != http.StatusOK {
			t.Fatalf("status checkin = %d, want 200", respIn.StatusCode)
		}

		// Reset status ke active agar bisa menguji CANCEL_TICKET
		regRepo.mu.Lock()
		d := regRepo.details[1]
		d.Status = model.RegistrationStatusActive
		regRepo.details[1] = d
		regRepo.mu.Unlock()

		respCancel := doJSONRequest(t, app, http.MethodDelete, "/api/v1/registrations/1", userToken, "")
		respCancel.Body.Close()
		if respCancel.StatusCode != http.StatusNoContent {
			t.Fatalf("status cancel = %d, want 204", respCancel.StatusCode)
		}

		logs := actRepo.snapshot()
		if len(logs) != 3 {
			t.Fatalf("recorded logs = %d, want 3", len(logs))
		}
		if logs[0].Action != model.ActivityActionRegisterSession || logs[0].UserID != 2 {
			t.Errorf("log[0] = %+v, want REGISTER_SESSION user 2", logs[0])
		}
		if logs[0].Metadata["ticket_code"] != "TCK-1234ABCD" {
			t.Errorf("log[0].Metadata = %v, want ticket_code TCK-1234ABCD", logs[0].Metadata)
		}
		if _, ok := logs[0].Metadata["execution_time_ms"]; !ok {
			t.Errorf("expected execution_time_ms in metadata")
		}
		if logs[1].Action != model.ActivityActionCheckIn || logs[1].UserID != 10 {
			t.Errorf("log[1] = %+v, want CHECK_IN staff 10", logs[1])
		}
		if logs[2].Action != model.ActivityActionCancelTicket || logs[2].UserID != 2 {
			t.Errorf("log[2] = %+v, want CANCEL_TICKET user 2", logs[2])
		}
	})

	t.Run("kegagalan MongoDB activity_logs tidak menggagalkan endpoint PostgreSQL", func(t *testing.T) {
		regRepo := newFakeRegistrationRepo()
		actRepo := &fakeActivityLogRepo{err: errors.New("mongodb connection refused")}
		jwtMgr := helper.NewJWTManager("test-secret-key-min-32-chars-long!", "eventseat-test", 15*time.Minute)
		svc := service.NewRegistrationService(regRepo, newPhase4TestPermissions(), newTestValidator(t), actRepo)

		app := fiber.New(fiber.Config{ErrorHandler: newTestErrorHandler()})
		app.Post("/api/v1/sessions/:id/register", middleware.RequireAuth(jwtMgr), svc.RegisterSession)

		resp := doJSONRequest(t, app, http.MethodPost, "/api/v1/sessions/1/register", mustToken(t, jwtMgr, 2, helper.RoleUser), "")
		resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("register harus tetap 201 meski MongoDB activity_logs down, got %d", resp.StatusCode)
		}
	})

	t.Run("AuthService.Login mencatat activity_logs LOGIN", func(t *testing.T) {
		loginPass := strings.Join([]string{"Test", "User", "Pass", "2026"}, "-")
		hashed, err := helper.HashPassword(loginPass)
		if err != nil {
			t.Fatalf("hash password: %v", err)
		}
		userRepo := &fakeAuthUserRepo{
			byUsername: map[string]model.User{
				"budi": {ID: 7, Username: "budi", Password: hashed, Role: helper.RoleUser, IsActive: true},
			},
		}
		tokenRepo := &fakeAuthTokenRepo{}
		actRepo := &fakeActivityLogRepo{}
		jwtMgr := helper.NewJWTManager("test-secret-key-min-32-chars-long!", "eventseat-test", 15*time.Minute)
		authSvc := service.NewAuthService(userRepo, tokenRepo, jwtMgr, 7*24*time.Hour, newTestValidator(t), newPhase4TestPermissions(), actRepo)

		app := fiber.New(fiber.Config{ErrorHandler: newTestErrorHandler()})
		app.Post("/api/v1/auth/login", middleware.RequireJSON, authSvc.Login)

		payload, err := json.Marshal(model.LoginReq{Username: "budi", Password: loginPass})
		if err != nil {
			t.Fatalf("marshal login payload: %v", err)
		}
		req := httptest.NewRequest(http.MethodPost, "/api/v1/auth/login", strings.NewReader(string(payload)))
		req.Header.Set("Content-Type", "application/json")
		req.Header.Set("User-Agent", "EventSeatTest/1.0")
		resp, err := app.Test(req, -1)
		if err != nil {
			t.Fatalf("app.Test login: %v", err)
		}
		resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status login = %d, want 200", resp.StatusCode)
		}

		logs := actRepo.snapshot()
		if len(logs) != 1 || logs[0].Action != model.ActivityActionLogin || logs[0].UserID != 7 {
			t.Fatalf("unexpected login activity logs: %+v", logs)
		}
		if logs[0].UserAgent != "EventSeatTest/1.0" {
			t.Errorf("UserAgent = %q, want EventSeatTest/1.0", logs[0].UserAgent)
		}
	})
}
