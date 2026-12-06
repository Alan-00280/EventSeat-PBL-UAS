package service_test

import (
	"context"
	"encoding/json"
	"net/http"
	"sort"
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

var _ repository.EventRepository = (*fakeEventRepo)(nil)

type fakeEventRepo struct {
	repository.EventRepository
	mu              sync.Mutex
	events          map[int]model.Event
	nextID          int
	hasRegistration map[int]bool
}

func newFakeEventRepo(seed ...model.Event) *fakeEventRepo {
	m := make(map[int]model.Event, len(seed))
	maxID := 0
	for _, ev := range seed {
		m[ev.ID] = ev
		if ev.ID > maxID {
			maxID = ev.ID
		}
	}
	return &fakeEventRepo{
		events:          m,
		nextID:          maxID + 1,
		hasRegistration: make(map[int]bool),
	}
}

func (f *fakeEventRepo) FindAfterCursor(_ context.Context, q model.CursorQuery) ([]model.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	list := make([]model.Event, 0, len(f.events))
	for _, ev := range f.events {
		if q.EventFilter != nil && q.EventFilter.Status != "" && ev.Status != q.EventFilter.Status {
			continue
		}
		if q.After != nil {
			beforeTime := ev.CreatedAt.Before(q.After.CreatedAt)
			sameTimeLowerID := ev.CreatedAt.Equal(q.After.CreatedAt) && ev.ID < q.After.ID
			if !beforeTime && !sameTimeLowerID {
				continue
			}
		}
		list = append(list, ev)
	}

	sort.Slice(list, func(i, j int) bool {
		if list[i].CreatedAt.Equal(list[j].CreatedAt) {
			return list[i].ID > list[j].ID
		}
		return list[i].CreatedAt.After(list[j].CreatedAt)
	})

	if len(list) > q.Limit+1 {
		list = list[:q.Limit+1]
	}
	return list, nil
}

func (f *fakeEventRepo) FindByID(_ context.Context, id int) (model.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	ev, ok := f.events[id]
	if !ok {
		return model.Event{}, repository.ErrNotFound
	}
	return ev, nil
}

func (f *fakeEventRepo) Create(_ context.Context, e model.Event) (model.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	e.ID = f.nextID
	f.nextID++
	e.CreatedAt = time.Now().UTC()
	e.UpdatedAt = e.CreatedAt
	f.events[e.ID] = e
	return e, nil
}

func (f *fakeEventRepo) Update(_ context.Context, e model.Event) (model.Event, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.events[e.ID]; !ok {
		return model.Event{}, repository.ErrNotFound
	}
	e.UpdatedAt = time.Now().UTC()
	f.events[e.ID] = e
	return e, nil
}

func (f *fakeEventRepo) Delete(_ context.Context, id int) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if _, ok := f.events[id]; !ok {
		return repository.ErrNotFound
	}
	if f.hasRegistration[id] {
		return repository.ErrEventHasTickets
	}
	delete(f.events, id)
	return nil
}

func (f *fakeEventRepo) HasRegistrations(_ context.Context, eventID int) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.hasRegistration[eventID], nil
}

func setupEventTestApp(t *testing.T, eventRepo *fakeEventRepo, sessionRepo *fakeSessionRepo) (*fiber.App, *helper.JWTManager) {
	t.Helper()
	jwtMgr := helper.NewJWTManager("test-secret-key-min-32-chars-long!", "eventseat-test", 15*time.Minute)
	perms := newTestPermissions()
	svc := service.NewEventService(eventRepo, sessionRepo, newTestValidator(t))

	app := fiber.New(fiber.Config{ErrorHandler: newTestErrorHandler()})
	api := app.Group("/api/v1")
	requireAuth := middleware.RequireAuth(jwtMgr)

	api.Get("/events", svc.ListEvents)
	api.Get("/events/:id", svc.GetEventByID)
	api.Post("/events", requireAuth, middleware.RequireJSON, middleware.RequirePermission(perms, helper.PermEventCreate), svc.CreateEvent)
	api.Put("/events/:id", requireAuth, middleware.RequireJSON, middleware.RequirePermission(perms, helper.PermEventUpdateAny), svc.ReplaceEvent)
	api.Patch("/events/:id", requireAuth, middleware.RequireJSON, middleware.RequirePermission(perms, helper.PermEventUpdateAny), svc.PatchEvent)
	api.Delete("/events/:id", requireAuth, middleware.RequirePermission(perms, helper.PermEventDelete), svc.DeleteEvent)

	return app, jwtMgr
}

