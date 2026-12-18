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
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
)

// IAuthFailureRepo counts wrong sign-in codes per account in MongoDB, so every instance sees the same count (the
// in-process rate limits reset per instance).
type IAuthFailureRepo interface {
	// Add records one failure for key and returns the count in the current window and when it ends. A window starts
	// with the first failure after the previous one ended.
	Add(ctx context.Context, key string, now time.Time, window time.Duration) (int, time.Time, error)
	// Get returns key's count and window end, or 0 when no window is open.
	Get(ctx context.Context, key string, now time.Time) (int, time.Time, error)
	// Clear forgets key's failures.
	Clear(ctx context.Context, key string) error
}

type authFailureRepo struct {
	db  drivers.IMongoDB
	log logger.ILogger
}

func NewAuthFailureRepo(db drivers.IMongoDB, log logger.ILogger) IAuthFailureRepo {
	return &authFailureRepo{db: db, log: log}
}

func (r *authFailureRepo) coll() *mongo.Collection {
	return r.db.Database().Collection(constants.CollAuthFailures)
}

func (r *authFailureRepo) Add(ctx context.Context, key string, now time.Time, window time.Duration) (int, time.Time, error) {
	// One atomic pipeline update: a window that has ended (TTL removal lags up to a minute) restarts at 1.
	open := bson.D{{Key: "$gt", Value: bson.A{"$expiresAt", now}}}
	update := mongo.Pipeline{{{Key: "$set", Value: bson.D{
		{Key: "count", Value: bson.D{{Key: "$cond", Value: bson.A{open, bson.D{{Key: "$add", Value: bson.A{"$count", 1}}}, 1}}}},
		{Key: "expiresAt", Value: bson.D{{Key: "$cond", Value: bson.A{open, "$expiresAt", now.Add(window)}}}},
	}}}}
	var f dao.AuthFailure
	err := r.coll().FindOneAndUpdate(ctx, byID(key), update,
		options.FindOneAndUpdate().SetUpsert(true).SetReturnDocument(options.After)).Decode(&f)
	if err != nil {
		return 0, time.Time{}, err
	}
	return f.Count, f.ExpiresAt, nil
}

func (r *authFailureRepo) Get(ctx context.Context, key string, now time.Time) (int, time.Time, error) {
	var f dao.AuthFailure
	if err := r.coll().FindOne(ctx, byID(key)).Decode(&f); err != nil {
		if apperrors.IsNotFound(mapErr(err)) {
			return 0, time.Time{}, nil
		}
		return 0, time.Time{}, err
	}
	if !f.ExpiresAt.After(now) {
		return 0, time.Time{}, nil
	}
	return f.Count, f.ExpiresAt, nil
}

func (r *authFailureRepo) Clear(ctx context.Context, key string) error {
	_, err := r.coll().DeleteOne(ctx, byID(key))
	return err
}
