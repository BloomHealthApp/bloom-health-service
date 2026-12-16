package mongorepo

import (
	"context"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"

	"github.com/BloomHealthApp/bloom-health-service/pkg/constants"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	"github.com/BloomHealthApp/bloom-health-service/pkg/drivers"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
)

// IAssistantCommandRepo queues assistant commands. The worker claims and settles them.
type IAssistantCommandRepo interface {
	Insert(ctx context.Context, c *dao.AssistantCommand) error
	// Get returns userID's command, or not found.
	Get(ctx context.Context, userID, id string) (*dao.AssistantCommand, error)
}

type assistantCommandRepo struct {
	db  drivers.IMongoDB
	log logger.ILogger
}

func NewAssistantCommandRepo(db drivers.IMongoDB, log logger.ILogger) IAssistantCommandRepo {
	return &assistantCommandRepo{db: db, log: log}
}

func (r *assistantCommandRepo) coll() *mongo.Collection {
	return r.db.Database().Collection(constants.CollAssistantCommands)
}

func (r *assistantCommandRepo) Insert(ctx context.Context, c *dao.AssistantCommand) error {
	_, err := r.coll().InsertOne(ctx, c)
	return err
}

func (r *assistantCommandRepo) Get(ctx context.Context, userID, id string) (*dao.AssistantCommand, error) {
	var c dao.AssistantCommand
	if err := r.coll().FindOne(ctx, bson.D{{Key: "_id", Value: id}, {Key: "userId", Value: userID}}).Decode(&c); err != nil {
		return nil, mapErr(err)
	}
	return &c, nil
}