func TestEventServiceEndpoints(t *testing.T) {
	base := time.Date(2026, 12, 1, 10, 0, 0, 0, time.UTC)
	seed := []model.Event{
		{ID: 1, OrganizerID: 1, Title: "Event 1", Venue: "Aula A", Category: "seminar", Status: "open", CreatedAt: base},
		{ID: 2, OrganizerID: 1, Title: "Event 2", Venue: "Aula B", Category: "workshop", Status: "open", CreatedAt: base.Add(1 * time.Minute)},
		{ID: 3, OrganizerID: 1, Title: "Event 3", Venue: "Aula C", Category: "kompetisi", Status: "open", CreatedAt: base.Add(2 * time.Minute)},
	}

	t.Run("GET /events cursor pagination dan validasi cursor rusak", func(t *testing.T) {
		eventRepo := newFakeEventRepo(seed...)
		app, _ := setupEventTestApp(t, eventRepo, newFakeSessionRepo())

		// Halaman 1: limit=2 dari 3 data -> has_more=true, next_cursor terisi
		resp1 := doJSONRequest(t, app, http.MethodGet, "/api/v1/events?limit=2", "", "")
		defer resp1.Body.Close()
		if resp1.StatusCode != http.StatusOK {
			t.Fatalf("status page 1 = %d, want 200", resp1.StatusCode)
		}

		var page1 struct {
			Data []model.Event     `json:"data"`
			Meta *model.CursorMeta `json:"meta"`
		}
		if err := json.NewDecoder(resp1.Body).Decode(&page1); err != nil {
			t.Fatalf("decode page 1 gagal: %v", err)
		}
		if len(page1.Data) != 2 || page1.Meta == nil || !page1.Meta.HasMore || page1.Meta.NextCursor == "" {
			t.Fatalf("hasil page 1 tidak sesuai: len=%d meta=%+v", len(page1.Data), page1.Meta)
		}

		// Halaman 2 menggunakan next_cursor -> sisa 1 item (ID=1), has_more=false
		resp2 := doJSONRequest(t, app, http.MethodGet, "/api/v1/events?limit=2&cursor="+page1.Meta.NextCursor, "", "")
		defer resp2.Body.Close()
		if resp2.StatusCode != http.StatusOK {
			t.Fatalf("status page 2 = %d, want 200", resp2.StatusCode)
		}
		var page2 struct {
			Data []model.Event     `json:"data"`
			Meta *model.CursorMeta `json:"meta"`
		}
		if err := json.NewDecoder(resp2.Body).Decode(&page2); err != nil {
			t.Fatalf("decode page 2 gagal: %v", err)
		}
		if len(page2.Data) != 1 || page2.Data[0].ID != 1 || page2.Meta.HasMore {
			t.Fatalf("hasil page 2 tidak sesuai: data=%+v meta=%+v", page2.Data, page2.Meta)
		}

		// Cursor rusak -> 400 BAD_REQUEST
		respBad := doJSONRequest(t, app, http.MethodGet, "/api/v1/events?cursor=invalid-cursor!!!", "", "")
		defer respBad.Body.Close()
		if respBad.StatusCode != http.StatusBadRequest {
			t.Fatalf("status bad cursor = %d, want 400", respBad.StatusCode)
		}
	})

	t.Run("POST /events mengembalikan 201 dan header Location", func(t *testing.T) {
		eventRepo := newFakeEventRepo()
		app, jwtMgr := setupEventTestApp(t, eventRepo, newFakeSessionRepo())
		staffToken := mustToken(t, jwtMgr, 10, helper.RoleStaff)

		body := `{"title":"Workshop Go Fiber","description":"Backend Lanjut","venue":"Lab 3","category":"workshop"}`
		resp := doJSONRequest(t, app, http.MethodPost, "/api/v1/events", staffToken, body)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("status create = %d, want 201", resp.StatusCode)
		}
		if loc := resp.Header.Get("Location"); loc != "/api/v1/events/1" {
			t.Fatalf("Location header = %q, want /api/v1/events/1", loc)
		}
	})

	t.Run("PATCH /events/:id menolak transisi status invalid 422", func(t *testing.T) {
		eventRepo := newFakeEventRepo(model.Event{
			ID: 1, OrganizerID: 1, Title: "Event Batal", Venue: "Aula", Category: "seminar", Status: model.EventStatusCancelled,
		})
		app, jwtMgr := setupEventTestApp(t, eventRepo, newFakeSessionRepo())
		staffToken := mustToken(t, jwtMgr, 10, helper.RoleStaff)

		resp := doJSONRequest(t, app, http.MethodPatch, "/api/v1/events/1", staffToken, `{"status":"open"}`)
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusUnprocessableEntity {
			t.Fatalf("status invalid transition = %d, want 422", resp.StatusCode)
		}
	})

	t.Run("DELETE /events/:id menolak 409 jika memiliki registrasi", func(t *testing.T) {
		eventRepo := newFakeEventRepo(seed[0])
		eventRepo.hasRegistration[1] = true
		app, jwtMgr := setupEventTestApp(t, eventRepo, newFakeSessionRepo())
		adminToken := mustToken(t, jwtMgr, 1, helper.RoleAdmin)

		resp := doJSONRequest(t, app, http.MethodDelete, "/api/v1/events/1", adminToken, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusConflict {
			t.Fatalf("status delete with registrations = %d, want 409", resp.StatusCode)
		}
	})
}
