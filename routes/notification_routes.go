package routes

import (
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/middleware"
	"github.com/gofiber/fiber/v2"
)

// RegisterNotificationRoutes mendaftarkan endpoint riwayat notifikasi peserta
// serta monitoring backlog outbox & antrean Asynq untuk admin.
func RegisterNotificationRoutes(api fiber.Router, deps Dependencies) {
	if deps.NotificationService == nil {
		return
	}

	requireAuth := middleware.RequireAuth(deps.JWT)

	api.Get("/notifications/mine", requireAuth, deps.NotificationService.ListMine)
	api.Get(
		"/admin/queue",
		requireAuth,
		middleware.RequirePermission(deps.Permissions, helper.PermQueueMonitor),
		deps.NotificationService.GetQueueStatus,
	)
}
