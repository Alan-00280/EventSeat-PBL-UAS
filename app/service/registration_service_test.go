package service_test

import (
	"context"
	"encoding/json"
	"io"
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

var _ repository.RegistrationRepository = (*fakeRegistrationRepo)(nil)

type fakeRegistrationRepo struct {
	repository.RegistrationRepository
	mu              sync.Mutex
	details         map[int]model.RegistrationDetail
	bySessionUser   map[[2]int]model.Registration
	participants    map[int][]model.ParticipantRow
	registerErr     error
	nextID          int
	checkedInCodes  map[string]bool
}

func newFakeRegistrationRepo() *fakeRegistrationRepo {
	return &fakeRegistrationRepo{
		details:        make(map[int]model.RegistrationDetail),
		bySessionUser:  make(map[[2]int]model.Registration),
		participants:   make(map[int][]model.ParticipantRow),
		checkedInCodes: make(map[string]bool),
		nextID:         1,
	}
}

func (f *fakeRegistrationRepo) RegisterSession(_ context.Context, userID, sessionID int) (model.RegistrationDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.registerErr != nil {
		return model.RegistrationDetail{}, f.registerErr
	}

	id := f.nextID
	f.nextID++
	detail := model.RegistrationDetail{
		Registration: model.Registration{
			ID:         id,
			UserID:     userID,
			SessionID:  sessionID,
			TicketCode: "TCK-1234ABCD",
			Status:     model.RegistrationStatusActive,
			CreatedAt:  time.Now().UTC(),
		},
		SessionName: "Sesi Pagi",
		EventID:     1,
		EventTitle:  "Seminar Nasional",
	}
	f.details[id] = detail
	f.bySessionUser[[2]int{sessionID, userID}] = detail.Registration
	return detail, nil
}

func (f *fakeRegistrationRepo) FindDetailByID(_ context.Context, id int) (model.RegistrationDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	d, ok := f.details[id]
	if !ok {
		return model.RegistrationDetail{}, repository.ErrNotFound
	}
	return d, nil
}

func (f *fakeRegistrationRepo) FindBySessionAndUser(_ context.Context, sessionID, userID int) (model.Registration, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	r, ok := f.bySessionUser[[2]int{sessionID, userID}]
	if !ok {
		return model.Registration{}, repository.ErrNotFound
	}
	return r, nil
}

func (f *fakeRegistrationRepo) CancelRegistration(_ context.Context, registrationID, actorUserID int) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	d, ok := f.details[registrationID]
	if !ok || d.UserID != actorUserID {
		return repository.ErrNotFound
	}
	d.Status = model.RegistrationStatusCancelled
	f.details[registrationID] = d
	return nil
}

func (f *fakeRegistrationRepo) CheckIn(_ context.Context, ticketCode string) (model.RegistrationDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.checkedInCodes[ticketCode] {
		return model.RegistrationDetail{}, repository.ErrTicketCheckedIn
	}
	for id, d := range f.details {
		if d.TicketCode == ticketCode && d.Status == model.RegistrationStatusActive {
			now := time.Now().UTC()
			d.Status = model.RegistrationStatusCheckedIn
			d.CheckedInAt = &now
			f.details[id] = d
			f.checkedInCodes[ticketCode] = true
			return d, nil
		}
	}
	return model.RegistrationDetail{}, repository.ErrNotFound
}

func (f *fakeRegistrationRepo) ListParticipantsBySession(_ context.Context, sessionID int) ([]model.ParticipantRow, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return f.participants[sessionID], nil
}

func newPhase4TestPermissions() *helper.PermissionSet {
	return helper.NewPermissionSet(map[string][]string{
		helper.RoleAdmin: {
			helper.PermRegistrationList,
			helper.PermRegistrationRead,
			helper.PermRegistrationIn,
			helper.PermFeedbackReply,
			helper.PermFeedbackModerate,
		},
		helper.RoleStaff: {
			helper.PermRegistrationList,
			helper.PermRegistrationRead,
			helper.PermRegistrationIn,
			helper.PermFeedbackReply,
		},
	})
}

