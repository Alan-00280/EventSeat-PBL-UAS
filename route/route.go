package route

import (
	"context"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/service"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/middleware"
	"github.com/gofiber/fiber/v2"
	"github.com/gofiber/swagger"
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
	EnableSwagger       bool
	AuthService         *service.AuthService
	UserService         *service.UserService
	EventService        *service.EventService
	SessionService      *service.SessionService
	RegistrationService *service.RegistrationService
	FeedbackService     *service.FeedbackService
	NotificationService *service.NotificationService
}

func Register(app *fiber.App, deps Dependencies) {
	if deps.EnableSwagger {
		app.Get("/swagger/*", swagger.HandlerDefault)
	}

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

	// USER MANAGEMENT (/api/v1/users)
	// RequireAuth selalu dipasang sebelum RequirePermission sesuai standar Modul 6.
	if deps.UserService != nil {
		users := api.Group("/users", middleware.RequireAuth(deps.JWT))
		users.Get("/", middleware.RequirePermission(deps.Permissions, helper.PermUserList), deps.UserService.ListUsers)
		// Hanya RequireAuth di route: ownership check atau bypass permission (user:read:any) ditegakkan di service.
		users.Get("/:id", deps.UserService.GetUserByID)
		// Hanya RequireAuth di route: ownership check atau bypass permission (user:update:any) ditegakkan di service.
		users.Patch("/:id", middleware.RequireJSON, deps.UserService.PatchUser)
		users.Delete("/:id", middleware.RequirePermission(deps.Permissions, helper.PermUserDelete), deps.UserService.DeleteUser)
		users.Patch("/:id/role", middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermRoleAssign), deps.UserService.AssignRole)
	}

	// EVENT & SESSION MANAGEMENT (/api/v1/events, /api/v1/sessions)
	requireAuth := middleware.RequireAuth(deps.JWT)
	if deps.EventService != nil {
		api.Get("/events", deps.EventService.ListEvents)
		api.Get("/events/:id", deps.EventService.GetEventByID)

		api.Post("/events", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermEventCreate), deps.EventService.CreateEvent)
		api.Put("/events/:id", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermEventUpdateAny), deps.EventService.ReplaceEvent)
		api.Patch("/events/:id", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermEventUpdateAny), deps.EventService.PatchEvent)
		api.Delete("/events/:id", requireAuth, middleware.RequirePermission(deps.Permissions, helper.PermEventDelete), deps.EventService.DeleteEvent)
	}
	if deps.SessionService != nil {
		api.Post("/events/:id/sessions", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermEventCreate), deps.SessionService.CreateSession)
		api.Patch("/sessions/:id", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermEventUpdateAny), deps.SessionService.PatchSession)
		api.Delete("/sessions/:id", requireAuth, middleware.RequirePermission(deps.Permissions, helper.PermEventDelete), deps.SessionService.DeleteSession)
	}

	// REGISTRATIONS, TICKETS, CHECK-IN & PARTICIPANTS
	if deps.RegistrationService != nil {
		api.Post("/sessions/:id/register", requireAuth, deps.RegistrationService.RegisterSession)
		api.Get("/sessions/:id/participants", requireAuth, middleware.RequirePermission(deps.Permissions, helper.PermRegistrationList), deps.RegistrationService.ListParticipants)

		registrations := api.Group("/registrations", requireAuth)
		registrations.Get("/mine", deps.RegistrationService.ListMine)
		registrations.Get("/:id", deps.RegistrationService.GetByID)
		registrations.Post("/:id/move", middleware.RequireJSON, deps.RegistrationService.MoveSession)
		registrations.Delete("/:id", deps.RegistrationService.Cancel)

		api.Post("/checkin", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermRegistrationIn), deps.RegistrationService.CheckIn)
	}

	// FEEDBACK & MONGODB ANALYTICS
	if deps.FeedbackService != nil {
		api.Get("/sessions/:id/feedback", deps.FeedbackService.ListBySession)
		api.Post("/sessions/:id/feedback", requireAuth, middleware.RequireJSON, deps.FeedbackService.Create)

		feedback := api.Group("/feedback")
		feedback.Get("/stats", deps.FeedbackService.GetStats)
		feedback.Patch("/:id", requireAuth, middleware.RequireJSON, deps.FeedbackService.Update)
		feedback.Delete("/:id", requireAuth, deps.FeedbackService.Delete)
		feedback.Post("/:id/replies", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermFeedbackReply), deps.FeedbackService.AddReply)
		feedback.Post("/:id/helpful", requireAuth, deps.FeedbackService.VoteHelpful)
	}

	// NOTIFICATIONS & QUEUE MONITORING
	if deps.NotificationService != nil {
		api.Get("/notifications/mine", requireAuth, deps.NotificationService.ListMine)
		api.Get(
			"/admin/queue",
			requireAuth,
			middleware.RequirePermission(deps.Permissions, helper.PermQueueMonitor),
			deps.NotificationService.GetQueueStatus,
		)
	}
}

// healthCheck godoc
//
// @Summary      Cek kesehatan server dan database
// @Description  Memverifikasi konektivitas PostgreSQL dan MongoDB
// @Tags         system
// @Produce      json
// @Success      200  {object}  model.WebResponse
// @Failure      503  {object}  model.ErrorResponse  "SERVICE_UNAVAILABLE"
// @Router       /health [get]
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
