package repository

import (
	"context"
	"fmt"
	"time"

	"github.com/Alan-00280/EventSeat-PBL-UAS.git/app/model"
	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"
)

const activityLogTTLSeconds int32 = 7776000 // 90 hari

// ActivityLogRepository mengelola penyimpanan audit log append-only di MongoDB.
type ActivityLogRepository interface {
	EnsureIndexes(ctx context.Context) error
	Record(ctx context.Context, entry model.ActivityLog) error
}

type activityLogDocument struct {
	ID        bson.ObjectID  `bson:"_id,omitempty"`
	UserID    int            `bson:"user_id"`
	Action    string         `bson:"action"`
	IPAddress string         `bson:"ip_address"`
	UserAgent string         `bson:"user_agent"`
	Metadata  map[string]any `bson:"metadata,omitempty"`
	CreatedAt time.Time      `bson:"created_at"`
}

type ActivityLogMongoRepository struct {
	col *mongo.Collection
}

func NewActivityLogRepository(db *mongo.Database) ActivityLogRepository {
	return &ActivityLogMongoRepository{
		col: db.Collection("activity_logs"),
	}
}

func (r *ActivityLogMongoRepository) EnsureIndexes(ctx context.Context) error {
	models := []mongo.IndexModel{
		{
			Keys:    bson.D{{Key: "created_at", Value: 1}},
			Options: options.Index().SetExpireAfterSeconds(activityLogTTLSeconds).SetName("ttl_activity_logs_90d"),
		},
		{
			Keys:    bson.D{{Key: "user_id", Value: 1}, {Key: "created_at", Value: -1}},
			Options: options.Index().SetName("idx_activity_logs_user_created"),
		},
	}

	if _, err := r.col.Indexes().CreateMany(ctx, models); err != nil {
		return fmt.Errorf("membuat index koleksi activity_logs: %w", err)
	}
	return nil
}

func (r *ActivityLogMongoRepository) Record(ctx context.Context, entry model.ActivityLog) error {
	createdAt := entry.CreatedAt
	if createdAt.IsZero() {
		createdAt = nowUTC()
	} else {
		createdAt = createdAt.UTC().Truncate(time.Millisecond)
	}

	doc := activityLogDocument{
		ID:        bson.NewObjectID(),
		UserID:    entry.UserID,
		Action:    entry.Action,
		IPAddress: entry.IPAddress,
		UserAgent: entry.UserAgent,
		Metadata:  entry.Metadata,
		CreatedAt: createdAt,
	}

	if _, err := r.col.InsertOne(ctx, doc); err != nil {
		return fmt.Errorf("insert activity_log ke mongodb: %w", err)
	}
	return nil
}
