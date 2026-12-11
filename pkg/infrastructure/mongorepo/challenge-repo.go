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
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/challengestatus"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
)

// IChallengeRepo persists challenges between friends.
type IChallengeRepo interface {
	Insert(ctx context.Context, c *dao.Challenge) error
	// ByID returns the challenge, or errors.ErrRepoNotFound.
	ByID(ctx context.Context, id string) (*dao.Challenge, error)
	// ForUser returns up to limit of userID's challenges that are open or ended at or after endedSince, newest first.
	ForUser(ctx context.Context, userID string, endedSince time.Time, limit int) ([]dao.Challenge, error)
	// CountOpen counts userID's challenges in the given statuses.
	CountOpen(ctx context.Context, userID string, statuses ...string) (int, error)
	// PendingForPair reports whether the pair has a pending invite, either way.
	PendingForPair(ctx context.Context, pairKey string) (bool, error)
	// Replace saves c only if the stored status is still fromStatus, and reports whether it did, so two racing
	// transitions (accept and cancel, or two lazy completions) can't both win.
	Replace(ctx context.Context, c *dao.Challenge, fromStatus string) (bool, error)
	// DeletePair removes every challenge between the pair.
	DeletePair(ctx context.Context, pairKey string) error
}

type challengeRepo struct {
	db  drivers.IMongoDB
	log logger.ILogger
}

func NewChallengeRepo(db drivers.IMongoDB, log logger.ILogger) IChallengeRepo {
	return &challengeRepo{db: db, log: log}
}

func (r *challengeRepo) coll() *mongo.Collection {
	return r.db.Database().Collection(constants.CollChallenges)
}

func (r *challengeRepo) Insert(ctx context.Context, c *dao.Challenge) error {
	_, err := r.coll().InsertOne(ctx, c)
	return err
}

func (r *challengeRepo) ByID(ctx context.Context, id string) (*dao.Challenge, error) {
	var c dao.Challenge
	if err := r.coll().FindOne(ctx, byID(id)).Decode(&c); err != nil {
		return nil, mapErr(err)
	}
	return &c, nil
}

func (r *challengeRepo) ForUser(ctx context.Context, userID string, endedSince time.Time, limit int) ([]dao.Challenge, error) {
	filter := bson.D{{Key: "members.userId", Value: userID}, {Key: "$or", Value: bson.A{
		bson.D{{Key: "endedAt", Value: bson.D{{Key: "$exists", Value: false}}}},
		bson.D{{Key: "endedAt", Value: bson.D{{Key: "$gte", Value: endedSince}}}},
	}}}
	cur, err := r.coll().Find(ctx, filter, options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	out := []dao.Challenge{}
	return out, cur.All(ctx, &out)
}

func (r *challengeRepo) CountOpen(ctx context.Context, userID string, statuses ...string) (int, error) {
	n, err := r.coll().CountDocuments(ctx, bson.D{{Key: "members.userId", Value: userID},
		{Key: "status", Value: bson.D{{Key: "$in", Value: statuses}}}})
	return int(n), err
}

func (r *challengeRepo) PendingForPair(ctx context.Context, pairKey string) (bool, error) {
	n, err := r.coll().CountDocuments(ctx, bson.D{{Key: "pairKey", Value: pairKey}, {Key: "status", Value: challengestatus.Pending}},
		options.Count().SetLimit(1))
	return n > 0, err
}

func (r *challengeRepo) Replace(ctx context.Context, c *dao.Challenge, fromStatus string) (bool, error) {
	res, err := r.coll().ReplaceOne(ctx, bson.D{{Key: "_id", Value: c.ID}, {Key: "status", Value: fromStatus}}, c)
	if err != nil {
		return false, err
	}
	return res.MatchedCount == 1, nil
}

func (r *challengeRepo) DeletePair(ctx context.Context, pairKey string) error {
	_, err := r.coll().DeleteMany(ctx, bson.D{{Key: "pairKey", Value: pairKey}})
	return err
}
