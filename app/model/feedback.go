package model

import (
	"time"
)

// FeedbackReply merepresentasikan balasan resmi panitia yang disematkan pada dokumen ulasan.
type FeedbackReply struct {
	ReplyID   string    `json:"reply_id"`
	StaffID   int       `json:"staff_id"` // Berelasi ke User role staff
	Message   string    `json:"message"`
	CreatedAt time.Time `json:"created_at"`
}

type Feedback struct {
	ID           string          `json:"id"`
	EventID      int             `json:"event_id"`
	SessionID    int             `json:"session_id"`
	UserID       int             `json:"user_id"`
	Rating       int             `json:"rating"`
	Comment      string          `json:"comment"`
	Tags         []string        `json:"tags"`
	HelpfulVotes int             `json:"helpful_votes"`
	VotedUserIDs []int           `json:"voted_user_ids"`
	Replies      []FeedbackReply `json:"replies"`
	CreatedAt    time.Time       `json:"created_at"`
	UpdatedAt    time.Time       `json:"updated_at"`
}

type CreateFeedbackRequest struct {
	Rating  int      `json:"rating" validate:"required,min=1,max=5"`
	Comment string   `json:"comment" validate:"required,min=1,max=1000"`
	Tags    []string `json:"tags" validate:"max=10,dive,min=1,max=50"`
}

type UpdateFeedbackRequest struct {
	Rating  *int     `json:"rating" validate:"omitnil,min=1,max=5"`
	Comment *string  `json:"comment" validate:"omitnil,min=1,max=1000"`
	Tags    []string `json:"tags" validate:"omitempty,max=10"`
}

type CreateReplyRequest struct {
	Message string `json:"message" validate:"required,min=1,max=1000"`
}

type FeedbackStatsSummary struct {
	EventID      int     `json:"event_id"`
	AvgRating    float64 `json:"avg_rating"`
	TotalReviews int     `json:"total_reviews"`
}

type RatingBreakdownItem struct {
	Rating int `json:"rating"`
	Count  int `json:"count"`
}

type TopTagItem struct {
	Tag   string `json:"tag"`
	Count int    `json:"count"`
}

type FeedbackStatsResponse struct {
	Summary         []FeedbackStatsSummary `json:"summary"`
	RatingBreakdown []RatingBreakdownItem  `json:"rating_breakdown"`
	TopTags         []TopTagItem           `json:"top_tags"`
}
