package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/hibiken/asynq"
)

// NotificationWorker memproses task Asynq notifikasi secara idempoten dengan
// mengklaim outbox_id di PostgreSQL sebelum memanggil Mailer di dalam WithTxOnce.
type NotificationWorker struct {
	tx            *repository.TxManager
	withTxOnce    func(context.Context, func(repository.DBTX) error) error
	users         repository.UserRepository
	registrations repository.RegistrationRepository
	notifications repository.NotificationRepository
	mailer        helper.Mailer
	logger        *slog.Logger
}

func NewNotificationWorker(
	tx *repository.TxManager,
	users repository.UserRepository,
	registrations repository.RegistrationRepository,
	notifications repository.NotificationRepository,
	mailer helper.Mailer,
	logger *slog.Logger,
) *NotificationWorker {
	if logger == nil {
		logger = slog.Default()
	}

	var withTxOnce func(context.Context, func(repository.DBTX) error) error
	if tx != nil {
		withTxOnce = tx.WithTxOnce
	}

	return &NotificationWorker{
		tx:            tx,
		withTxOnce:    withTxOnce,
		users:         users,
		registrations: registrations,
		notifications: notifications,
		mailer:        mailer,
		logger:        logger,
	}
}

// HandleSend adalah handler Asynq untuk task notifikasi. Signature wajib menerima
// pointer *asynq.Task dan menggunakan fmt.Errorf("%w: ...", asynq.SkipRetry, ...)
// untuk kegagalan permanen agar terdeteksi oleh errors.Is.
func (w *NotificationWorker) HandleSend(ctx context.Context, t *asynq.Task) error {
	if t == nil {
		return fmt.Errorf("%w: task tidak boleh nil", asynq.SkipRetry)
	}
	if w.withTxOnce == nil || w.users == nil || w.notifications == nil || w.mailer == nil {
		return errors.New("notification worker belum terkonfigurasi lengkap")
	}

	var job model.NotificationJob
	if err := json.Unmarshal(t.Payload(), &job); err != nil {
		return fmt.Errorf("%w: gagal decode notification job: %v", asynq.SkipRetry, err)
	}
	if job.OutboxID <= 0 {
		return fmt.Errorf("%w: outbox_id tidak valid (%d)", asynq.SkipRetry, job.OutboxID)
	}

	var payload model.RegistrationOutboxPayload
	if err := json.Unmarshal(job.Payload, &payload); err != nil {
		return fmt.Errorf("%w: gagal decode payload outbox %d: %v", asynq.SkipRetry, job.OutboxID, err)
	}
	if payload.UserID <= 0 {
		return fmt.Errorf("%w: user_id pada payload outbox %d tidak valid", asynq.SkipRetry, job.OutboxID)
	}

	user, err := w.users.FindByID(ctx, payload.UserID)
	if err != nil {
		if errors.Is(err, repository.ErrNotFound) {
			return fmt.Errorf("%w: user %d tidak ditemukan: %v", asynq.SkipRetry, payload.UserID, err)
		}
		return err
	}
	if !user.IsActive {
		return fmt.Errorf("%w: user %d tidak aktif", asynq.SkipRetry, payload.UserID)
	}

	if job.EventType == model.OutboxEventReminderH1 {
		if w.registrations == nil {
			return errors.New("registration repository belum terkonfigurasi untuk reminder.h1")
		}
		regDetail, err := w.registrations.FindDetailByID(ctx, payload.RegistrationID)
		if err != nil {
			if errors.Is(err, repository.ErrNotFound) {
				return fmt.Errorf("%w: pendaftaran %d tidak ditemukan: %v", asynq.SkipRetry, payload.RegistrationID, err)
			}
			return err
		}
		if !ShouldSendReminder(regDetail.Status, regDetail.SessionID, payload.SessionID) {
			w.logger.Info("reminder_skipped_stale",
				slog.Int64("outbox_id", job.OutboxID),
				slog.Int("registration_id", payload.RegistrationID),
				slog.String("status", regDetail.Status),
				slog.Int("current_session_id", regDetail.SessionID),
				slog.Int("payload_session_id", payload.SessionID),
			)
			return nil
		}
	}

	msg, err := BuildNotificationMessage(job.EventType, payload, user)
	if err != nil {
		return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
	}

	alreadySent := false
	err = w.withTxOnce(ctx, func(tx repository.DBTX) error {
		claimed, err := w.notifications.WithTx(tx).Claim(ctx, model.Notification{
			OutboxID:  job.OutboxID,
			UserID:    user.ID,
			Channel:   msg.Channel,
			Recipient: msg.Recipient,
			Subject:   msg.Subject,
			Body:      msg.Body,
			Status:    "sent",
		})
		if err != nil {
			return err
		}
		if !claimed {
			alreadySent = true
			return nil
		}

		// Pengiriman dijalankan di dalam WithTxOnce: bila gagal, Claim ikut
		// ter-rollback sehingga attempt retry berikutnya tetap dapat mengirim.
		return w.mailer.Send(ctx, msg)
	})
	if err != nil {
		if errors.Is(err, helper.ErrPermanentDelivery) {
			return fmt.Errorf("%w: %v", asynq.SkipRetry, err)
		}
		return err
	}

	if alreadySent {
		w.logger.Info("notification_duplicate_skipped", slog.Int64("outbox_id", job.OutboxID))
	}

	return nil
}
