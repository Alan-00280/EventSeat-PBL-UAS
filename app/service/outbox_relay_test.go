package service_test

import (
	"context"
	"encoding/json"
	"errors"
	"io"
	"log/slog"
	"slices"
	"strings"
	"sync"
	"testing"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/service"
	"github.com/hibiken/asynq"
)

var (
	_ repository.TxRunner         = (*fakePhase5TxRunner)(nil)
	_ repository.OutboxRepository = (*fakePhase5OutboxRepo)(nil)
	_ service.TaskEnqueuer        = (*fakeTaskEnqueuer)(nil)
)

type fakePhase5TxRunner struct{}

func (f *fakePhase5TxRunner) WithTxOnce(_ context.Context, fn func(tx repository.DBTX) error) error {
	return fn(nil)
}

type fakePhase5OutboxRepo struct {
	repository.OutboxRepository
	mu            sync.Mutex
	events        []model.OutboxEvent
	markedBatches [][]int64
	stats         model.OutboxStats
	statsErr      error
}

func (f *fakePhase5OutboxRepo) WithTx(_ repository.DBTX) repository.OutboxRepository {
	return f
}

func (f *fakePhase5OutboxRepo) FetchPending(_ context.Context, limit int) ([]model.OutboxEvent, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var out []model.OutboxEvent
	for _, e := range f.events {
		if e.Status == "pending" {
			out = append(out, e)
			if len(out) >= limit {
				break
			}
		}
	}
	return out, nil
}

func (f *fakePhase5OutboxRepo) MarkProcessed(_ context.Context, ids []int64) error {
	f.mu.Lock()
	defer f.mu.Unlock()

	copied := slices.Clone(ids)
	f.markedBatches = append(f.markedBatches, copied)

	idSet := make(map[int64]bool, len(ids))
	for _, id := range ids {
		idSet[id] = true
	}
	for i := range f.events {
		if idSet[f.events[i].ID] {
			f.events[i].Status = "processed"
		}
	}
	return nil
}

func (f *fakePhase5OutboxRepo) Stats(_ context.Context) (model.OutboxStats, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	if f.statsErr != nil {
		return model.OutboxStats{}, f.statsErr
	}
	return f.stats, nil
}

type enqueuedCall struct {
	task *asynq.Task
	opts []asynq.Option
}

type fakeTaskEnqueuer struct {
	mu       sync.Mutex
	calls    []enqueuedCall
	errForID map[int64]error
}

func (f *fakeTaskEnqueuer) EnqueueContext(_ context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error) {
	f.mu.Lock()
	defer f.mu.Unlock()

	var job model.NotificationJob
	_ = json.Unmarshal(task.Payload(), &job)

	if f.errForID != nil {
		if err, ok := f.errForID[job.OutboxID]; ok {
			return nil, err
		}
	}

	f.calls = append(f.calls, enqueuedCall{task: task, opts: opts})
	return &asynq.TaskInfo{ID: "ok", Queue: model.QueueNotifications}, nil
}

func discardLogger() *slog.Logger {
	return slog.New(slog.NewTextHandler(io.Discard, nil))
}

