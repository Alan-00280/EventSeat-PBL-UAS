package model

import "time"

// Session merepresentasikan satu sesi jadwal dalam suatu event pada tabel sessions.
type Session struct {
	ID                int       `json:"id"`
	EventID           int       `json:"event_id"`
	Name              string    `json:"name"`
	StartTime         time.Time `json:"start_time"`
	EndTime           time.Time `json:"end_time"`
	TotalCapacity     int       `json:"total_capacity"`
	AvailableCapacity int       `json:"available_capacity"`
	Version           int       `json:"version"`
	CreatedAt         time.Time `json:"created_at"`
	UpdatedAt         time.Time `json:"updated_at"`
}

// SessionRange menyimpan rentang waktu sesi untuk pengecekan bentrok jadwal (pure rules).
type SessionRange struct {
	ID        int
	StartTime time.Time
	EndTime   time.Time
}

// CreateSessionRequest adalah payload untuk menambahkan sesi baru pada suatu event.
type CreateSessionRequest struct {
	Name          string    `json:"name" validate:"required,min=2,max=100"`
	StartTime     time.Time `json:"start_time" validate:"required"`
	EndTime       time.Time `json:"end_time" validate:"required"`
	TotalCapacity int       `json:"total_capacity" validate:"required,min=1,max=100000"`
}

// PatchSessionRequest adalah payload untuk memperbarui jadwal atau kapasitas sesi.
// Field Version wajib disertakan untuk menjaga konsistensi Optimistic Locking.
type PatchSessionRequest struct {
	Name          *string    `json:"name,omitempty" validate:"omitempty,min=2,max=100"`
	StartTime     *time.Time `json:"start_time,omitempty"`
	EndTime       *time.Time `json:"end_time,omitempty"`
	TotalCapacity *int       `json:"total_capacity,omitempty" validate:"omitempty,min=1,max=100000"`
	Version       int        `json:"version" validate:"required,min=1"`
}
