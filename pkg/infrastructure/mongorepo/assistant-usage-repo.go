package mongorepo

import (
	"context"
	"time"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/BloomHealthApp/bloom-health-service/pkg/constants"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	"github.com/BloomHealthApp/bloom-health-service/pkg/drivers"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
)

// IAssistantUsageRepo counts assistant commands, for the daily cap.
type IAssistantUsageRepo interface {
	// Increment adds one to userID's count for day (YYYY-MM-DD) and returns the new count.
	Increment(ctx context.Context, userID, day string, expiresAt time.Time) (int, error)
}

type assistantUsageRepo struct {
	db  drivers.IMongoDB
	log logger.ILogger
}

func NewAssistantUsageRepo(db drivers.IMongoDB, log logger.ILogger) IAssistantUsageRepo {
	return &assistantUsageRepo{db: db, log: log}
}

func (r *assistantUsageRepo) coll() *mongo.Collection {
	return r.db.Database().Collection(constants.CollAssistantUsage)
}

func (r *assistantUsageRepo) Increment(ctx context.Context, userID, day string, expiresAt time.Time) (int, error) {
	var u dao.AssistantUsage
	err := r.coll().FindOneAndUpdate(ctx, bson.D{{Key: "_id", Value: userID + ":" + day}},
		bson.D{{Key: "$inc", Value: bson.D{{Key: "count", Value: 1}}},
			{Key: "$setOnInsert", Value: bson.D{{Key: "userId", Value: userID}, {Key: "expiresAt", Value: expiresAt}}}},
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&u)
	if err != nil {
		return 0, err
	}
	return u.Count, nil
}
