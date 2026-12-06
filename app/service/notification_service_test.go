package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"net/http"
	"net/http/httptest"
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
	"github.com/hibiken/asynq"
)

var (
	_ repository.NotificationRepository = (*fakePhase5NotificationRepo)(nil)
	_ service.QueueInspector            = (*fakePhase5QueueInspector)(nil)
)

type fakePhase5NotificationRepo struct {
	repository.NotificationRepository
	mu    sync.Mutex
	items []model.Notification
}

func (f *fakePhase5NotificationRepo) FindByUser(_ context.Context, userID, limit int) ([]model.Notification, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var filtered []model.Notification
	for _, n := range f.items {
		if n.UserID == userID {
			filtered = append(filtered, n)
		}
	}
	sort.Slice(filtered, func(i, j int) bool {
		return filtered[i].OutboxID > filtered[j].OutboxID
	})
	if limit > 0 && len(filtered) > limit {
		filtered = filtered[:limit]
	}
	if filtered == nil {
		return []model.Notification{}, nil
	}
	return filtered, nil
}

func (f *fakePhase5NotificationRepo) Count(_ context.Context) (int, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	return len(f.items), nil
}

type fakePhase5QueueInspector struct {
	info *asynq.QueueInfo
	err  error
}

func (f *fakePhase5QueueInspector) GetQueueInfo(_ string) (*asynq.QueueInfo, error) {
	if f.err != nil {
		return nil, f.err
	}
	return f.info, nil
}

func setupNotificationTestApp(
	t *testing.T,
	notifRepo repository.NotificationRepository,
	outboxRepo repository.OutboxRepository,
	inspector service.QueueInspector,
) (*fiber.App, *helper.JWTManager) {
	t.Helper()

	jwtMgr := helper.NewJWTManager("test-secret-key-min-32-chars-long!", "eventseat-test", 15*time.Minute)
	perms := helper.NewPermissionSet(map[string][]string{
		helper.RoleAdmin: {helper.PermQueueMonitor},
		helper.RoleStaff: {helper.PermRegistrationList},
	})

	svc := service.NewNotificationService(notifRepo, outboxRepo, inspector)

	app := fiber.New(fiber.Config{ErrorHandler: newTestErrorHandler()})
	api := app.Group("/api/v1")
	requireAuth := middleware.RequireAuth(jwtMgr)

	api.Get("/notifications/mine", requireAuth, svc.ListMine)
	api.Get("/admin/queue", requireAuth, middleware.RequirePermission(perms, helper.PermQueueMonitor), svc.GetQueueStatus)

	return app, jwtMgr
}

