package model

import "time"

// Konstanta status dan kategori event sesuai skema database 004_events_and_sessions.sql.
const (
	EventStatusDraft     = "draft"
	EventStatusOpen      = "open"
	EventStatusClosed    = "closed"
	EventStatusCancelled = "cancelled"

	EventCategorySeminar    = "seminar"
	EventCategoryWorkshop   = "workshop"
	EventCategoryKompetisi  = "kompetisi"
)

// Event merepresentasikan satu acara kampus pada tabel events.
type Event struct {
	ID          int       `json:"id"`
	OrganizerID int       `json:"organizer_id"`			// Berelasi ke User role staff
	Title       string    `json:"title"`				
	Description string    `json:"description"`
	Venue       string    `json:"venue"`
	Category    string    `json:"category"`
	Status      string    `json:"status"`
	CreatedAt   time.Time `json:"created_at"`
	UpdatedAt   time.Time `json:"updated_at"`
}

// EventDetail merepresentasikan detail event beserta daftar sesi kegiatannya.
type EventDetail struct {
	Event
	Sessions []Session `json:"sessions"`
}

// CreateEventRequest adalah payload untuk membuat event baru (POST /events).
type CreateEventRequest struct {
	Title       string `json:"title" validate:"required,min=3,max=200"`
	Description string `json:"description" validate:"max=5000"`
	Venue       string `json:"venue" validate:"required,min=3,max=200"`
	Category    string `json:"category" validate:"required,oneof=seminar workshop kompetisi"`
	Status      string `json:"status,omitempty" validate:"omitempty,oneof=draft open"`
}

// ReplaceEventRequest adalah payload untuk mengganti seluruh metadata event (PUT /events/:id).
type ReplaceEventRequest struct {
	Title       string `json:"title" validate:"required,min=3,max=200"`
	Description string `json:"description" validate:"max=5000"`
	Venue       string `json:"venue" validate:"required,min=3,max=200"`
	Category    string `json:"category" validate:"required,oneof=seminar workshop kompetisi"`
	Status      string `json:"status" validate:"required,oneof=draft open closed cancelled"`
}

// PatchEventRequest adalah payload untuk memperbarui sebagian field event (PATCH /events/:id).
type PatchEventRequest struct {
	Title       *string `json:"title,omitempty" validate:"omitnil,min=3,max=200"`
	Description *string `json:"description,omitempty" validate:"omitnil,max=5000"`
	Venue       *string `json:"venue,omitempty" validate:"omitnil,min=3,max=200"`
	Category    *string `json:"category,omitempty" validate:"omitnil,oneof=seminar workshop kompetisi"`
	Status      *string `json:"status,omitempty" validate:"omitnil,oneof=draft open closed cancelled"`
}

// EventFilter menyimpan filter query untuk daftar event.
type EventFilter struct {
	Status      string
	Category    string
	OrganizerID int
}

// EventPage adalah bentuk payload data untuk respons cursor pagination katalog event.
type EventPage struct {
	Events []Event     `json:"events"`
	Meta   *CursorMeta `json:"meta,omitempty"`
}
