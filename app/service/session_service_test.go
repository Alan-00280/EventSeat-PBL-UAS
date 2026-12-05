package service_test

import (
	"context"
	"encoding/json"
	"fmt"
	"net/http"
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

var _ repository.SessionRepository = (*fakeSessionRepo)(nil)

type fakeSessionRepo struct {
	repository.SessionRepository
	mu              sync.Mutex
	sessions        map[int]model.Session
	nextID          int
	hasRegistration map[int]bool
}

func newFakeSessionRepo(seed ...model.Session) *fakeSessionRepo {
	m := make(map[int]model.Session, len(seed))
	maxID := 0
	for _, s := range seed {
		m[s.ID] = s
		if s.ID > maxID {
			maxID = s.ID
		}
	}
	return &fakeSessionRepo{
		sessions:        m,
		nextID:          maxID + 1,
		hasRegistration: make(map[int]bool),
	}
}

func (f *fakeSessionRepo) FindByID(_ context.Context, id int) (model.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	s, ok := f.sessions[id]
	if !ok {
		return model.Session{}, repository.ErrNotFound
	}
	return s, nil
}

func (f *fakeSessionRepo) FindByEventID(_ context.Context, eventID int) ([]model.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	res := []model.Session{}
	for _, s := range f.sessions {
		if s.EventID == eventID {
			res = append(res, s)
		}
	}
	return res, nil
}

func (f *fakeSessionRepo) FindRangesByEventID(_ context.Context, eventID int) ([]model.SessionRange, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	res := []model.SessionRange{}
	for _, s := range f.sessions {
		if s.EventID == eventID {
			res = append(res, model.SessionRange{
				ID:        s.ID,
				StartTime: s.StartTime,
				EndTime:   s.EndTime,
			})
		}
	}
	return res, nil
}

func (f *fakeSessionRepo) CountByEventID(_ context.Context, eventID int) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	count := 0
	for _, s := range f.sessions {
		if s.EventID == eventID {
			count++
		}
	}
	return count, nil
}

func (f *fakeSessionRepo) Create(_ context.Context, s model.Session) (model.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	s.ID = f.nextID
	f.nextID++
	s.Version = 1
	f.sessions[s.ID] = s
	return s, nil
}

func (f *fakeSessionRepo) UpdateWithVersion(_ context.Context, s model.Session, expectedVersion int) (model.Session, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	current, ok := f.sessions[s.ID]
	if !ok {
		return model.Session{}, repository.ErrNotFound
	}
	if current.Version != expectedVersion {
		return model.Session{}, repository.ErrVersionConflict
	}
	s.Version = current.Version + 1
	f.sessions[s.ID] = s
	return s, nil
}

func (f *fakeSessionRepo) Delete(_ context.Context, id int) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.sessions[id]; !ok {
		return repository.ErrNotFound
	}
	if f.hasRegistration[id] {
		return repository.ErrSessionHasTickets
	}
	delete(f.sessions, id)
	return nil
}

func (f *fakeSessionRepo) HasRegistrations(_ context.Context, sessionID int) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.hasRegistration[sessionID], nil
}

func setupSessionTestApp(t *testing.T, sessionRepo *fakeSessionRepo, eventRepo *fakeEventRepo) (*fiber.App, *helper.JWTManager) {
	t.Helper()
	jwtMgr := helper.NewJWTManager("test-secret-key-min-32-chars-long!", "eventseat-test", 15*time.Minute)
	perms := newTestPermissions()
	svc := service.NewSessionService(sessionRepo, eventRepo, newTestValidator(t))

	app := fiber.New(fiber.Config{ErrorHandler: newTestErrorHandler()})
	api := app.Group("/api/v1")
	requireAuth := middleware.RequireAuth(jwtMgr)

	api.Post("/events/:id/sessions", requireAuth, middleware.RequireJSON, middleware.RequirePermission(perms, helper.PermEventCreate), svc.CreateSession)
	api.Patch("/sessions/:id", requireAuth, middleware.RequireJSON, middleware.RequirePermission(perms, helper.PermEventUpdateAny), svc.PatchSession)
	api.Delete("/sessions/:id", requireAuth, middleware.RequirePermission(perms, helper.PermEventDelete), svc.DeleteSession)

	return app, jwtMgr
}