func setupRegistrationTestApp(t *testing.T, repo *fakeRegistrationRepo) (*fiber.App, *helper.JWTManager) {
	t.Helper()
	jwtMgr := helper.NewJWTManager("test-secret-key-min-32-chars-long!", "eventseat-test", 15*time.Minute)
	perms := newPhase4TestPermissions()
	svc := service.NewRegistrationService(repo, perms, newTestValidator(t), nil)

	app := fiber.New(fiber.Config{ErrorHandler: newTestErrorHandler()})
	api := app.Group("/api/v1")
	requireAuth := middleware.RequireAuth(jwtMgr)

	api.Post("/sessions/:id/register", requireAuth, svc.RegisterSession)
	api.Get("/sessions/:id/participants", requireAuth, middleware.RequirePermission(perms, helper.PermRegistrationList), svc.ListParticipants)
	api.Delete("/registrations/:id", requireAuth, svc.Cancel)
	api.Post("/checkin", requireAuth, middleware.RequireJSON, middleware.RequirePermission(perms, helper.PermRegistrationIn), svc.CheckIn)

	return app, jwtMgr
}

func TestRegistrationServiceEndpoints(t *testing.T) {
	t.Run("POST /sessions/:id/register sukses 201 dan mapping error BR-01/BR-02/full", func(t *testing.T) {
		repo := newFakeRegistrationRepo()
		app, jwtMgr := setupRegistrationTestApp(t, repo)
		userToken := mustToken(t, jwtMgr, 2, helper.RoleUser)

		resp := doJSONRequest(t, app, http.MethodPost, "/api/v1/sessions/1/register", userToken, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusCreated {
			t.Fatalf("status register = %d, want 201", resp.StatusCode)
		}
		if loc := resp.Header.Get("Location"); loc != "/api/v1/registrations/1" {
			t.Fatalf("Location = %q, want /api/v1/registrations/1", loc)
		}

		cases := []struct {
			name     string
			repoErr  error
			wantCode int
			errCode  string
		}{
			{name: "session full", repoErr: repository.ErrSessionFull, wantCode: http.StatusConflict, errCode: "SESSION_FULL"},
			{name: "schedule overlap", repoErr: repository.ErrScheduleOverlap, wantCode: http.StatusUnprocessableEntity, errCode: "SCHEDULE_OVERLAP"},
			{name: "max 3 sessions", repoErr: repository.ErrMaxSessionsExceeded, wantCode: http.StatusUnprocessableEntity, errCode: "MAX_SESSIONS_EXCEEDED"},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				repo.registerErr = tc.repoErr
				r := doJSONRequest(t, app, http.MethodPost, "/api/v1/sessions/2/register", userToken, "")
				defer r.Body.Close()
				if r.StatusCode != tc.wantCode {
					t.Fatalf("status = %d, want %d", r.StatusCode, tc.wantCode)
				}
				var errResp model.ErrorResponse
				if err := json.NewDecoder(r.Body).Decode(&errResp); err != nil {
					t.Fatalf("decode error gagal: %v", err)
				}
				if errResp.Code != tc.errCode {
					t.Fatalf("error code = %q, want %q", errResp.Code, tc.errCode)
				}
			})
		}
	})

	t.Run("DELETE /registrations/:id ownership check", func(t *testing.T) {
		repo := newFakeRegistrationRepo()
		repo.details[10] = model.RegistrationDetail{
			Registration: model.Registration{ID: 10, UserID: 2, SessionID: 1, Status: model.RegistrationStatusActive},
		}
		app, jwtMgr := setupRegistrationTestApp(t, repo)

		// User lain mencoba membatalkan -> 403
		otherToken := mustToken(t, jwtMgr, 3, helper.RoleUser)
		respOther := doJSONRequest(t, app, http.MethodDelete, "/api/v1/registrations/10", otherToken, "")
		defer respOther.Body.Close()
		if respOther.StatusCode != http.StatusForbidden {
			t.Fatalf("status cancel other = %d, want 403", respOther.StatusCode)
		}

		// Pemilik membatalkan -> 204
		ownerToken := mustToken(t, jwtMgr, 2, helper.RoleUser)
		respOwner := doJSONRequest(t, app, http.MethodDelete, "/api/v1/registrations/10", ownerToken, "")
		defer respOwner.Body.Close()
		if respOwner.StatusCode != http.StatusNoContent {
			t.Fatalf("status cancel owner = %d, want 204", respOwner.StatusCode)
		}
	})

	t.Run("POST /checkin pertama 200 dan kedua 409 TICKET_ALREADY_CHECKED_IN", func(t *testing.T) {
		repo := newFakeRegistrationRepo()
		repo.details[1] = model.RegistrationDetail{
			Registration: model.Registration{
				ID: 1, UserID: 2, SessionID: 1, TicketCode: "TCK-AABB1122", Status: model.RegistrationStatusActive,
			},
		}
		app, jwtMgr := setupRegistrationTestApp(t, repo)
		staffToken := mustToken(t, jwtMgr, 10, helper.RoleStaff)

		resp1 := doJSONRequest(t, app, http.MethodPost, "/api/v1/checkin", staffToken, `{"ticket_code":"TCK-AABB1122"}`)
		defer resp1.Body.Close()
		if resp1.StatusCode != http.StatusOK {
			t.Fatalf("status checkin 1 = %d, want 200", resp1.StatusCode)
		}

		resp2 := doJSONRequest(t, app, http.MethodPost, "/api/v1/checkin", staffToken, `{"ticket_code":"TCK-AABB1122"}`)
		defer resp2.Body.Close()
		if resp2.StatusCode != http.StatusConflict {
			t.Fatalf("status checkin 2 = %d, want 409", resp2.StatusCode)
		}
	})

	t.Run("GET /sessions/:id/participants Content Negotiation JSON, CSV, dan 406", func(t *testing.T) {
		repo := newFakeRegistrationRepo()
		repo.participants[1] = []model.ParticipantRow{
			{
				RegistrationID: 1,
				TicketCode:     "TCK-AABB1122",
				UserID:         2,
				Username:       "budi",
				Email:          "budi@test.local",
				SessionName:    "Sesi Pagi",
				Status:         model.RegistrationStatusActive,
				RegisteredAt:   time.Now().UTC(),
			},
		}
		app, jwtMgr := setupRegistrationTestApp(t, repo)
		staffToken := mustToken(t, jwtMgr, 10, helper.RoleStaff)

		// JSON
		reqJSON := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/1/participants", nil)
		reqJSON.Header.Set("Authorization", "Bearer "+staffToken)
		reqJSON.Header.Set("Accept", "application/json")
		respJSON, err := app.Test(reqJSON, -1)
		if err != nil {
			t.Fatalf("app.Test JSON gagal: %v", err)
		}
		defer respJSON.Body.Close()
		if respJSON.StatusCode != http.StatusOK {
			t.Fatalf("status JSON = %d, want 200", respJSON.StatusCode)
		}

		// CSV
		reqCSV := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/1/participants", nil)
		reqCSV.Header.Set("Authorization", "Bearer "+staffToken)
		reqCSV.Header.Set("Accept", "text/csv")
		respCSV, err := app.Test(reqCSV, -1)
		if err != nil {
			t.Fatalf("app.Test CSV gagal: %v", err)
		}
		defer respCSV.Body.Close()
		if respCSV.StatusCode != http.StatusOK {
			t.Fatalf("status CSV = %d, want 200", respCSV.StatusCode)
		}
		if ct := respCSV.Header.Get("Content-Type"); !strings.Contains(ct, "text/csv") {
			t.Fatalf("Content-Type CSV = %q, want text/csv", ct)
		}
		csvBytes, _ := io.ReadAll(respCSV.Body)
		if !strings.Contains(string(csvBytes), "RegistrationID,TicketCode") || !strings.Contains(string(csvBytes), "TCK-AABB1122") {
			t.Fatalf("isi CSV tidak sesuai: %s", string(csvBytes))
		}

		// Unsupported Accept -> 406
		reqXML := httptest.NewRequest(http.MethodGet, "/api/v1/sessions/1/participants", nil)
		reqXML.Header.Set("Authorization", "Bearer "+staffToken)
		reqXML.Header.Set("Accept", "application/xml")
		respXML, err := app.Test(reqXML, -1)
		if err != nil {
			t.Fatalf("app.Test XML gagal: %v", err)
		}
		defer respXML.Body.Close()
		if respXML.StatusCode != http.StatusNotAcceptable {
			t.Fatalf("status XML = %d, want 406", respXML.StatusCode)
		}
	})
}
