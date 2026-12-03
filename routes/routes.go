package routes

import (
	"context"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/service"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/middleware"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
)

type MongoPinger interface {
	Ping(context.Context) error
}

type Dependencies struct {
	Pool                *pgxpool.Pool
	Mongo               MongoPinger
	JWT                 *helper.JWTManager
	Permissions         *helper.PermissionSet
	AuthService         *service.AuthService
	UserService         *service.UserService
	EventService        *service.EventService
	SessionService      *service.SessionService
	RegistrationService *service.RegistrationService
}

func Register(app *fiber.App, deps Dependencies) {
	api := app.Group("/api/v1")

	// HEALTH CHECK
	api.Get("/health", healthCheck(deps.Pool, deps.Mongo))

	// AUTHENTICATION
	auth := api.Group("/auth", middleware.RequireJSON)
	auth.Post("/register", deps.AuthService.Register)
	auth.Post("/login", middleware.LoginRateLimiter(), deps.AuthService.Login)
	auth.Post("/refresh", deps.AuthService.Refresh)
	auth.Post("/logout", deps.AuthService.Logout)
	auth.Get("/me", middleware.RequireAuth(deps.JWT), deps.AuthService.Me)

	// ADMIN USER MANAGEMENT
	if deps.UserService != nil {
		requireAuth := middleware.RequireAuth(deps.JWT)

		api.Get("/users", requireAuth,
			middleware.RequirePermission(deps.Permissions, helper.PermUserList),
			deps.UserService.List,
		)

		users := api.Group("/users", requireAuth)
		users.Get("/:id", deps.UserService.GetByID)
		users.Patch("/:id", middleware.RequireJSON, deps.UserService.Patch)
		users.Delete("/:id",
			middleware.RequirePermission(deps.Permissions, helper.PermUserDelete),
			deps.UserService.Delete,
		)
		users.Patch("/:id/role", middleware.RequireJSON,
			middleware.RequirePermission(deps.Permissions, helper.PermRoleAssign),
			deps.UserService.AssignRole,
		)
	}

	// EVENT & SESSION MANAGEMENT
	if deps.EventService != nil && deps.SessionService != nil {
		requireAuth := middleware.RequireAuth(deps.JWT)

		// Katalog publik
		api.Get("/events", deps.EventService.List)
		api.Get("/events/:id", deps.EventService.GetByID)

		events := api.Group("/events", requireAuth)
		events.Post("", middleware.RequireJSON,
			middleware.RequirePermission(deps.Permissions, helper.PermEventCreate),
			deps.EventService.Create,
		)
		events.Put("/:id", middleware.RequireJSON,
			middleware.RequirePermission(deps.Permissions, helper.PermEventUpdateAny),
			deps.EventService.Replace,
		)
		events.Patch("/:id", middleware.RequireJSON,
			middleware.RequirePermission(deps.Permissions, helper.PermEventUpdateAny),
			deps.EventService.Patch,
		)
		events.Delete("/:id",
			middleware.RequirePermission(deps.Permissions, helper.PermEventDelete),
			deps.EventService.Delete,
		)
		events.Post("/:id/sessions", middleware.RequireJSON,
			middleware.RequirePermission(deps.Permissions, helper.PermEventCreate),
			deps.SessionService.CreateForEvent,
		)

		api.Patch("/sessions/:id", requireAuth, middleware.RequireJSON,
			middleware.RequirePermission(deps.Permissions, helper.PermEventUpdateAny),
			deps.SessionService.Patch,
		)
		api.Delete("/sessions/:id", requireAuth,
			middleware.RequirePermission(deps.Permissions, helper.PermEventDelete),
			deps.SessionService.Delete,
		)
	}

	// REGISTRATIONS, TICKETS, CHECK-IN & PARTICIPANTS
	if deps.RegistrationService != nil {
		requireAuth := middleware.RequireAuth(deps.JWT)

		api.Post("/sessions/:id/register", requireAuth, deps.RegistrationService.RegisterSession)
		api.Get("/sessions/:id/participants", requireAuth, middleware.RequirePermission(deps.Permissions, helper.PermRegistrationList), deps.RegistrationService.ListParticipants)

		registrations := api.Group("/registrations", requireAuth)
		registrations.Get("/mine", deps.RegistrationService.ListMine)
		registrations.Get("/:id", deps.RegistrationService.GetByID)
		registrations.Post("/:id/move", middleware.RequireJSON, deps.RegistrationService.MoveSession)
		registrations.Delete("/:id", deps.RegistrationService.Cancel)

		api.Post("/checkin", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermRegistrationIn), deps.RegistrationService.CheckIn)
	}
}

func healthCheck(pool *pgxpool.Pool, mongo MongoPinger) fiber.Handler {
	return func(c *fiber.Ctx) error {
		ctx, cancel := context.WithTimeout(c.UserContext(), 2*time.Second)
		defer cancel()

		if err := pool.Ping(ctx); err != nil {
			// ERR 503 - Service Unavailable
			return helper.ErrServiceUnavailable("database can't be reached")
		}

		if mongo == nil {
			return helper.ErrServiceUnavailable("database can't be reached")
		}
		if err := mongo.Ping(ctx); err != nil {
			return helper.ErrServiceUnavailable("database can't be reached")
		}

		return helper.Success(c, "server and database is OK!", nil)
	}
}
