package main

import (
	"context"
	"fmt"
	"log/slog"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/service"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/config"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
)

// startWorker menyalakan OutboxRelay dan asynq.Server tanpa memasang signal
// handler sendiri sehingga main.go dapat menegakkan urutan graceful shutdown
// Modul 11: tutup HTTP -> hentikan relay -> shutdown worker -> tutup DB.
func startWorker(
	parentCtx context.Context,
	env *config.Env,
	logger *slog.Logger,
	pool *pgxpool.Pool,
	userRepo repository.UserRepository,
	regRepo repository.RegistrationRepository,
	outboxRepo repository.OutboxRepository,
	notifRepo repository.NotificationRepository,
) (func(), error) {
	txManager := repository.NewTxManager(pool)
	asynqClient := config.NewAsynqClient(env)
	mailer := service.NewLogMailer(logger, env.MailerDelay, env.MailerFailEvery)

	relay := service.NewOutboxRelay(
		txManager,
		outboxRepo,
		asynqClient,
		env.RelayInterval,
		env.RelayBatch,
		logger,
	)

	worker := service.NewNotificationWorker(
		txManager,
		userRepo,
		regRepo,
		notifRepo,
		mailer,
		logger,
	)

	mux := asynq.NewServeMux()
	mux.HandleFunc(model.OutboxEventTicketSend, worker.HandleSend)
	mux.HandleFunc(model.OutboxEventReminderH1, worker.HandleSend)
	mux.HandleFunc(model.OutboxEventRegistrationCancelled, worker.HandleSend)

	srv := config.NewWorkerServer(env, logger)
	if err := srv.Start(mux); err != nil {
		_ = asynqClient.Close()
		return nil, fmt.Errorf("menyalakan asynq worker server: %w", err)
	}

	workerCtx, cancelWorker := context.WithCancel(parentCtx)
	relayDone := relay.Start(workerCtx)

	logger.Info("BACKGROUND WORKER RUNNING",
		slog.Int("concurrency", env.WorkerConcurrency),
		slog.Duration("relay_interval", env.RelayInterval),
		slog.Int("relay_batch", env.RelayBatch),
	)

	stop := func() {
		cancelWorker()
		<-relayDone
		srv.Shutdown()
		if err := asynqClient.Close(); err != nil {
			logger.Warn("FAIL TO CLOSE ASYNQ CLIENT", slog.String("error", err.Error()))
		}
	}

	return stop, nil
}
