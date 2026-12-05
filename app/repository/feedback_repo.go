package repository

import (
	"context"
	"errors"
	"fmt"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

type FeedbackRepository interface {
	EnsureIndexes(ctx context.Context) error
	Create(ctx context.Context, fb model.Feedback) (model.Feedback, error)
	FindByID(ctx context.Context, id bson.ObjectID) (model.Feedback, error)
	ListBySessionCursor(ctx context.Context, sessionID int, afterID *bson.ObjectID, limit int) ([]model.Feedback, bool, error)
	Update(ctx context.Context, id bson.ObjectID, req model.UpdateFeedbackRequest) (model.Feedback, error)
	Delete(ctx context.Context, id bson.ObjectID) error
	AddReply(ctx context.Context, id bson.ObjectID, reply model.FeedbackReply) (model.Feedback, error)
	AddHelpfulVote(ctx context.Context, id bson.ObjectID, voterUserID int) (model.Feedback, error)
	GetStats(ctx context.Context, eventID *int) (model.FeedbackStatsResponse, error)
}

// konstanta batas pertumbuhan array replies
const MaxRepliesPerFeedback = 50

// Struct untuk mendefinisikan bentuk yang SEBAGAIMANA TERSIMPAN di MongoDB
// json tidak diperlukan karena bentuk struct ini tidak dikirim ke client
type feedbackDocument struct {
	ID           bson.ObjectID   `bson:"_id,omitempty"`
	EventID      int             `bson:"event_id"`
	SessionID    int             `bson:"session_id"`
	UserID       int             `bson:"user_id"`
	Rating       int             `bson:"rating"`
	Comment      string          `bson:"comment"`
	Tags         []string        `bson:"tags"`
	HelpfulVotes int             `bson:"helpful_votes"`
	VotedUserIDs []int           `bson:"voted_user_ids"`
	Replies      []replyDocument `bson:"replies"`
	CreatedAt    time.Time       `bson:"created_at"`
	UpdatedAt    time.Time       `bson:"updated_at"`
}

type replyDocument struct {
	ReplyID   bson.ObjectID `bson:"reply_id"`
	StaffID   int           `bson:"staff_id"`
	Message   string        `bson:"message"`
	CreatedAt time.Time     `bson:"created_at"`
}

func (d replyDocument) toModel() model.FeedbackReply {
	return model.FeedbackReply{
		ReplyID:   d.ReplyID.Hex(),
		StaffID:   d.StaffID,
		Message:   d.Message,
		CreatedAt: d.CreatedAt,
	}
}

func (d feedbackDocument) toModel() model.Feedback {
	tags := d.Tags
	if tags == nil {
		tags = []string{}
	}

	votedUserIDs := d.VotedUserIDs
	if votedUserIDs == nil {
		votedUserIDs = []int{}
	}

	replies := make([]model.FeedbackReply, 0, len(d.Replies))
	for _, r := range d.Replies {
		replies = append(replies, r.toModel())
	}

	return model.Feedback{
		ID:           d.ID.Hex(),
		EventID:      d.EventID,
		SessionID:    d.SessionID,
		UserID:       d.UserID,
		Rating:       d.Rating,
		Comment:      d.Comment,
		Tags:         tags,
		HelpfulVotes: d.HelpfulVotes,
		VotedUserIDs: votedUserIDs,
		Replies:      replies,
		CreatedAt:    d.CreatedAt,
		UpdatedAt:    d.UpdatedAt,
	}
}

type FeedbackMongoRepository struct {
	col *mongo.Collection
}

func NewFeedbackRepository(db *mongo.Database) FeedbackRepository {
	return &FeedbackMongoRepository{
		col: db.Collection("feedbacks"),
	}
}

func (r *FeedbackMongoRepository) EnsureIndexes(ctx context.Context) error {
	models := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "session_id", Value: 1}, {Key: "user_id", Value: 1}},
			Options: options.Index().SetUnique(true).SetName("uq_feedback_session_user"),
		},
		{
			Keys:    bson.D{{Key: "event_id", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("idx_feedback_event_created"),
		},
	}

	if _, err := r.col.Indexes().CreateMany(ctx, models); err != nil {
		return fmt.Errorf("membuat index koleksi feedbacks: %w", err)
	}
	return nil
}

