package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"sync"
	"testing"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/service"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/helper"
	"github.com/hibiken/asynq"
)

var (
	_ repository.UserRepository         = (*fakePhase5WorkerUserRepo)(nil)
	_ repository.RegistrationRepository = (*fakePhase5WorkerRegRepo)(nil)
	_ repository.NotificationRepository = (*fakePhase5WorkerNotifRepo)(nil)
	_ service.Mailer                    = (*fakePhase5Mailer)(nil)
)

type fakePhase5WorkerTxRunner struct {
	notifRepo *fakePhase5WorkerNotifRepo
}

func (f *fakePhase5WorkerTxRunner) WithTxOnce(_ context.Context, fn func(tx repository.DBTX) error) error {
	var staged map[int64]model.Notification
	if f.notifRepo != nil {
		f.notifRepo.mu.Lock()
		staged = make(map[int64]model.Notification, len(f.notifRepo.byOutbox))
		for k, v := range f.notifRepo.byOutbox {
			staged[k] = v
		}
		f.notifRepo.mu.Unlock()
	}

	if err := fn(nil); err != nil {
		// Simulasikan rollback SQL saat pengiriman di dalam WithTxOnce gagal.
		if f.notifRepo != nil {
			f.notifRepo.mu.Lock()
			f.notifRepo.byOutbox = staged
			f.notifRepo.mu.Unlock()
		}
		return err
	}
	return nil
}

type fakePhase5WorkerUserRepo struct {
	repository.UserRepository
	mu      sync.Mutex
	users   map[int]model.User
	findErr error
}

func (f *fakePhase5WorkerUserRepo) FindByID(_ context.Context, id int) (model.User, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.findErr != nil {
		return model.User{}, f.findErr
	}
	u, ok := f.users[id]
	if !ok {
		return model.User{}, repository.ErrNotFound
	}
	return u, nil
}

type fakePhase5WorkerRegRepo struct {
	repository.RegistrationRepository
	mu      sync.Mutex
	details map[int]model.RegistrationDetail
	findErr error
}

func (f *fakePhase5WorkerRegRepo) FindDetailByID(_ context.Context, id int) (model.RegistrationDetail, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.findErr != nil {
		return model.RegistrationDetail{}, f.findErr
	}
	d, ok := f.details[id]
	if !ok {
		return model.RegistrationDetail{}, repository.ErrNotFound
	}
	return d, nil
}

type fakePhase5WorkerNotifRepo struct {
	repository.NotificationRepository
	mu       sync.Mutex
	byOutbox map[int64]model.Notification
	claimErr error
}

func (f *fakePhase5WorkerNotifRepo) WithTx(_ repository.DBTX) repository.NotificationRepository {
	return f
}

func (f *fakePhase5WorkerNotifRepo) Claim(_ context.Context, n model.Notification) (bool, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.claimErr != nil {
		return false, f.claimErr
	}
	if f.byOutbox == nil {
		f.byOutbox = make(map[int64]model.Notification)
	}
	if _, exists := f.byOutbox[n.OutboxID]; exists {
		return false, nil
	}
	n.ID = int64(len(f.byOutbox) + 1)
	n.SentAt = time.Now().UTC()
	f.byOutbox[n.OutboxID] = n
	return true, nil
}

type fakePhase5Mailer struct {
	mu      sync.Mutex
	sent    []model.NotificationMessage
	sendErr error
}

func (f *fakePhase5Mailer) Send(_ context.Context, msg model.NotificationMessage) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.sendErr != nil {
		return f.sendErr
	}
	f.sent = append(f.sent, msg)
	return nil
}

func makeJobTask(t *testing.T, job model.NotificationJob) *asynq.Task {
	t.Helper()
	b, err := json.Marshal(job)
	if err != nil {
		t.Fatalf("marshal job: %v", err)
	}
	return asynq.NewTask(job.EventType, b)
}

