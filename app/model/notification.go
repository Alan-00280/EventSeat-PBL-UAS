package model

import (
	"encoding/json"
	"time"
)

const (
	// QueueNotifications adalah nama antrean Redis/Asynq untuk seluruh tugas notifikasi.
	// Nama ini wajib identik di producer (OutboxRelay) dan consumer (asynq.Config.Queues).
	QueueNotifications = "notifications"
)

// OutboxEntry merepresentasikan input event yang ditulis ke tabel outbox dalam transaksi bisnis.
type OutboxEntry struct {
	AggregateType string
	AggregateID   int
	EventType     string
	Payload       any
}

// OutboxEvent merepresentasikan satu baris pada tabel outbox PostgreSQL.
type OutboxEvent struct {
	ID            int64      `json:"id"`
	AggregateType string     `json:"aggregate_type"`
	AggregateID   int        `json:"aggregate_id"`
	EventType     string     `json:"event_type"`
	Payload       []byte     `json:"payload"`
	Status        string     `json:"status"`
	Attempts      int        `json:"attempts"`
	CreatedAt     time.Time  `json:"created_at"`
	ProcessedAt   *time.Time `json:"processed_at,omitempty"`
}

// RegistrationOutboxPayload menyalin snapshot data pendaftaran/pembatalan/pindah sesi
// yang disimpan di kolom JSONB outbox agar notifikasi historis tetap akurat.
type RegistrationOutboxPayload struct {
	RegistrationID int        `json:"registration_id"`
	UserID         int        `json:"user_id"`
	Username       string     `json:"username"`
	Email          string     `json:"email"`
	SessionID      int        `json:"session_id"`
	SessionName    string     `json:"session_name"`
	EventTitle     string     `json:"event_title"`
	EventVenue     string     `json:"event_venue,omitempty"`
	StartTime      *time.Time `json:"start_time,omitempty"`
	TicketCode     string     `json:"ticket_code"`
	MovedFrom      *int       `json:"moved_from,omitempty"`
}

// NotificationJob adalah amplop task Asynq yang membawa outbox_id sebagai kunci idempoten.
type NotificationJob struct {
	OutboxID  int64           `json:"outbox_id"`
	EventType string          `json:"event_type"`
	Payload   json.RawMessage `json:"payload"`
}

// Notification merepresentasikan baris audit notifikasi pada tabel notifications.
type Notification struct {
	ID        int64     `json:"id"`
	OutboxID  int64     `json:"outbox_id"`
	UserID    int       `json:"user_id"`
	Channel   string    `json:"channel"`
	Recipient string    `json:"recipient"`
	Subject   string    `json:"subject"`
	Body      string    `json:"body"`
	Status    string    `json:"status"`
	SentAt    time.Time `json:"sent_at"`
}

// NotificationMessage adalah hasil penyusunan pesan murni sebelum dikirim oleh Mailer.
type NotificationMessage struct {
	Channel   string
	Recipient string
	Subject   string
	Body      string
}

// OutboxStats merangkum statistik backlog tabel outbox di PostgreSQL.
type OutboxStats struct {
	Pending             int     `json:"pending"`
	Processed           int     `json:"processed"`
	Failed              int     `json:"failed"`
	OldestPendingAgeSec float64 `json:"oldest_pending_age_sec"`
}

// QueueInfo menduplikasi metrik antrean Asynq agar app/model bebas ketergantungan asynq.
type QueueInfo struct {
	Queue     string `json:"queue"`
	Size      int    `json:"size"`
	Pending   int    `json:"pending"`
	Active    int    `json:"active"`
	Scheduled int    `json:"scheduled"`
	Retry     int    `json:"retry"`
	Archived  int    `json:"archived"`
	Completed int    `json:"completed"`
	Processed int    `json:"processed"`
	Failed    int    `json:"failed"`
	Paused    bool   `json:"paused"`
	LatencyMs int64  `json:"latency_ms"`
}

// AdminQueueStatusResponse adalah DTO respons endpoint GET /api/v1/admin/queue.
type AdminQueueStatusResponse struct {
	Outbox            OutboxStats `json:"outbox"`
	NotificationsSent int         `json:"notifications_sent"`
	Queue             *QueueInfo  `json:"queue,omitempty"`
	QueueError        string      `json:"queue_error,omitempty"`
}
