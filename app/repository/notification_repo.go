package repository

import (
	"context"
	"errors"
	"fmt"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"github.com/jackc/pgx/v5"
)

// NotificationRepository mengelola klaim idempotency dan riwayat notifikasi user.
type NotificationRepository interface {
	WithTx(tx DBTX) NotificationRepository
	Claim(ctx context.Context, n model.Notification) (bool, error)
	FindByUser(ctx context.Context, userID, limit int) ([]model.Notification, error)
	Count(ctx context.Context) (int, error)
}

type NotificationPGRepository struct {
	db DBTX
}

// NewNotificationRepository menerima DBTX sehingga dapat dipakai langsung dengan pool
// maupun di dalam transaksi lewat WithTx.
func NewNotificationRepository(db DBTX) NotificationRepository {
	return &NotificationPGRepository{db: db}
}

func (r *NotificationPGRepository) WithTx(tx DBTX) NotificationRepository {
	return &NotificationPGRepository{db: tx}
}

// Claim mencatat klaim pengiriman berbasis UNIQUE (outbox_id) di PostgreSQL.
// Jika baris untuk outbox_id tersebut sudah ada, mengembalikan (false, nil).
func (r *NotificationPGRepository) Claim(ctx context.Context, n model.Notification) (bool, error) {
	channel := n.Channel
	if channel == "" {
		channel = "email"
	}
	status := n.Status
	if status == "" {
		status = "sent"
	}

	var id int64
	err := r.db.QueryRow(ctx,
		`INSERT INTO notifications (outbox_id, user_id, channel, recipient, subject, body, status)
		 VALUES ($1, $2, $3, $4, $5, $6, $7)
		 ON CONFLICT (outbox_id) DO NOTHING
		 RETURNING id`,
		n.OutboxID,
		n.UserID,
		channel,
		n.Recipient,
		n.Subject,
		n.Body,
		status,
	).Scan(&id)
	if err != nil {
		if errors.Is(err, pgx.ErrNoRows) {
			return false, nil
		}
		return false, fmt.Errorf("claim notifikasi outbox %d: %w", n.OutboxID, err)
	}

	return true, nil
}

// FindByUser mengambil riwayat notifikasi milik user terurut berdasarkan outbox_id DESC
// karena urutan eksekusi worker concurrent tidak dijamin oleh id atau sent_at.
func (r *NotificationPGRepository) FindByUser(ctx context.Context, userID, limit int) ([]model.Notification, error) {
	if limit <= 0 {
		limit = 50
	} else if limit > 100 {
		limit = 100
	}

	rows, err := r.db.Query(ctx,
		`SELECT id, outbox_id, user_id, channel, recipient, subject, body, status, sent_at
		 FROM notifications
		 WHERE user_id = $1
		 ORDER BY outbox_id DESC
		 LIMIT $2`,
		userID,
		limit,
	)
	if err != nil {
		return nil, fmt.Errorf("ambil riwayat notifikasi user %d: %w", userID, err)
	}
	defer rows.Close()

	items := make([]model.Notification, 0)
	for rows.Next() {
		var n model.Notification
		if err := rows.Scan(
			&n.ID,
			&n.OutboxID,
			&n.UserID,
			&n.Channel,
			&n.Recipient,
			&n.Subject,
			&n.Body,
			&n.Status,
			&n.SentAt,
		); err != nil {
			return nil, fmt.Errorf("scan baris notifikasi: %w", err)
		}
		items = append(items, n)
	}

	if err := rows.Err(); err != nil {
		return nil, fmt.Errorf("iterasi baris notifikasi: %w", err)
	}

	return items, nil
}

// Count mengembalikan total seluruh notifikasi yang telah tercatat terkirim.
func (r *NotificationPGRepository) Count(ctx context.Context) (int, error) {
	var total int
	if err := r.db.QueryRow(ctx, `SELECT COUNT(*)::int FROM notifications`).Scan(&total); err != nil {
		return 0, fmt.Errorf("hitung total notifikasi: %w", err)
	}
	return total, nil
}
