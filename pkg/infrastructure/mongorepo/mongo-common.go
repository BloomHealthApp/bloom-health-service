// Package mongorepo holds the repository interfaces (one per aggregate) and their MongoDB
// implementations. In-memory fakes with identical semantics live in the memory subpackage.
package mongorepo

import (
	"context"
	"errors"

	"go.mongodb.org/mongo-driver/v2/bson"
	"go.mongodb.org/mongo-driver/v2/mongo"
	"go.mongodb.org/mongo-driver/v2/mongo/options"

	"github.com/BloomHealthApp/bloom-health-service/pkg/constants"
	"github.com/BloomHealthApp/bloom-health-service/pkg/drivers"
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/entitytype"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
)

// EntityCollections maps an entity type to its collection.
var EntityCollections = map[string]string{
	entitytype.Habit:    constants.CollHabits,
	entitytype.DailyLog: constants.CollDailyLogs,
	entitytype.Workout:  constants.CollWorkouts,
	entitytype.Settings: constants.CollSettings,
	entitytype.Period:   constants.CollPeriods,
}

func isDup(err error) bool { return mongo.IsDuplicateKeyError(err) }

// mapErr converts driver errors to the typed repository errors.
func mapErr(err error) error {
	if errors.Is(err, mongo.ErrNoDocuments) {
		return apperrors.ErrRepoNotFound
	}
	return err
}

func byID(id string) bson.D { return bson.D{{Key: "_id", Value: id}} }

func asc(keys ...string) bson.D {
	d := bson.D{}
	for _, k := range keys {
		d = append(d, bson.E{Key: k, Value: 1})
	}
	return d
}

