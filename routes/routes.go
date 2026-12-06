package routes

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

	// USER MANAGEMENT
	RegisterUserRoutes(api, deps)

	// EVENT & SESSION MANAGEMENT
	RegisterEventRoutes(api, deps)

	// NOTIFICATIONS & QUEUE MONITORING
	RegisterNotificationRoutes(api, deps)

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
	// FEEDBACK & MONGODB ANALYTICS
	if deps.FeedbackService != nil {
		requireAuth := middleware.RequireAuth(deps.JWT)

		api.Get("/sessions/:id/feedback", deps.FeedbackService.ListBySession)
		api.Post("/sessions/:id/feedback", requireAuth, middleware.RequireJSON, deps.FeedbackService.Create)

		feedback := api.Group("/feedback")
		feedback.Get("/stats", deps.FeedbackService.GetStats)
		feedback.Patch("/:id", requireAuth, middleware.RequireJSON, deps.FeedbackService.Update)
		feedback.Delete("/:id", requireAuth, deps.FeedbackService.Delete)
		feedback.Post("/:id/replies", requireAuth, middleware.RequireJSON, middleware.RequirePermission(deps.Permissions, helper.PermFeedbackReply), deps.FeedbackService.AddReply)
		feedback.Post("/:id/helpful", requireAuth, deps.FeedbackService.VoteHelpful)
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
