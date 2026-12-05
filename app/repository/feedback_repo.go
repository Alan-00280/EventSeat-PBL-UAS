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
	fb.ID = bson.NewObjectID()
	fb.HelpfulVotes = 0
	if fb.Tags == nil {
		fb.Tags = []string{}
	}
	fb.VotedUserIDs = []int{}
	fb.Replies = []model.FeedbackReply{}
	fb.CreatedAt = now
	fb.UpdatedAt = now

	if _, err := r.col.InsertOne(ctx, fb); err != nil {
		if mongo.IsDuplicateKeyError(err) {
			return model.Feedback{}, ErrDuplicate
		}
		return model.Feedback{}, fmt.Errorf("insert feedback ke mongodb: %w", err)
	}

	return fb, nil
}

func (r *FeedbackMongoRepository) FindByID(ctx context.Context, id bson.ObjectID) (model.Feedback, error) {
	var fb model.Feedback
	err := r.col.FindOne(ctx, bson.M{"_id": id}).Decode(&fb)
	if err != nil {
		if errors.Is(err, mongo.ErrNoDocuments) {
			return model.Feedback{}, ErrNotFound
		}
		return model.Feedback{}, fmt.Errorf("ambil feedback by id: %w", err)
	}
	return fb, nil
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

	items := make([]model.Feedback, 0, limit+1)
	if err := cursor.All(ctx, &items); err != nil {
		return nil, false, fmt.Errorf("decode daftar feedback sesi: %w", err)
	}

	hasMore := false
	if len(items) > limit {
		hasMore = true
		items = items[:limit]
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
	var updated model.Feedback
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

	return updated, nil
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
	reply.ReplyID = bson.NewObjectID()
	reply.CreatedAt = time.Now().UTC()

	filter := bson.M{
		"_id":        id,
		"replies.49": bson.M{"$exists": false},
	}
	update := bson.M{
		"$push": bson.M{"replies": reply},
		"$set":  bson.M{"updated_at": time.Now().UTC()},
	}

	opts := options.FindOneAndUpdate().SetReturnDocument(options.After)
	var updated model.Feedback
	err := r.col.FindOneAndUpdate(ctx, filter, update, opts).Decode(&updated)
	if err == nil {
		return updated, nil
	}

	if !errors.Is(err, mongo.ErrNoDocuments) {
		return model.Feedback{}, fmt.Errorf("tambah balasan feedback: %w", err)
	}

	// Bedakan apakah dokumen tidak ada atau sudah mencapai 50 balasan
	existing, lookupErr := r.FindByID(ctx, id)
	if lookupErr != nil {
		return model.Feedback{}, lookupErr
	}
	if len(existing.Replies) >= 50 {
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
	var updated model.Feedback
	err := r.col.FindOneAndUpdate(ctx, filter, update, opts).Decode(&updated)
	if err == nil {
		return updated, nil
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