func TestSessionServiceEndpoints(t *testing.T) {
	day := time.Date(2026, 12, 10, 9, 0, 0, 0, time.UTC)

	t.Run("POST /events/:id/sessions menolak jika sudah 3 sesi (BR-02)", func(t *testing.T) {
		eventRepo := newFakeEventRepo(model.Event{ID: 1, Status: model.EventStatusOpen})
		sessionRepo := newFakeSessionRepo(
			model.Session{ID: 1, EventID: 1, StartTime: day, EndTime: day.Add(1 * time.Hour), TotalCapacity: 10, AvailableCapacity: 10, Version: 1},
			model.Session{ID: 2, EventID: 1, StartTime: day.Add(2 * time.Hour), EndTime: day.Add(3 * time.Hour), TotalCapacity: 10, AvailableCapacity: 10, Version: 1},
			model.Session{ID: 3, EventID: 1, StartTime: day.Add(4 * time.Hour), EndTime: day.Add(5 * time.Hour), TotalCapacity: 10, AvailableCapacity: 10, Version: 1},
		)
		app, jwtMgr := setupSessionTestApp(t, sessionRepo, eventRepo)
		staffToken := mustToken(t, jwtMgr, 10, helper.RoleStaff)

		body := fmt.Sprintf(`{"name":"Sesi 4","start_time":"%s","end_time":"%s","total_capacity":20}`,
			day.Add(6*time.Hour).Format(time.RFC3339),
			day.Add(7*time.Hour).Format(time.RFC3339),
		)
		resp := doJSONRequest(t, app, http.MethodPost, "/api/v1/events/1/sessions", staffToken, body)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("status max sessions = %d, want 422", resp.StatusCode)
		}
	})

	t.Run("POST /events/:id/sessions menolak jadwal bentrok (BR-01)", func(t *testing.T) {
		eventRepo := newFakeEventRepo(model.Event{ID: 1, Status: model.EventStatusOpen})
		sessionRepo := newFakeSessionRepo(
			model.Session{ID: 1, EventID: 1, StartTime: day, EndTime: day.Add(2 * time.Hour), TotalCapacity: 10, AvailableCapacity: 10, Version: 1},
		)
		app, jwtMgr := setupSessionTestApp(t, sessionRepo, eventRepo)
		staffToken := mustToken(t, jwtMgr, 10, helper.RoleStaff)

		body := fmt.Sprintf(`{"name":"Sesi Bentrok","start_time":"%s","end_time":"%s","total_capacity":20}`,
			day.Add(1*time.Hour).Format(time.RFC3339),
			day.Add(3*time.Hour).Format(time.RFC3339),
		)
		resp := doJSONRequest(t, app, http.MethodPost, "/api/v1/events/1/sessions", staffToken, body)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("status overlap = %d, want 422", resp.StatusCode)
		}

		var errResp model.ErrorResponse
		if err := json.NewDecoder(resp.Body).Decode(&errResp); err != nil {
			t.Fatalf("decode error gagal: %v", err)
		}
		if errResp.Code != "SCHEDULE_OVERLAP" {
			t.Fatalf("error code = %q, want SCHEDULE_OVERLAP", errResp.Code)
		}
	})

	t.Run("PATCH /sessions/:id mengembalikan 409 VERSION_CONFLICT dan 422 CAPACITY_BELOW_REGISTERED", func(t *testing.T) {
		eventRepo := newFakeEventRepo(model.Event{ID: 1, Status: model.EventStatusOpen})
		sessionRepo := newFakeSessionRepo(
			model.Session{ID: 1, EventID: 1, Name: "Sesi 1", StartTime: day, EndTime: day.Add(2 * time.Hour), TotalCapacity: 20, AvailableCapacity: 10, Version: 2},
		)
		app, jwtMgr := setupSessionTestApp(t, sessionRepo, eventRepo)
		staffToken := mustToken(t, jwtMgr, 10, helper.RoleStaff)

		// Versi usang (client kirim version=1, DB sudah version=2) -> 409 VERSION_CONFLICT
		respConflict := doJSONRequest(t, app, http.MethodPatch, "/api/v1/sessions/1", staffToken, `{"total_capacity":25,"version":1}`)
		defer respConflict.Body.Close()
		if respConflict.StatusCode != http.StatusConflict {
			t.Fatalf("status version conflict = %d, want 409", respConflict.StatusCode)
		}

		// Kapasitas baru < terdaftar (registered = 10, kirim 5) -> 422 CAPACITY_BELOW_REGISTERED
		respCap := doJSONRequest(t, app, http.MethodPatch, "/api/v1/sessions/1", staffToken, `{"total_capacity":5,"version":2}`)
		defer respCap.Body.Close()
		if respCap.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("status capacity below registered = %d, want 422", respCap.StatusCode)
		}
	})

	t.Run("DELETE /sessions/:id menolak 409 jika memiliki pendaftar", func(t *testing.T) {
		eventRepo := newFakeEventRepo(model.Event{ID: 1, Status: model.EventStatusOpen})
		sessionRepo := newFakeSessionRepo(
			model.Session{ID: 1, EventID: 1, StartTime: day, EndTime: day.Add(2 * time.Hour), TotalCapacity: 20, AvailableCapacity: 19, Version: 1},
		)
		sessionRepo.hasRegistration[1] = true
		app, jwtMgr := setupSessionTestApp(t, sessionRepo, eventRepo)
		adminToken := mustToken(t, jwtMgr, 1, helper.RoleAdmin)

		resp := doJSONRequest(t, app, http.MethodDelete, "/api/v1/sessions/1", adminToken, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Fatalf("status delete session with registrations = %d, want 409", resp.StatusCode)
		}
	})
}