func TestOutboxRelay_RelayOnce(t *testing.T) {
	t.Run("batch sukses di-enqueue dan ditandai processed", func(t *testing.T) {
		repo := &fakePhase5OutboxRepo{
			events: []model.OutboxEvent{
				{ID: 1, EventType: model.OutboxEventTicketSend, Payload: []byte(`{"user_id":1}`), Status: "pending"},
				{ID: 2, EventType: model.OutboxEventRegistrationCancelled, Payload: []byte(`{"user_id":2}`), Status: "pending"},
			},
		}
		queue := &fakeTaskEnqueuer{}
		relay := service.NewOutboxRelay(&fakePhase5TxRunner{}, repo, queue, time.Second, 50, discardLogger())

		if err := relay.RelayOnce(context.Background()); err != nil {
			t.Fatalf("RelayOnce unexpected error: %v", err)
		}

		if len(queue.calls) != 2 {
			t.Fatalf("enqueued calls = %d, want 2", len(queue.calls))
		}
		if queue.calls[0].task.Type() != model.OutboxEventTicketSend {
			t.Errorf("task[0].Type = %q, want %q", queue.calls[0].task.Type(), model.OutboxEventTicketSend)
		}

		var job model.NotificationJob
		if err := json.Unmarshal(queue.calls[0].task.Payload(), &job); err != nil {
			t.Fatalf("unmarshal job: %v", err)
		}
		if job.OutboxID != 1 {
			t.Errorf("job.OutboxID = %d, want 1", job.OutboxID)
		}

		var hasQueue, hasTaskID bool
		for _, opt := range queue.calls[0].opts {
			s := opt.String()
			if s == `Queue("notifications")` {
				hasQueue = true
			}
			if s == `TaskID("outbox-1")` {
				hasTaskID = true
			}
		}
		if !hasQueue || !hasTaskID {
			t.Errorf("expected Queue(notifications) and TaskID(outbox-1) in opts: %v", queue.calls[0].opts)
		}

		if len(repo.markedBatches) != 1 || !slices.Equal(repo.markedBatches[0], []int64{1, 2}) {
			t.Fatalf("markedBatches = %v, want [[1 2]]", repo.markedBatches)
		}
	})

	t.Run("reminder.h1 masa depan menambahkan opsi ProcessAt", func(t *testing.T) {
		futureStart := time.Now().UTC().Add(48 * time.Hour)
		payloadBytes, err := json.Marshal(model.RegistrationOutboxPayload{
			UserID:    1,
			StartTime: &futureStart,
		})
		if err != nil {
			t.Fatalf("marshal payload: %v", err)
		}

		repo := &fakePhase5OutboxRepo{
			events: []model.OutboxEvent{
				{ID: 10, EventType: model.OutboxEventReminderH1, Payload: payloadBytes, Status: "pending"},
			},
		}
		queue := &fakeTaskEnqueuer{}
		relay := service.NewOutboxRelay(&fakePhase5TxRunner{}, repo, queue, time.Second, 50, discardLogger())

		if err := relay.RelayOnce(context.Background()); err != nil {
			t.Fatalf("RelayOnce unexpected error: %v", err)
		}

		if len(queue.calls) != 1 {
			t.Fatalf("enqueued calls = %d, want 1", len(queue.calls))
		}

		hasProcessAt := false
		for _, opt := range queue.calls[0].opts {
			if strings.HasPrefix(opt.String(), "ProcessAt(") {
				hasProcessAt = true
				break
			}
		}
		if !hasProcessAt {
			t.Fatalf("expected ProcessAt option on future reminder.h1 task")
		}
	})

	t.Run("partial enqueue failure berhenti di error pertama dan hanya menandai ID yang sukses", func(t *testing.T) {
		repo := &fakePhase5OutboxRepo{
			events: []model.OutboxEvent{
				{ID: 11, EventType: model.OutboxEventTicketSend, Payload: []byte(`{"user_id":1}`), Status: "pending"},
				{ID: 12, EventType: model.OutboxEventTicketSend, Payload: []byte(`{"user_id":2}`), Status: "pending"},
				{ID: 13, EventType: model.OutboxEventTicketSend, Payload: []byte(`{"user_id":3}`), Status: "pending"},
			},
		}
		redisDownErr := errors.New("dial tcp 127.0.0.1:6379: connection refused")
		queue := &fakeTaskEnqueuer{
			errForID: map[int64]error{12: redisDownErr},
		}
		relay := service.NewOutboxRelay(&fakePhase5TxRunner{}, repo, queue, time.Second, 50, discardLogger())

		err := relay.RelayOnce(context.Background())
		if !errors.Is(err, redisDownErr) {
			t.Fatalf("RelayOnce err = %v, want wrapped %v", err, redisDownErr)
		}

		if len(queue.calls) != 1 {
			t.Fatalf("enqueued calls = %d, want 1 (harus berhenti di ID 12)", len(queue.calls))
		}
		if len(repo.markedBatches) != 1 || !slices.Equal(repo.markedBatches[0], []int64{11}) {
			t.Fatalf("markedBatches = %v, want [[11]]", repo.markedBatches)
		}
		if repo.events[1].Status != "pending" || repo.events[2].Status != "pending" {
			t.Fatalf("event 12 & 13 harus tetap pending, got %s & %s", repo.events[1].Status, repo.events[2].Status)
		}
	})

	t.Run("ErrTaskIDConflict dianggap sukses dan tetap ditandai processed", func(t *testing.T) {
		repo := &fakePhase5OutboxRepo{
			events: []model.OutboxEvent{
				{ID: 21, EventType: model.OutboxEventTicketSend, Payload: []byte(`{"user_id":1}`), Status: "pending"},
			},
		}
		queue := &fakeTaskEnqueuer{
			errForID: map[int64]error{21: asynq.ErrTaskIDConflict},
		}
		relay := service.NewOutboxRelay(&fakePhase5TxRunner{}, repo, queue, time.Second, 50, discardLogger())

		if err := relay.RelayOnce(context.Background()); err != nil {
			t.Fatalf("RelayOnce unexpected error on ErrTaskIDConflict: %v", err)
		}
		if len(repo.markedBatches) != 1 || !slices.Equal(repo.markedBatches[0], []int64{21}) {
			t.Fatalf("markedBatches = %v, want [[21]]", repo.markedBatches)
		}
	})
}
