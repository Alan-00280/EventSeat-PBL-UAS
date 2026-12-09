package main

import (
	"context"
	"log/slog"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/service"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/config"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/hibiken/asynq"
	"github.com/jackc/pgx/v5/pgxpool"
)

// startWorker menyalakan OutboxRelay dan asynq.Server tanpa memasang signal
// handler sendiri sehingga main.go dapat menegakkan urutan graceful shutdown
// Modul 11: tutup HTTP -> hentikan relay -> shutdown worker -> tutup DB.
// Mengembalikan fungsi untuk menghentikan keduanya, atau nil bila gagal.
func startWorker(ctx context.Context, env *config.Env, logger *slog.Logger, pool *pgxpool.Pool) func() {
	userRepo := repository.NewUserRepository(pool)
	regRepo := repository.NewRegistrationRepository(pool)
	outboxRepo := repository.NewOutboxRepository(pool)
	notifRepo := repository.NewNotificationRepository(pool)
	txManager := repository.NewTxManager(pool)

	mailer := helper.NewLogMailer(logger, env.MailerDelay, env.MailerFailEvery)
	asynqClient := config.NewAsynqClient(env)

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
		logger.Error("gagal menyalakan asynq worker server", slog.String("error", err.Error()))
		_ = asynqClient.Close()
		return nil
	}

	relayDone := relay.Start(ctx)

	logger.Info("worker berjalan",
		slog.Int("concurrency", env.WorkerConcurrency),
		slog.Duration("relay_interval", env.RelayInterval),
		slog.Int("relay_batch", env.RelayBatch),
	)

	return func() {
		<-relayDone
		srv.Shutdown()
		if err := asynqClient.Close(); err != nil {
			logger.Warn("gagal menutup asynq client", slog.String("error", err.Error()))
		}
	}
}