func TestNotificationServiceEndpoints(t *testing.T) {
	t.Run("GET /notifications/mine membutuhkan auth dan mengurutkan outbox_id DESC", func(t *testing.T) {
		notifRepo := &fakePhase5NotificationRepo{
			items: []model.Notification{
				{ID: 10, OutboxID: 2, UserID: 5, Subject: "Lama"},
				{ID: 9, OutboxID: 8, UserID: 5, Subject: "Terbaru"},
				{ID: 11, OutboxID: 9, UserID: 99, Subject: "Milik User Lain"},
			},
		}
		app, jwtMgr := setupNotificationTestApp(t, notifRepo, &fakePhase5OutboxRepo{}, nil)

		// Tanpa token -> 401
		reqUnauth := httptest.NewRequest(http.MethodGet, "/api/v1/notifications/mine", nil)
		respUnauth, err := app.Test(reqUnauth, -1)
		if err != nil {
			t.Fatalf("app.Test unauth: %v", err)
		}
		defer respUnauth.Body.Close()
		if respUnauth.StatusCode != http.StatusUnauthorized {
			t.Fatalf("status unauth = %d, want 401", respUnauth.StatusCode)
		}

		// Dengan token user 5 -> 200 dan urut outbox_id DESC [8, 2]
		token := mustToken(t, jwtMgr, 5, helper.RoleUser)
		resp := doJSONRequest(t, app, http.MethodGet, "/api/v1/notifications/mine", token, "")
		defer resp.Body.Close()
		if resp.StatusCode != http.StatusOK {
			t.Fatalf("status mine = %d, want 200", resp.StatusCode)
		}

		var body struct {
			Success bool                 `json:"success"`
			Data    []model.Notification `json:"data"`
		}
		if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
			t.Fatalf("decode mine: %v", err)
		}
		if len(body.Data) != 2 {
			t.Fatalf("len(data) = %d, want 2", len(body.Data))
		}
		if body.Data[0].OutboxID != 8 || body.Data[1].OutboxID != 2 {
			t.Fatalf("urutan outbox_id = [%d, %d], want [8, 2]", body.Data[0].OutboxID, body.Data[1].OutboxID)
		}
	})

	t.Run("GET /admin/queue otorisasi RBAC dan degradasi anggun saat Redis mati", func(t *testing.T) {
		notifRepo := &fakePhase5NotificationRepo{
			items: []model.Notification{{ID: 1, OutboxID: 1, UserID: 5}},
		}
		outboxRepo := &fakePhase5OutboxRepo{
			stats: model.OutboxStats{Pending: 3, Processed: 12, OldestPendingAgeSec: 4.5},
		}

		t.Run("ditolak 403 untuk user dan staff", func(t *testing.T) {
			app, jwtMgr := setupNotificationTestApp(t, notifRepo, outboxRepo, &fakePhase5QueueInspector{})
			for _, role := range []string{helper.RoleUser, helper.RoleStaff} {
				tok := mustToken(t, jwtMgr, 2, role)
				resp := doJSONRequest(t, app, http.MethodGet, "/api/v1/admin/queue", tok, "")
				resp.Body.Close()
				if resp.StatusCode != http.StatusForbidden {
					t.Fatalf("role %s status = %d, want 403", role, resp.StatusCode)
				}
			}
		})

		t.Run("admin menerima 200 saat Redis online", func(t *testing.T) {
			inspector := &fakePhase5QueueInspector{
				info: &asynq.QueueInfo{
					Queue:     model.QueueNotifications,
					Size:      4,
					Pending:   2,
					Active:    1,
					Scheduled: 1,
					Processed: 10,
					Latency:   250 * time.Millisecond,
				},
			}
			app, jwtMgr := setupNotificationTestApp(t, notifRepo, outboxRepo, inspector)
			adminToken := mustToken(t, jwtMgr, 1, helper.RoleAdmin)

			resp := doJSONRequest(t, app, http.MethodGet, "/api/v1/admin/queue", adminToken, "")
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status = %d, want 200", resp.StatusCode)
			}

			var body struct {
				Data model.AdminQueueStatusResponse `json:"data"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Data.Outbox.Pending != 3 || body.Data.NotificationsSent != 1 {
				t.Fatalf("unexpected PG metrics: %+v", body.Data)
			}
			if body.Data.Queue == nil || body.Data.Queue.Pending != 2 || body.Data.Queue.LatencyMs != 250 {
				t.Fatalf("unexpected queue info: %+v", body.Data.Queue)
			}
			if body.Data.QueueError != "" {
				t.Fatalf("expected empty queue_error, got %q", body.Data.QueueError)
			}
		})

		t.Run("admin tetap menerima 200 dengan queue_error saat Redis mati", func(t *testing.T) {
			inspector := &fakePhase5QueueInspector{
				err: errors.New("dial tcp 127.0.0.1:6379: connectex: connection refused"),
			}
			app, jwtMgr := setupNotificationTestApp(t, notifRepo, outboxRepo, inspector)
			adminToken := mustToken(t, jwtMgr, 1, helper.RoleAdmin)

			resp := doJSONRequest(t, app, http.MethodGet, "/api/v1/admin/queue", adminToken, "")
			defer resp.Body.Close()
			if resp.StatusCode != http.StatusOK {
				t.Fatalf("status when Redis down = %d, want 200", resp.StatusCode)
			}

			var body struct {
				Data model.AdminQueueStatusResponse `json:"data"`
			}
			if err := json.NewDecoder(resp.Body).Decode(&body); err != nil {
				t.Fatalf("decode response: %v", err)
			}
			if body.Data.Queue != nil {
				t.Fatalf("expected nil queue when Redis down, got %+v", body.Data.Queue)
			}
			if body.Data.QueueError == "" {
				t.Fatalf("expected non-empty queue_error when Redis down")
			}
			if body.Data.Outbox.Pending != 3 || body.Data.NotificationsSent != 1 {
				t.Fatalf("PG metrics must still be returned when Redis down: %+v", body.Data)
			}
		})
	})
}