// EnsureIndexes creates all required indexes (idempotent). ddl/mongodb/indexes.js documents the same set.
func EnsureIndexes(ctx context.Context, db drivers.IMongoDB) error {
	d := db.Database()
	idx := func(coll string, models ...mongo.IndexModel) error {
		_, err := d.Collection(coll).Indexes().CreateMany(ctx, models)
		return err
	}
	// Unique email, plus unique phone only for users that have one (legacy users have no phone field).
	if err := idx(constants.CollUsers,
		mongo.IndexModel{Keys: asc("emailLower"), Options: options.Index().SetUnique(true)},
		mongo.IndexModel{Keys: asc("phone"), Options: options.Index().SetUnique(true).
			SetPartialFilterExpression(bson.D{{Key: "phone", Value: bson.D{{Key: "$type", Value: "string"}}}})},
		mongo.IndexModel{Keys: asc("googleSub"), Options: options.Index().SetUnique(true).
			SetPartialFilterExpression(bson.D{{Key: "googleSub", Value: bson.D{{Key: "$type", Value: "string"}}}})},
		mongo.IndexModel{Keys: asc("profileLinkCode"), Options: options.Index().SetUnique(true).
			SetPartialFilterExpression(bson.D{{Key: "profileLinkCode", Value: bson.D{{Key: "$type", Value: "string"}}}})},
		// Finds who holds a push token, to move it to a new account or drop it when Expo says it's gone.
		mongo.IndexModel{Keys: asc("pushTokens.token"), Options: options.Index().SetSparse(true)},
		// Only accounts scheduled for deletion carry deleteAfter; the daily purge (PurgeDue) looks them up by it.
		mongo.IndexModel{Keys: asc("deleteAfter"), Options: options.Index().SetSparse(true)}); err != nil {
		return err
	}
	if err := idx(constants.CollMemberships,
		mongo.IndexModel{Keys: asc("sharedSpaceId", "userId"), Options: options.Index().SetUnique(true)},
		mongo.IndexModel{Keys: asc("userId")}); err != nil {
		return err
	}
	for _, c := range EntityCollections {
		models := []mongo.IndexModel{{Keys: asc("spaceId", "seq")}}
		switch c {
		case constants.CollDailyLogs:
			models = append(models,
				mongo.IndexModel{Keys: asc("spaceId", "data.habitId", "data.localDate"), Options: options.Index().SetUnique(true)},
				mongo.IndexModel{Keys: asc("spaceId", "data.localDate")})
		case constants.CollWorkouts:
			models = append(models, mongo.IndexModel{Keys: asc("spaceId", "data.localDate")})
		case constants.CollPeriods:
			models = append(models, mongo.IndexModel{Keys: asc("spaceId", "data.startDate")})
		}
		if err := idx(c, models...); err != nil {
			return err
		}
	}
	if err := idx(constants.CollOps,
		mongo.IndexModel{Keys: asc("createdAt"), Options: options.Index().SetExpireAfterSeconds(int32(constants.OpRetention.Seconds()))}); err != nil {
		return err
	}
	if err := idx(constants.CollOTP,
		mongo.IndexModel{Keys: asc("expiresAt"), Options: options.Index().SetExpireAfterSeconds(0)},
		mongo.IndexModel{Keys: asc("email", "createdAt")}); err != nil {
		return err
	}
	if err := idx(constants.CollAuthFailures,
		mongo.IndexModel{Keys: asc("expiresAt"), Options: options.Index().SetExpireAfterSeconds(0)}); err != nil {
		return err
	}
	if err := idx(constants.CollChatSessions,
		mongo.IndexModel{Keys: bson.D{{Key: "userId", Value: 1}, {Key: "updatedAt", Value: -1}}},
		// TTL ignores documents whose deletedAt is null, so only deleted sessions expire.
		mongo.IndexModel{Keys: asc("deletedAt"), Options: options.Index().SetExpireAfterSeconds(int32(constants.DeletedChatRetention.Seconds()))}); err != nil {
		return err
	}
	// One connection per pair of users; a declined request is a cooldown marker removed at expiresAt.
	if err := idx(constants.CollConnections,
		mongo.IndexModel{Keys: asc("pairKey"), Options: options.Index().SetUnique(true)},
		mongo.IndexModel{Keys: asc("requesterId", "status")},
		mongo.IndexModel{Keys: asc("addresseeId", "status")},
		mongo.IndexModel{Keys: asc("expiresAt"), Options: options.Index().SetExpireAfterSeconds(0)}); err != nil {
		return err
	}
	// One thread per friend pair (_id is the pair key); messages are numbered per thread.
	if err := idx(constants.CollDMThreads,
		mongo.IndexModel{Keys: bson.D{{Key: "members", Value: 1}, {Key: "last.createdAt", Value: -1}}}); err != nil {
		return err
	}
	if err := idx(constants.CollDMs,
		mongo.IndexModel{Keys: asc("pairKey", "seq"), Options: options.Index().SetUnique(true)},
		mongo.IndexModel{Keys: asc("senderId", "createdAt")}); err != nil {
		return err
	}
	// Challenges: a user's list and open count, the pair's pending invite and unfriend cascade, and a TTL on endedAt
	// (open challenges have none, so they never expire).
	if err := idx(constants.CollChallenges,
		mongo.IndexModel{Keys: bson.D{{Key: "members.userId", Value: 1}, {Key: "createdAt", Value: -1}}},
		mongo.IndexModel{Keys: asc("pairKey", "status")},
		mongo.IndexModel{Keys: asc("endedAt"), Options: options.Index().SetExpireAfterSeconds(int32(constants.ChallengeEndedRetention.Seconds()))}); err != nil {
		return err
	}
	// A day's assistant count is only needed that day.
	if err := idx(constants.CollAssistantUsage,
		mongo.IndexModel{Keys: asc("userId")},
		mongo.IndexModel{Keys: asc("expiresAt"), Options: options.Index().SetExpireAfterSeconds(0)}); err != nil {
		return err
	}
	// Queued commands: the worker's claim, account erase, and expiry of their text.
	if err := idx(constants.CollAssistantCommands,
		mongo.IndexModel{Keys: asc("status", "runAt", "createdAt")},
		mongo.IndexModel{Keys: asc("userId")},
		mongo.IndexModel{Keys: asc("expiresAt"), Options: options.Index().SetExpireAfterSeconds(0)}); err != nil {
		return err
	}
	// Cheers expire after CheerRetention; the daily cap counts per sender and friend.
	if err := idx(constants.CollCheers,
		mongo.IndexModel{Keys: bson.D{{Key: "to", Value: 1}, {Key: "createdAt", Value: -1}}},
		mongo.IndexModel{Keys: asc("from", "to", "createdAt")},
		mongo.IndexModel{Keys: asc("pairKey")},
		mongo.IndexModel{Keys: asc("createdAt"), Options: options.Index().SetExpireAfterSeconds(int32(constants.CheerRetention.Seconds()))}); err != nil {
		return err
	}
	// The status/runAt/createdAt index serves bloom-health-task-worker's claim query.
	if err := idx(constants.CollChatMessages,
		mongo.IndexModel{Keys: asc("sessionId", "idx"), Options: options.Index().SetUnique(true)},
		mongo.IndexModel{Keys: asc("status", "runAt", "createdAt")},
		mongo.IndexModel{Keys: asc("userId", "role", "createdAt")}); err != nil {
		return err
	}
	return idx(constants.CollSessions,
		mongo.IndexModel{Keys: asc("tokenHash"), Options: options.Index().SetUnique(true)},
		mongo.IndexModel{Keys: asc("familyId")},
		mongo.IndexModel{Keys: asc("expiresAt"), Options: options.Index().SetExpireAfterSeconds(0)})
}
