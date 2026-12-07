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
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/route"
	"github.com/gofiber/fiber/v2"
	"github.com/jackc/pgx/v5/pgxpool"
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
	env, err := config.LoadEnv()
	if err != nil {
		fmt.Fprintf(os.Stderr, "konfigurasi environment tidak valid: %v\n", err)
		os.Exit(1)
	}

	logger := config.NewLogger(env.AppEnv)

	// Satu program, tiga cara menjalankan (Modul 11):
	//   go run . -role=api     hanya melayani HTTP
	//   go run . -role=worker  hanya relay outbox dan worker queue
	//   go run . -role=all     keduanya dalam satu proses
	defaultRole := strings.TrimSpace(os.Getenv("APP_ROLE"))
	if defaultRole == "" {
		defaultRole = "all"
	}
	roleFlag := flag.String("role", defaultRole, "api | worker | all")
	flag.Parse()

	role := strings.ToLower(strings.TrimSpace(*roleFlag))
	runAPI := role == "api" || role == "all"
	runWorker := role == "worker" || role == "all"
	if !runAPI && !runWorker {
		logger.Error("role tidak dikenal", slog.String("role", role))
		os.Exit(1)
	}

	pool, err := database.NewPostgresPool(env)
	if err != nil {
		logger.Error("gagal terhubung ke PostgreSQL", slog.String("error", err.Error()))
		os.Exit(1)
	}
	defer pool.Close()

	// ctx dibatalkan ketika Ctrl+C ditekan atau sistem mengirim SIGTERM.
	ctx, stop := signal.NotifyContext(context.Background(), os.Interrupt, syscall.SIGTERM)
	defer stop()

	var app *fiber.App
	if runAPI {
		app = startAPI(env, logger, pool)
		if app == nil {
			os.Exit(1)
		}
	}

	var stopWorker func()
	if runWorker {
		stopWorker = startWorker(ctx, env, logger, pool)
		if stopWorker == nil {
			if app != nil {
				_ = app.ShutdownWithTimeout(5 * time.Second)
			}
			os.Exit(1)
		}
	}

	logger.Info("aplikasi berjalan", slog.String("role", role))
	<-ctx.Done()

	// Urutan berhenti: pintu masuk ditutup lebih dulu (HTTP), baru kemudian worker.
	if app != nil {
		if err := app.ShutdownWithTimeout(10 * time.Second); err != nil {
			logger.Error("shutdown HTTP tidak rapi", slog.String("error", err.Error()))
		}
	}
	if stopWorker != nil {
		stopWorker()
	}

	logger.Info("aplikasi berhenti dengan rapi", slog.String("role", role))
}

// startAPI menyiapkan seluruh kebutuhan HTTP. Mengembalikan nil bila gagal.
func startAPI(env *config.Env, logger *slog.Logger, pool *pgxpool.Pool) *fiber.App {
	mongoConn, err := database.NewMongoDatabase(env)
	if err != nil {
		logger.Error("gagal terhubung ke MongoDB", slog.String("error", err.Error()))
		return nil
	}
	mongoDB := mongoConn.Database
	logger.Info("berhasil koneksi ke database MongoDB", slog.String("db", env.MongoDBName))

	passwordCommonPath, err := filepath.Abs("./files/common_password.txt")
	if err != nil {
		logger.Error("gagal menentukan path password umum", slog.String("error", err.Error()))
		disconnectMongo(mongoConn.Client)
		return nil
	}

	passwordCommonSet, err := helper.NewPasswordCommonSet(passwordCommonPath)
	if err != nil {
		logger.Error("gagal memuat password umum", slog.String("error", err.Error()))
		disconnectMongo(mongoConn.Client)
		return nil
	}

	jwtManager := helper.NewJWTManager(env.JWTSecret, env.JWTIssuer, env.JWTAccessTTL)
	appValidator := helper.NewValidator(passwordCommonSet)
	permissionSet := buildPermissionSet()

	userRepo := repository.NewUserRepository(pool)
	authRepo := repository.NewAuthRepo(pool)
	eventRepo := repository.NewEventRepository(pool)
	sessionRepo := repository.NewSessionRepository(pool)
	registrationRepo := repository.NewRegistrationRepository(pool)
	outboxRepo := repository.NewOutboxRepository(pool)
	notificationRepo := repository.NewNotificationRepository(pool)

	feedbackRepo := repository.NewFeedbackRepository(mongoDB)
	activityLogRepo := repository.NewActivityLogRepository(mongoDB)
	indexCtx, indexCancel := context.WithTimeout(context.Background(), 10*time.Second)
	err = feedbackRepo.EnsureIndexes(indexCtx)
	if err == nil {
		err = activityLogRepo.EnsureIndexes(indexCtx)
	}
	indexCancel()
	if err != nil {
		logger.Error("gagal membuat index MongoDB", slog.String("error", err.Error()))
		disconnectMongo(mongoConn.Client)
		return nil
	}

	// asynq.NewInspector bersifat lazy (tidak menyentuh Redis saat startup),
	// sehingga API tetap dapat menyala meski Redis sedang mati.
	inspector := config.NewAsynqInspector(env)

	app := config.NewApp(env, logger, route.Dependencies{
		Pool:                pool,
		Mongo:               mongoConn,
		JWT:                 jwtManager,
		Permissions:         permissionSet,
		EnableSwagger:       env.SwaggerEnabled,
		AuthService:         service.NewAuthService(userRepo, authRepo, jwtManager, env.JWTRefreshTTL, appValidator, permissionSet, activityLogRepo),
		UserService:         service.NewUserService(userRepo, permissionSet, appValidator),
		EventService:        service.NewEventService(eventRepo, sessionRepo, appValidator),
		SessionService:      service.NewSessionService(sessionRepo, eventRepo, appValidator),
		RegistrationService: service.NewRegistrationService(registrationRepo, permissionSet, appValidator, activityLogRepo),
		FeedbackService:     service.NewFeedbackService(feedbackRepo, registrationRepo, permissionSet, appValidator),
		NotificationService: service.NewNotificationService(notificationRepo, outboxRepo, inspector),
	})

	// Sumber daya milik API ditutup setelah server HTTP berhenti.
	app.Hooks().OnShutdown(func() error {
		ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		if err := inspector.Close(); err != nil {
			logger.Warn("gagal menutup asynq inspector", slog.String("error", err.Error()))
		}
		return mongoConn.Client.Disconnect(ctx)
	})

	go func() {
		if err := app.Listen(":" + env.AppPort); err != nil {
			logger.Error("server berhenti", slog.String("error", err.Error()))
			os.Exit(1)
		}
	}()
	logger.Info("HTTP berjalan", slog.String("port", env.AppPort))

	return app
}

func disconnectMongo(client interface{ Disconnect(context.Context) error }) {
	if client == nil {
		return
	}
	ctx, cancel := context.WithTimeout(context.Background(), 5*time.Second)
	defer cancel()
	_ = client.Disconnect(ctx)
}

func buildPermissionSet() *helper.PermissionSet {
	return helper.NewPermissionSet(map[string][]string{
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
}