func (r *FeedbackMongoRepository) Create(ctx context.Context, fb model.Feedback) (model.Feedback, error) {
	now := time.Now().UTC()
	tags := fb.Tags
	if tags == nil {
		tags = []string{}
	}

	doc := feedbackDocument{
		ID:           bson.NewObjectID(),
		EventID:      fb.EventID,
		SessionID:    fb.SessionID,
		UserID:       fb.UserID,
		Rating:       fb.Rating,
		Comment:      fb.Comment,
		Tags:         tags,
		HelpfulVotes: 0,
		VotedUserIDs: []int{},
		Replies:      []replyDocument{},
		CreatedAt:    now,
		UpdatedAt:    now,
	}

	if _, err := r.col.InsertOne(ctx, doc); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return model.Feedback{}, ErrDuplicate
		}
		return model.Feedback{}, fmt.Errorf("insert feedback ke mongodb: %w", err)
	}

	return doc.toModel(), nil
}

func (r *FeedbackMongoRepository) FindByID(ctx context.Context, id bson.ObjectID) (model.Feedback, error) {
	var doc feedbackDocument
	err := r.col.FindOne(ctx, bson.M{"_id": id}).Decode(&doc)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return model.Feedback{}, ErrNotFound
		}
		return model.Feedback{}, fmt.Errorf("ambil feedback by id: %w", err)
	}
	return doc.toModel(), nil
}

func (r *FeedbackMongoRepository) ListBySessionCursor(ctx context.Context, sessionID int, afterID *bson.ObjectID, limit int) ([]model.Feedback, bool, error) {
	if limit <= 0 || limit > 100 {
		limit = 20
	}

	filter := bson.M{"session_id": sessionID}
	if afterID != nil && !afterID.IsZero() {
		filter["_id"] = bson.M{"$lt": *afterID}
	}

	opts := options.Find().
		SetSort(bson.D{{Key: "_id", Value: -1}}).
		SetLimit(int64(limit + 1))

	cursor, err := r.col.Find(ctx, filter, opts)
	if err != nil {
		return nil, false, fmt.Errorf("query daftar feedback sesi: %w", err)
	}
	defer cursor.Close(ctx)

	docs := make([]feedbackDocument, 0, limit+1)
	if err := cursor.All(ctx, &docs); err != nil {
		return nil, false, fmt.Errorf("decode daftar feedback sesi: %w", err)
	}

	hasMore := false
	if len(docs) > limit {
		hasMore = true
		docs = docs[:limit]
	}

	items := make([]model.Feedback, 0, len(docs))
	for _, doc := range docs {
		items = append(items, doc.toModel())
	}

	return items, hasMore, nil
}

func (r *FeedbackMongoRepository) Update(ctx context.Context, id bson.ObjectID, req model.UpdateFeedbackRequest) (model.Feedback, error) {
	setFields := bson.M{
		"updated_at": time.Now().UTC(),
	}
	if req.Rating != nil {
		setFields["rating"] = *req.Rating
	}
	if req.Comment != nil {
		setFields["comment"] = *req.Comment
	}
	if req.Tags != nil {
		setFields["tags"] = req.Tags
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var updated feedbackDocument
	err := r.col.FindOneAndUpdate(
		ctx,
		bson.M{"_id": id},
		bson.M{"$set": setFields},
		opts,
	).Decode(&updated)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return model.Feedback{}, ErrNotFound
		}
		return model.Feedback{}, fmt.Errorf("update feedback: %w", err)
	}

	return updated.toModel(), nil
}

func (r *FeedbackMongoRepository) Delete(ctx context.Context, id bson.ObjectID) error {
	res, err := r.col.DeleteOne(ctx, bson.M{"_id": id})
	if err != nil {
		return fmt.Errorf("delete feedback: %w", err)
	}
	if res.DeletedCount == 0 {
		return ErrNotFound
	}
	return nil
}