func TestNotificationWorker_HandleSend(t *testing.T) {
	start := time.Date(2026, 12, 12, 8, 0, 0, 0, time.UTC)
	validPayload, _ := json.Marshal(model.RegistrationOutboxPayload{
		RegistrationID: 55,
		UserID:         7,
		Username:       "budi",
		Email:          "budi@example.com",
		SessionID:      3,
		SessionName:    "Sesi Utama",
		EventTitle:     "Tech Conf",
		EventVenue:     "Aula",
		StartTime:      &start,
		TicketCode:     "TCK-99887766",
	})

	t.Run("klasifikasi SkipRetry untuk kegagalan permanen", func(t *testing.T) {
		cases := []struct {
			name string
			task *asynq.Task
			user *fakePhase5WorkerUserRepo
			mail *fakePhase5Mailer
		}{
			{
				name: "JSON job rusak",
				task: asynq.NewTask(model.OutboxEventTicketSend, []byte(`{bad-json`)),
				user: &fakePhase5WorkerUserRepo{},
				mail: &fakePhase5Mailer{},
			},
			{
				name: "event type tidak dikenal",
				task: makeJobTask(t, model.NotificationJob{OutboxID: 1, EventType: "event.unknown", Payload: validPayload}),
				user: &fakePhase5WorkerUserRepo{users: map[int]model.User{7: {ID: 7, Username: "budi", Email: "budi@example.com", IsActive: true}}},
				mail: &fakePhase5Mailer{},
			},
			{
				name: "user tidak ditemukan",
				task: makeJobTask(t, model.NotificationJob{OutboxID: 2, EventType: model.OutboxEventTicketSend, Payload: validPayload}),
				user: &fakePhase5WorkerUserRepo{users: map[int]model.User{}},
				mail: &fakePhase5Mailer{},
			},
			{
				name: "user nonaktif",
				task: makeJobTask(t, model.NotificationJob{OutboxID: 3, EventType: model.OutboxEventTicketSend, Payload: validPayload}),
				user: &fakePhase5WorkerUserRepo{users: map[int]model.User{7: {ID: 7, Email: "budi@example.com", IsActive: false}}},
				mail: &fakePhase5Mailer{},
			},
			{
				name: "ErrPermanentDelivery dari mailer",
				task: makeJobTask(t, model.NotificationJob{OutboxID: 4, EventType: model.OutboxEventTicketSend, Payload: validPayload}),
				user: &fakePhase5WorkerUserRepo{users: map[int]model.User{7: {ID: 7, Username: "budi", Email: "budi@bad.invalid", IsActive: true}}},
				mail: &fakePhase5Mailer{sendErr: fmt.Errorf("%w: invalid domain", helper.ErrPermanentDelivery)},
			},
		}

		for _, tc := range cases {
			t.Run(tc.name, func(t *testing.T) {
				notifRepo := &fakePhase5WorkerNotifRepo{byOutbox: make(map[int64]model.Notification)}
				worker := service.NewNotificationWorker(
					&fakePhase5WorkerTxRunner{notifRepo: notifRepo},
					tc.user,
					&fakePhase5WorkerRegRepo{},
					notifRepo,
					tc.mail,
					discardLogger(),
				)

				err := worker.HandleSend(context.Background(), tc.task)
				if !errors.Is(err, asynq.SkipRetry) {
					t.Fatalf("err = %v, want wrapped asynq.SkipRetry", err)
				}
				if len(notifRepo.byOutbox) != 0 {
					t.Fatalf("expected claim rolled back / never committed, got %d rows", len(notifRepo.byOutbox))
				}
			})
		}
	})

	t.Run("error sementara memicu retry dan rollback claim", func(t *testing.T) {
		notifRepo := &fakePhase5WorkerNotifRepo{byOutbox: make(map[int64]model.Notification)}
		userRepo := &fakePhase5WorkerUserRepo{users: map[int]model.User{
			7: {ID: 7, Username: "budi", Email: "budi@example.com", IsActive: true},
		}}
		mailer := &fakePhase5Mailer{sendErr: errors.New("smtp timeout")}
		worker := service.NewNotificationWorker(
			&fakePhase5WorkerTxRunner{notifRepo: notifRepo},
			userRepo,
			&fakePhase5WorkerRegRepo{},
			notifRepo,
			mailer,
			discardLogger(),
		)

		task := makeJobTask(t, model.NotificationJob{OutboxID: 10, EventType: model.OutboxEventTicketSend, Payload: validPayload})
		err := worker.HandleSend(context.Background(), task)
		if err == nil {
			t.Fatalf("expected transient error, got nil")
		}
		if errors.Is(err, asynq.SkipRetry) {
			t.Fatalf("transient error must NOT wrap asynq.SkipRetry")
		}
		if len(notifRepo.byOutbox) != 0 {
			t.Fatalf("claim must roll back on transient send failure, got %d rows", len(notifRepo.byOutbox))
		}

		// Simulasikan retry berikutnya saat mailer sudah pulih -> harus berhasil terkirim.
		mailer.sendErr = nil
		if err := worker.HandleSend(context.Background(), task); err != nil {
			t.Fatalf("retry HandleSend failed: %v", err)
		}
		if len(mailer.sent) != 1 || len(notifRepo.byOutbox) != 1 {
			t.Fatalf("expected 1 sent & 1 claimed after retry, got sent=%d claimed=%d", len(mailer.sent), len(notifRepo.byOutbox))
		}
	})

	t.Run("idempotency menolak pengiriman ganda untuk outbox_id yang sama", func(t *testing.T) {
		notifRepo := &fakePhase5WorkerNotifRepo{byOutbox: make(map[int64]model.Notification)}
		userRepo := &fakePhase5WorkerUserRepo{users: map[int]model.User{
			7: {ID: 7, Username: "budi", Email: "budi@example.com", IsActive: true},
		}}
		mailer := &fakePhase5Mailer{}
		worker := service.NewNotificationWorker(
			&fakePhase5WorkerTxRunner{notifRepo: notifRepo},
			userRepo,
			&fakePhase5WorkerRegRepo{},
			notifRepo,
			mailer,
			discardLogger(),
		)

		task := makeJobTask(t, model.NotificationJob{OutboxID: 20, EventType: model.OutboxEventTicketSend, Payload: validPayload})
		if err := worker.HandleSend(context.Background(), task); err != nil {
			t.Fatalf("first delivery error: %v", err)
		}
		if err := worker.HandleSend(context.Background(), task); err != nil {
			t.Fatalf("duplicate delivery error: %v", err)
		}

		if len(mailer.sent) != 1 {
			t.Fatalf("mailer.sent = %d, want 1 (duplikat harus di-skip)", len(mailer.sent))
		}
	})

	t.Run("reminder.h1 dibuang senyap jika pendaftaran sudah batal atau pindah sesi", func(t *testing.T) {
		for _, tc := range []struct {
			name   string
			detail model.RegistrationDetail
		}{
			{
				name:   "status cancelled",
				detail: model.RegistrationDetail{Registration: model.Registration{ID: 55, UserID: 7, SessionID: 3, Status: model.RegistrationStatusCancelled}},
			},
			{
				name:   "pindah ke sesi lain",
				detail: model.RegistrationDetail{Registration: model.Registration{ID: 55, UserID: 7, SessionID: 9, Status: model.RegistrationStatusActive}},
			},
		} {
			t.Run(tc.name, func(t *testing.T) {
				notifRepo := &fakePhase5WorkerNotifRepo{byOutbox: make(map[int64]model.Notification)}
				userRepo := &fakePhase5WorkerUserRepo{users: map[int]model.User{
					7: {ID: 7, Username: "budi", Email: "budi@example.com", IsActive: true},
				}}
				regRepo := &fakePhase5WorkerRegRepo{details: map[int]model.RegistrationDetail{55: tc.detail}}
				mailer := &fakePhase5Mailer{}
				worker := service.NewNotificationWorker(
					&fakePhase5WorkerTxRunner{notifRepo: notifRepo},
					userRepo,
					regRepo,
					notifRepo,
					mailer,
					discardLogger(),
				)

				task := makeJobTask(t, model.NotificationJob{OutboxID: 30, EventType: model.OutboxEventReminderH1, Payload: validPayload})
				if err := worker.HandleSend(context.Background(), task); err != nil {
					t.Fatalf("stale reminder should return nil, got: %v", err)
				}
				if len(mailer.sent) != 0 || len(notifRepo.byOutbox) != 0 {
					t.Fatalf("stale reminder must not claim or send email")
				}
			})
		}
	})
}
