package routes

import (
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/middleware"
	"github.com/gofiber/fiber/v2"
)

// RegisterEventRoutes mendaftarkan endpoint katalog event (/api/v1/events) dan sesi (/api/v1/sessions).
func RegisterEventRoutes(api fiber.Router, deps Dependencies) {
	requireAuth := middleware.RequireAuth(deps.JWT)

	if deps.EventService != nil {
		// Endpoint katalog publik
		api.Get("/events", deps.EventService.ListEvents)
		api.Get("/events/:id", deps.EventService.GetEventByID)

		// Endpoint pengelolaan event terproteksi RBAC
		api.Post("/events", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermEventCreate), deps.EventService.CreateEvent)
		api.Put("/events/:id", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermEventUpdateAny), deps.EventService.ReplaceEvent)
		api.Patch("/events/:id", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermEventUpdateAny), deps.EventService.PatchEvent)
		api.Delete("/events/:id", requireAuth, middleware.RequirePermission(deps.Permissions, helper.PermEventDelete), deps.EventService.DeleteEvent)
	}

	if deps.SessionService != nil {
		// Endpoint pengelolaan sesi event terproteksi RBAC
		api.Post("/events/:id/sessions", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermEventCreate), deps.SessionService.CreateSession)
		api.Patch("/sessions/:id", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermEventUpdateAny), deps.SessionService.PatchSession)
		api.Delete("/sessions/:id", requireAuth, middleware.RequirePermission(deps.Permissions, helper.PermEventDelete), deps.SessionService.DeleteSession)
	}
}
