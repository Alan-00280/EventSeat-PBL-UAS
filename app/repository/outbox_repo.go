package repository

import (
	"context"
	"encoding/json"
	"fmt"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
)

// OutboxRepository mengelola penulisan event transaksi, pembacaan batch outbox
// secara aman konkurensi, pembaruan status ke processed, dan statistik backlog.
type OutboxRepository interface {
	WithTx(tx DBTX) OutboxRepository
	Insert(ctx context.Context, entry model.OutboxEntry) error
	FetchUnpublished(ctx context.Context, limit int) ([]model.OutboxEvent, error)
	MarkPublished(ctx context.Context, ids []int64) error
	Stats(ctx context.Context) (model.OutboxStats, error)
}

type OutboxPGRepository struct {
	db DBTX
}

// NewOutboxRepository menerima DBTX sehingga dapat dipakai langsung dengan pool
// maupun di dalam transaksi lewat WithTx.
func NewOutboxRepository(db DBTX) OutboxRepository {
	return &OutboxPGRepository{db: db}
}

func (r *OutboxPGRepository) WithTx(tx DBTX) OutboxRepository {
	return &OutboxPGRepository{db: tx}
}

// Insert menulis satu event domain ke tabel outbox menggunakan koneksi/transaksi aktif.
func (r *OutboxPGRepository) Insert(ctx context.Context, entry model.OutboxEntry) error {
	raw, err := json.Marshal(entry.Payload)
	if err != nil {
		return fmt.Errorf("marshal payload outbox: %w", err)
	}

	if _, err := r.db.Exec(ctx,
		`INSERT INTO outbox (aggregate_type, aggregate_id, event_type, payload)
		 VALUES ($1, $2, $3, $4::jsonb)`,
		entry.AggregateType,
		entry.AggregateID,
		entry.EventType,
		string(raw),
	); err != nil {
		return fmt.Errorf("insert outbox: %w", err)
	}

	return nil
}

// FetchUnpublished mengambil batch baris outbox berstatus pending sambil mengunci baris
// dengan FOR UPDATE SKIP LOCKED agar multi-worker tidak memproses event yang sama.
func (r *OutboxPGRepository) FetchUnpublished(ctx context.Context, limit int) ([]model.OutboxEvent, error) {
	if limit < 1 {
		limit = 100
	}

	rows, err := r.db.Query(ctx,
		`SELECT id, aggregate_type, aggregate_id, event_type, payload, status, attempts, created_at, processed_at
		 FROM outbox
		 WHERE status = 'pending'
		 ORDER BY id ASC
		 LIMIT $1
		 FOR UPDATE SKIP LOCKED`,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("ambil batch outbox pending: %w", err)
	}
	defer rows.Close()

	events := make([]model.OutboxEvent, 0)
	for rows.Next() {
		var e model.OutboxEvent
		if err := rows.Scan(
			&e.ID,
			&e.AggregateType,
			&e.AggregateID,
			&e.EventType,
			&e.Payload,
			&e.Status,
			&e.Attempts,
			&e.CreatedAt,
			&e.ProcessedAt,
		); err != nil {
			return nil, fmt.Errorf("scan baris outbox: %w", err)
		}
		events = append(events, e)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterasi baris outbox: %w", err)
	}

	return events, nil
}

// MarkPublished menandai daftar ID outbox yang berhasil di-enqueue ke broker Redis.
func (r *OutboxPGRepository) MarkPublished(ctx context.Context, ids []int64) error {
	if len(ids) == 0 {
		return nil
	}

	if _, err := r.db.Exec(ctx,
		`UPDATE outbox
		 SET status = 'processed', processed_at = NOW()
		 WHERE id = ANY($1)`,
		ids,
	); err != nil {
		return fmt.Errorf("tandai outbox processed: %w", err)
	}

	return nil
}

// Stats mengembalikan ringkasan jumlah pending, processed, failed, serta umur
// baris pending tertua dalam satuan detik.
func (r *OutboxPGRepository) Stats(ctx context.Context) (model.OutboxStats, error) {
	var stats model.OutboxStats

	err := r.db.QueryRow(ctx,
		`SELECT
		     COUNT(*) FILTER (WHERE status = 'pending')::int AS pending,
		     COUNT(*) FILTER (WHERE status = 'processed')::int AS processed,
		     COUNT(*) FILTER (WHERE status = 'failed')::int AS failed,
		     COALESCE(EXTRACT(EPOCH FROM (NOW() - MIN(created_at) FILTER (WHERE status = 'pending'))), 0)::float8 AS oldest_pending_age_sec
		 FROM outbox`,
	).Scan(
		&stats.Pending,
		&stats.Processed,
		&stats.Failed,
		&stats.OldestPendingAgeSec,
	)
	if err != nil {
		return model.OutboxStats{}, fmt.Errorf("ambil statistik outbox: %w", err)
	}

	return stats, nil
}
