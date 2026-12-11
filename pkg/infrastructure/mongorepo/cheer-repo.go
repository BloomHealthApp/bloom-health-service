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

// ICheerRepo persists cheers between friends.
type ICheerRepo interface {
	Insert(ctx context.Context, c *dao.Cheer) error
	// CountSentSince counts the cheers from sent to to at or after since.
	CountSentSince(ctx context.Context, from, to string, since time.Time) (int, error)
	// Received returns up to limit cheers sent to userID at or after since, newest first.
	Received(ctx context.Context, userID string, since time.Time, limit int) ([]dao.Cheer, error)
	// MarkAllRead marks every unread cheer sent to userID as read at at.
	MarkAllRead(ctx context.Context, userID string, at time.Time) error
	// DeletePair removes every cheer between the pair, both ways.
	DeletePair(ctx context.Context, pairKey string) error
}

type cheerRepo struct {
	db  drivers.IMongoDB
	log logger.ILogger
}

func NewCheerRepo(db drivers.IMongoDB, log logger.ILogger) ICheerRepo {
	return &cheerRepo{db: db, log: log}
}

func (r *cheerRepo) coll() *mongo.Collection {
	return r.db.Database().Collection(constants.CollCheers)
}

func (r *cheerRepo) Insert(ctx context.Context, c *dao.Cheer) error {
	_, err := r.coll().InsertOne(ctx, c)
	return err
}

func (r *cheerRepo) CountSentSince(ctx context.Context, from, to string, since time.Time) (int, error) {
	n, err := r.coll().CountDocuments(ctx, bson.D{{Key: "from", Value: from}, {Key: "to", Value: to},
		{Key: "createdAt", Value: bson.D{{Key: "$gte", Value: since}}}})
	return int(n), err
}

func (r *cheerRepo) Received(ctx context.Context, userID string, since time.Time, limit int) ([]dao.Cheer, error) {
	cur, err := r.coll().Find(ctx, bson.D{{Key: "to", Value: userID}, {Key: "createdAt", Value: bson.D{{Key: "$gte", Value: since}}}},
		options.Find().SetSort(bson.D{{Key: "createdAt", Value: -1}}).SetLimit(int64(limit)))
	if err != nil {
		return nil, err
	}
	out := []dao.Cheer{}
	return out, cur.All(ctx, &out)
}

func (r *cheerRepo) MarkAllRead(ctx context.Context, userID string, at time.Time) error {
	_, err := r.coll().UpdateMany(ctx, bson.D{{Key: "to", Value: userID}, {Key: "readAt", Value: bson.D{{Key: "$exists", Value: false}}}},
		bson.D{{Key: "$set", Value: bson.D{{Key: "readAt", Value: at}}}})
	return err
}

func (r *cheerRepo) DeletePair(ctx context.Context, pairKey string) error {
	_, err := r.coll().DeleteMany(ctx, bson.D{{Key: "pairKey", Value: pairKey}})
	return err
}
