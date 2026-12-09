package service

import (
	"context"
	"encoding/json"
	"errors"
	"fmt"
	"log/slog"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/repository"
	"github.com/hibiken/asynq"
)

const (
	defaultRelayInterval  = 1 * time.Second
	defaultRelayBatchSize = 100
	relayCycleTimeout     = 30 * time.Second
	reminderLeadTime      = 24 * time.Hour
)

// TaskEnqueuer mengabstraksikan pengiriman task ke Redis/Asynq agar OutboxRelay
// mudah diuji secara unit tanpa memerlukan broker Redis aktif.
type TaskEnqueuer interface {
	EnqueueContext(ctx context.Context, task *asynq.Task, opts ...asynq.Option) (*asynq.TaskInfo, error)
}

var _ TaskEnqueuer = (*asynq.Client)(nil)

// OutboxRelay mem-polling tabel outbox PostgreSQL secara berkala dengan
// FOR UPDATE SKIP LOCKED dan meneruskannya ke antrean Asynq secara idempoten.
type OutboxRelay struct {
	tx         *repository.TxManager
	withTxOnce func(context.Context, func(repository.DBTX) error) error
	outbox     repository.OutboxRepository
	queue      TaskEnqueuer
	interval   time.Duration
	batchSize  int
	logger     *slog.Logger
}

func NewOutboxRelay(
	tx *repository.TxManager,
	outbox repository.OutboxRepository,
	queue TaskEnqueuer,
	interval time.Duration,
	batchSize int,
	logger *slog.Logger,
) *OutboxRelay {
	if interval <= 0 {
		interval = defaultRelayInterval
	}
	if batchSize <= 0 {
		batchSize = defaultRelayBatchSize
	}
	if logger == nil {
		logger = slog.Default()
	}

	var withTxOnce func(context.Context, func(repository.DBTX) error) error
	if tx != nil {
		withTxOnce = tx.WithTxOnce
	}

	return &OutboxRelay{
		tx:         tx,
		withTxOnce: withTxOnce,
		outbox:     outbox,
		queue:      queue,
		interval:   interval,
		batchSize:  batchSize,
		logger:     logger,
	}
}

// Start menjalankan loop polling relay di background dan mengembalikan channel
// yang akan ditutup setelah iterasi yang sedang berjalan selesai bersih saat ctx dibatalkan.
func (r *OutboxRelay) Start(ctx context.Context) <-chan struct{} {
	done := make(chan struct{})

	go func() {
		defer close(done)

		ticker := time.NewTicker(r.interval)
		defer ticker.Stop()

		for {
			select {
			case <-ctx.Done():
				return
			case <-ticker.C:
				cycleCtx, cancel := context.WithTimeout(ctx, relayCycleTimeout)
				err := r.RelayOnce(cycleCtx)
				cancel()

				if err != nil && !errors.Is(err, context.Canceled) {
					r.logger.Warn("outbox_relay_cycle_failed", slog.String("error", err.Error()))
				}
			}
		}
	}()

	return done
}

// RelayOnce mengeksekusi satu siklus pembacaan batch outbox dan enqueue ke Asynq.
// Hanya ID yang benar-benar sukses di-enqueue yang ditandai processed; bila terjadi
// error di tengah batch, loop berhenti dan sisa baris tetap berstatus pending.
func (r *OutboxRelay) RelayOnce(ctx context.Context) error {
	if r.withTxOnce == nil || r.outbox == nil || r.queue == nil {
		return errors.New("outbox relay belum terkonfigurasi lengkap")
	}

	var partialEnqueueErr error

	txErr := r.withTxOnce(ctx, func(tx repository.DBTX) error {
		repoTx := r.outbox.WithTx(tx)

		events, err := repoTx.FetchUnpublished(ctx, r.batchSize)
		if err != nil {
			return err
		}
		if len(events) == 0 {
			return nil
		}

		processedIDs := make([]int64, 0, len(events))
		for _, e := range events {
			if err := r.publish(ctx, e); err != nil {
				partialEnqueueErr = err
				break
			}
			// ID baru dicatat SETELAH enqueue berhasil agar baris gagal tidak tertandai processed.
			processedIDs = append(processedIDs, e.ID)
		}

		if len(processedIDs) == 0 {
			return partialEnqueueErr
		}

		if err := repoTx.MarkPublished(ctx, processedIDs); err != nil {
			return err
		}

		// Tetap commit untuk item yang sudah sukses di-enqueue; partialEnqueueErr
		// tetap dikembalikan ke pemanggil setelah transaksi selesai.
		return nil
	})
	if txErr != nil {
		return txErr
	}

	return partialEnqueueErr
}

func (r *OutboxRelay) publish(ctx context.Context, e model.OutboxEvent) error {
	job := model.NotificationJob{
		OutboxID:  e.ID,
		EventType: e.EventType,
		Payload:   json.RawMessage(e.Payload),
	}

	jobBytes, err := json.Marshal(job)
	if err != nil {
		return fmt.Errorf("marshal notification job outbox %d: %w", e.ID, err)
	}

	opts := []asynq.Option{
		asynq.TaskID(fmt.Sprintf("outbox-%d", e.ID)),
		asynq.Queue(model.QueueNotifications),
		asynq.MaxRetry(5),
		asynq.Timeout(30 * time.Second),
		asynq.Retention(24 * time.Hour),
	}

	if e.EventType == model.OutboxEventReminderH1 {
		var payload model.RegistrationOutboxPayload
		if err := json.Unmarshal(e.Payload, &payload); err == nil && payload.StartTime != nil {
			processAt := payload.StartTime.Add(-reminderLeadTime)
			if processAt.After(time.Now().UTC()) {
				opts = append(opts, asynq.ProcessAt(processAt))
			}
		}
	}

	task := asynq.NewTask(e.EventType, jobBytes)
	if _, err := r.queue.EnqueueContext(ctx, task, opts...); err != nil {
		// Bila relay crash tepat setelah enqueue namun sebelum commit MarkPublished,
		// TaskID yang sama akan memicu ErrTaskIDConflict dan aman dianggap sukses.
		if errors.Is(err, asynq.ErrTaskIDConflict) {
			return nil
		}
		return fmt.Errorf("enqueue outbox %d (%s): %w", e.ID, e.EventType, err)
	}

	return nil
}
