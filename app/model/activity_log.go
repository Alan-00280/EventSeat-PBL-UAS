package model

import "time"

const (
	ActivityActionLogin           = "LOGIN"
	ActivityActionRegister        = "REGISTER"
	ActivityActionRegisterSession = "REGISTER_SESSION"
	ActivityActionMoveSession     = "MOVE_SESSION"
	ActivityActionCancelTicket    = "CANCEL_TICKET"
	ActivityActionCheckIn         = "CHECK_IN"
)

// ActivityLog merepresentasikan jejak audit append-only di koleksi MongoDB activity_logs.
type ActivityLog struct {
	ID        string         `json:"id"`
	UserID    int            `json:"user_id"`
	Action    string         `json:"action"`
	IPAddress string         `json:"ip_address"`
	UserAgent string         `json:"user_agent"`
	Metadata  map[string]any `json:"metadata,omitempty"`
	CreatedAt time.Time      `json:"created_at"`
}
