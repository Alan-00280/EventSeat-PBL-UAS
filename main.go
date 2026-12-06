package main

import (
	"context"
	"flag"
	"fmt"
	"log/slog"
	"os"
	"os/signal"
	"path/filepath"
	"strings"
	"syscall"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/service"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/config"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/database"
	_ "github.com/Alan-00280/EventSeat-PBL-UAS.git/docs"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/routes"
	"github.com/gofiber/fiber/v2"
	"github.com/hibiken/asynq"
	"go.mongodb.org/mongo-driver/v2/mongo"
)

// @title                       EventSeat REST API
// @version                     1.0
// @description                 Sistem Manajemen Pendaftaran Acara Kampus, Tiket Konkuren & Background Job
// @BasePath                    /api/v1
// @securityDefinitions.apikey  BearerAuth
// @in                          header
// @name                        Authorization
// @description                 Isi dengan: Bearer <access_token>
func main() {
	roleFlag := flag.String("role", "all", "peran proses: api, worker, atau all")
	flag.Parse()

	role := strings.ToLower(strings.TrimSpace(*roleFlag))
	if role != "api" && role != "worker" && role != "all" {
		fmt.Fprintf(os.Stderr, "flag -role tidak valid: %q (gunakan: api, worker, atau all)\n", *roleFlag)
		os.Exit(1)
	}

	runAPI := role == "api" || role == "all"
	runWorker := role == "worker" || role == "all"

	// LOAD ENV
	env, err := config.LoadEnv()
	if err != nil {
		fmt.Printf("Something Wrong When Loading Environment Variable: %s\n", err.Error())
		os.Exit(1)
	}

	// LOGGER CONFIG
	logger := config.NewLogger(env.AppEnv)
	logger.Info("STARTING PROCESS", slog.String("role", role))

	// DB POOL (PostgreSQL dipakai oleh mode api maupun worker)
	pool, err := database.NewPostgresPool(env)
	if err != nil {
		fmt.Printf("CAN'T CREATE DB POOL: %v", err)
		os.Exit(1)
	}
	defer pool.Close()

	// REPOSITORY BERSAMA
	userRepo := repository.NewUserRepository(pool)
	registrationRepo := repository.NewRegistrationRepository(pool)
	outboxRepo := repository.NewOutboxRepository(pool)
	notificationRepo := repository.NewNotificationRepository(pool)

	var (
		app         *fiber.App
		mongoClient *mongo.Client
		inspector   *asynq.Inspector
		stopWorker  func()
	)

	if runAPI {
		mongoConn, err := database.NewMongoDatabase(env)
		if err != nil {
			logger.Error("gagal terhubung ke MongoDB", slog.String("error", err.Error()))
			os.Exit(1)
		}
		mongoDB := mongoConn.Database
		mongoClient = mongoConn.Client
		logger.Info("berhasil koneksi ke database MongoDB", slog.Any("MONGO_DB", env.MongoDBName))

		// JWT MANAGER
		jwtManager := helper.NewJWTManager(
			env.JWTSecret,
			env.JWTIssuer,
			env.JWTAccessTTL,
		)

		// COMMON PASSWORD
		passwordCommonPath, err := filepath.Abs("./files/common_password.txt")
		if err != nil {
			logger.Error("gagal memuat password umum", slog.String("error", err.Error()))
			os.Exit(1)
		}

		passwordCommonSet, err := helper.NewPasswordCommonSet(passwordCommonPath)
		if err != nil {
			logger.Error("gagal memuat password umum", slog.String("error", err.Error()))
			os.Exit(1)
		}
		logger.Info("Loaded Password Common Set", slog.Any("Loaded From", passwordCommonPath))

		// APP VALIDATOR
		appValidator := helper.NewValidator(passwordCommonSet)

		// RBAC PERMISSION SET
		permissionSet := helper.NewPermissionSet(map[string][]string{
			helper.RoleAdmin: {
				helper.PermUserList,
				helper.PermUserReadAny,
				helper.PermUserUpdateAny,
				helper.PermUserDelete,
				helper.PermRoleAssign,
				helper.PermEventCreate,
				helper.PermEventUpdateAny,
				helper.PermEventDelete,
				helper.PermRegistrationList,
				helper.PermRegistrationRead,
				helper.PermRegistrationIn,
				helper.PermFeedbackReply,
				helper.PermFeedbackModerate,
				helper.PermQueueMonitor,
			},
			helper.RoleStaff: {
				helper.PermEventCreate,
				helper.PermEventUpdateAny,
				helper.PermRegistrationList,
				helper.PermRegistrationRead,
				helper.PermRegistrationIn,
				helper.PermFeedbackReply,
			},
		})

		// REPO & SERVICES
		authRepo := repository.NewAuthRepo(pool)
		authService := service.NewAuthService(
			userRepo,
			authRepo,
			jwtManager,
			env.JWTRefreshTTL,
			appValidator,
			permissionSet,
		)

		registrationService := service.NewRegistrationService(
			registrationRepo,
			permissionSet,
			appValidator,
		)

		feedbackRepo := repository.NewFeedbackRepository(mongoDB)
		indexCtx, indexCancel := context.WithTimeout(context.Background(), 10*time.Second)
		err = feedbackRepo.EnsureIndexes(indexCtx)
		indexCancel()
		if err != nil {
			logger.Error("gagal membuat index MongoDB feedbacks", slog.String("error", err.Error()))
			os.Exit(1)
		}

		feedbackService := service.NewFeedbackService(
			feedbackRepo,
			registrationRepo,
			permissionSet,
			appValidator,
		)

		userService := service.NewUserService(
			userRepo,
			permissionSet,
			appValidator,
		)

		eventRepo := repository.NewEventRepository(pool)
		sessionRepo := repository.NewSessionRepository(pool)

		eventService := service.NewEventService(
			eventRepo,
			sessionRepo,
			appValidator,
		)

		sessionService := service.NewSessionService(
			sessionRepo,
			eventRepo,
			appValidator,
		)

		// asynq.NewInspector bersifat lazy (tidak menyentuh Redis saat startup),
		// sehingga API tetap dapat menyala meski Redis sedang mati.
		inspector = config.NewAsynqInspector(env)
		notificationService := service.NewNotificationService(
			notificationRepo,
			outboxRepo,
			inspector,
		)

		// APP
		deps := routes.Dependencies{
			Pool:                pool,
			Mongo:               mongoConn,
			JWT:                 jwtManager,
			Permissions:         permissionSet,
			EnableSwagger:       env.SwaggerEnabled,
			AuthService:         authService,
			UserService:         userService,
			EventService:        eventService,
			SessionService:      sessionService,
			RegistrationService: registrationService,
			FeedbackService:     feedbackService,
			NotificationService: notificationService,
		}

		app = config.NewFiberApp(env, logger, deps)
		port := env.AppPort

		go func() {
			if err := app.Listen(":" + port); err != nil {
				logger.Error("SERVER STOPPED", slog.String("error", err.Error()))
				os.Exit(1)
			}
		}()
		logger.Info("SERVER RUNNING", slog.String("PORT", port))
	}

	if runWorker {
		stopWorker, err = startWorker(
			context.Background(),
			env,
			logger,
			pool,
			userRepo,
			registrationRepo,
			outboxRepo,
			notificationRepo,
		)
		if err != nil {
			logger.Error("FAIL TO START WORKER", slog.String("error", err.Error()))
			if app != nil {
				shutdownCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				_ = app.ShutdownWithContext(shutdownCtx)
				cancel()
			}
			if inspector != nil {
				_ = inspector.Close()
			}
			if mongoClient != nil {
				disconnectCtx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
				_ = mongoClient.Disconnect(disconnectCtx)
				cancel()
			}
			os.Exit(1)
		}
	}

	// GRACEFUL SHUTDOWN (Urutan Modul 11: HTTP -> Worker -> Inspector/Mongo -> DB Pool)
	quit := make(chan os.Signal, 1)
	signal.Notify(quit, syscall.SIGINT, syscall.SIGTERM)
	<-quit

	logger.Info("SHUTTING DOWN...", slog.String("role", role))
	ctx, cancel := context.WithTimeout(context.Background(), 10*time.Second)
	defer cancel()

	if app != nil {
		if err := app.ShutdownWithContext(ctx); err != nil {
			logger.Error("FAIL TO SHUTDOWN SERVER", slog.String("error", err.Error()))
		}
	}

	if stopWorker != nil {
		stopWorker()
	}

	if inspector != nil {
		if err := inspector.Close(); err != nil {
			logger.Warn("FAIL TO CLOSE ASYNQ INSPECTOR", slog.String("error", err.Error()))
		}
	}

	if mongoClient != nil {
		if err := mongoClient.Disconnect(ctx); err != nil {
			logger.Error("FAIL TO DISCONNECT MONGO CLIENT", slog.String("error", err.Error()))
		}
	}

	logger.Info("SHUTDOWN COMPLETE", slog.String("role", role))
}
