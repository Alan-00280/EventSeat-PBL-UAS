package model

import "time"

const (
	RegistrationStatusActive    = "active"
	RegistrationStatusCancelled = "cancelled"
	RegistrationStatusCheckedIn = "checked_in"

	OutboxAggregateRegistration = "registration"

	OutboxEventTicketSend            = "ticket.send"
	OutboxEventReminderH1            = "reminder.h1"
	OutboxEventRegistrationCancelled = "registration.cancelled"
)

type Registration struct {
	ID          int        `json:"id"`
	UserID      int        `json:"user_id"`
	SessionID   int        `json:"session_id"`
	TicketCode  string     `json:"ticket_code"`
	Status      string     `json:"status"`
	CheckedInAt *time.Time `json:"checked_in_at,omitempty"`
	CreatedAt   time.Time  `json:"created_at"`
	UpdatedAt   time.Time  `json:"updated_at"`
}

type RegistrationDetail struct {
	Registration
	SessionName      string    `json:"session_name"`
	SessionStartTime time.Time `json:"session_start_time"`
	SessionEndTime   time.Time `json:"session_end_time"`
	EventID          int       `json:"event_id"`
	EventTitle       string    `json:"event_title"`
	EventVenue       string    `json:"event_venue"`
}

type ParticipantRow struct {
	RegistrationID int        `json:"registration_id"`
	TicketCode     string     `json:"ticket_code"`
	UserID         int        `json:"user_id"`
	Username       string     `json:"username"`
	Email          string     `json:"email"`
	SessionName    string     `json:"session_name"`
	Status         string     `json:"status"`
	CheckedInAt    *time.Time `json:"checked_in_at,omitempty"`
	RegisteredAt   time.Time  `json:"registered_at"`
}

type MoveSessionRequest struct {
	TargetSessionID int `json:"target_session_id" validate:"required,min=1"`
}

type CheckInRequest struct {
	TicketCode string `json:"ticket_code" validate:"required,min=4,max=32"`
}