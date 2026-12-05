package model

import (
	"time"
)

// MONGO-DB
// Pesan Balasan dari Staff / Panitia pembuat Event
type FeedbackReply struct {
	ReplyID   string    `bson:"reply_id" json:"reply_id"`
	StaffID   int       `bson:"staff_id" json:"staff_id"` // Berelasi ke User role staff
	Message   string    `bson:"message" json:"message"`
	CreatedAt time.Time `bson:"created_at" json:"created_at"`
}

type Feedback struct {
	ID           string          `bson:"_id,omitempty" json:"id"`
	EventID      int             `bson:"event_id" json:"event_id"`
	SessionID    int             `bson:"session_id" json:"session_id"`
	UserID       int             `bson:"user_id" json:"user_id"`
	Rating       int             `bson:"rating" json:"rating"`
	Comment      string          `bson:"comment" json:"comment"`
	Tags         []string        `bson:"tags" json:"tags"`
	HelpfulVotes int             `bson:"helpful_votes" json:"helpful_votes"`
	VotedUserIDs []int           `bson:"voted_user_ids" json:"voted_user_ids"`
	Replies      []FeedbackReply `bson:"replies" json:"replies"`
	CreatedAt    time.Time       `bson:"created_at" json:"created_at"`
	UpdatedAt    time.Time       `bson:"updated_at" json:"updated_at"`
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
	EventID      int     `bson:"_id" json:"event_id"`
	AvgRating    float64 `bson:"avg_rating" json:"avg_rating"`
	TotalReviews int     `bson:"total_reviews" json:"total_reviews"`
}

type RatingBreakdownItem struct {
	Rating int `bson:"_id" json:"rating"`
	Count  int `bson:"count" json:"count"`
}

type TopTagItem struct {
	Tag   string `bson:"_id" json:"tag"`
	Count int    `bson:"count" json:"count"`
}

type FeedbackStatsResponse struct {
	Summary         []FeedbackStatsSummary `bson:"summary" json:"summary"`
	RatingBreakdown []RatingBreakdownItem  `bson:"rating_breakdown" json:"rating_breakdown"`
	TopTags         []TopTagItem           `bson:"top_tags" json:"top_tags"`
}
