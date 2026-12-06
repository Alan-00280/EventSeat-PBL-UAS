package routes

import (
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/middleware"
	"github.com/gofiber/fiber/v2"
)

// RegisterUserRoutes mendaftarkan seluruh endpoint manajemen user (/api/v1/users).
// RequireAuth selalu dipasang sebelum RequirePermission sesuai standar Modul 6.
func RegisterUserRoutes(api fiber.Router, deps Dependencies) {
	if deps.UserService == nil {
		return
	}

	users := api.Group("/users", middleware.RequireAuth(deps.JWT))
	users.Get("/", middleware.RequirePermission(deps.Permissions, helper.PermUserList), deps.UserService.ListUsers)
	// Hanya RequireAuth di route: ownership check atau bypass permission (user:read:any) ditegakkan di service.
	users.Get("/:id", deps.UserService.GetUserByID)
	// Hanya RequireAuth di route: ownership check atau bypass permission (user:update:any) ditegakkan di service.
	users.Patch("/:id", middleware.RequireJSON, deps.UserService.PatchUser)
	users.Delete("/:id", middleware.RequirePermission(deps.Permissions, helper.PermUserDelete), deps.UserService.DeleteUser)
	users.Patch("/:id/role", middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermRoleAssign), deps.UserService.AssignRole)
}