func (r *FeedbackMongoRepository) AddReply(ctx context.Context, id bson.ObjectID, reply model.FeedbackReply) (model.Feedback, error) {
	replyDoc := replyDocument{
		ReplyID:   bson.NewObjectID(),
		StaffID:   reply.StaffID,
		Message:   reply.Message,
		CreatedAt: time.Now().UTC(),
	}

	filter := bson.M{
		"_id": id,
		fmt.Sprintf("replies.%d", MaxRepliesPerFeedback-1): bson.M{"$exists": false},
	}
	update := bson.M{
		"$push": bson.M{"replies": replyDoc},
		"$set":  bson.M{"updated_at": time.Now().UTC()},
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var updated feedbackDocument
	err := r.col.FindOneAndUpdate(ctx, filter, update, opts).Decode(&updated)
	if err == nil {
		return updated.toModel(), nil
	}

	if !errors.Is(err, mongo.ErrNoDocuments) {
		return model.Feedback{}, fmt.Errorf("tambah balasan feedback: %w", err)
	}

	// Bedakan apakah dokumen tidak ada atau sudah mencapai 50 balasan
	existing, lookupErr := r.FindByID(ctx, id)
	if lookupErr != nil {
		return model.Feedback{}, lookupErr
	}
	if len(existing.Replies) >= MaxRepliesPerFeedback {
		return model.Feedback{}, ErrReplyLimitReached
	}

	return model.Feedback{}, ErrNotFound
}

func (r *FeedbackMongoRepository) AddHelpfulVote(ctx context.Context, id bson.ObjectID, voterUserID int) (model.Feedback, error) {
	filter := bson.M{
		"_id":            id,
		"user_id":        bson.M{"$ne": voterUserID},
		"voted_user_ids": bson.M{"$ne": voterUserID},
	}
	update := bson.M{
		"$addToSet": bson.M{"voted_user_ids": voterUserID},
		"$inc":      bson.M{"helpful_votes": 1},
		"$set":      bson.M{"updated_at": time.Now().UTC()},
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var updated feedbackDocument
	err := r.col.FindOneAndUpdate(ctx, filter, update, opts).Decode(&updated)
	if err == nil {
		return updated.toModel(), nil
	}

	if !errors.Is(err, mongo.ErrNoDocuments) {
		return model.Feedback{}, fmt.Errorf("tambah helpful vote: %w", err)
	}

	// Diagnosa alasan 0 dokumen ter-update: tidak ditemukan, self-vote, atau sudah vote
	existing, lookupErr := r.FindByID(ctx, id)
	if lookupErr != nil {
		return model.Feedback{}, lookupErr
	}
	if existing.UserID == voterUserID {
		return model.Feedback{}, ErrSelfVoteForbidden
	}
	return model.Feedback{}, ErrAlreadyVoted
}

func (r *FeedbackMongoRepository) GetStats(ctx context.Context, eventID *int) (model.FeedbackStatsResponse, error) {
	pipeline := mongo.Pipeline{}

	if eventID != nil && *eventID > 0 {
		pipeline = append(pipeline, bson.D{{Key: "$match", Value: bson.M{"event_id": *eventID}}})
	}

	facetStage := bson.D{{
		Key: "$facet",
		Value: bson.M{
			"summary": bson.A{
				bson.M{
					"$group": bson.M{
						"_id":           "$event_id",
						"avg_rating":    bson.M{"$avg": "$rating"},
						"total_reviews": bson.M{"$sum": 1},
					},
				},
				bson.M{"$sort": bson.M{"_id": 1}},
			},
			"rating_breakdown": bson.A{
				bson.M{
					"$group": bson.M{
						"_id":   "$rating",
						"count": bson.M{"$sum": 1},
					},
				},
				bson.M{"$sort": bson.M{"_id": -1}},
			},
			"top_tags": bson.A{
				bson.M{"$unwind": "$tags"},
				bson.M{
					"$group": bson.M{
						"_id":   "$tags",
						"count": bson.M{"$sum": 1},
					},
				},
				bson.M{"$sort": bson.M{"count": -1, "_id": 1}},
				bson.M{"$limit": 10},
			},
		},
	}}

	pipeline = append(pipeline, facetStage)

	cursor, err := r.col.Aggregate(ctx, pipeline)
	if err != nil {
		return model.FeedbackStatsResponse{}, fmt.Errorf("agregasi statistik feedback: %w", err)
	}
	defer cursor.Close(ctx)

	var results []model.FeedbackStatsResponse
	if err := cursor.All(ctx, &results); err != nil {
		return model.FeedbackStatsResponse{}, fmt.Errorf("decode statistik feedback: %w", err)
	}

	if len(results) == 0 {
		return model.FeedbackStatsResponse{
			Summary:         []model.FeedbackStatsSummary{},
			RatingBreakdown: []model.RatingBreakdownItem{},
			TopTags:         []model.TopTagItem{},
		}, nil
	}

	stats := results[0]
	if stats.Summary == nil {
		stats.Summary = []model.FeedbackStatsSummary{}
	}
	if stats.RatingBreakdown == nil {
		stats.RatingBreakdown = []model.RatingBreakdownItem{}
	}
	if stats.TopTags == nil {
		stats.TopTags = []model.TopTagItem{}
	}

	return stats, nil
}
