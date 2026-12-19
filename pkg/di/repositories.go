package di

import (
	"context"
	"time"

	"github.com/BloomHealthApp/bloom-health-service/config"
	"github.com/BloomHealthApp/bloom-health-service/pkg/constants"
	"github.com/BloomHealthApp/bloom-health-service/pkg/drivers"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo/memory"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
)

// Repositories bundles every repository plus the health pinger of the selected backend.
type Repositories struct {
	Users          mongorepo.IUserRepo
	Spaces         mongorepo.ISpaceRepo
	Memberships    mongorepo.IMembershipRepo
	Entities       mongorepo.IEntityRepo
	Ops            mongorepo.IOpRepo
	OTPs           mongorepo.IOTPRepo
	Sessions       mongorepo.ISessionRepo
	AuthFailures   mongorepo.IAuthFailureRepo
	ChatSessions   mongorepo.IChatSessionRepo
	ChatMessages   mongorepo.IChatMessageRepo
	Connections    mongorepo.IConnectionRepo
	DMs            mongorepo.IDirectMessageRepo
	Cheers         mongorepo.ICheerRepo
	Challenges     mongorepo.IChallengeRepo
	Accounts       mongorepo.IAccountRepo
	AssistantUsage mongorepo.IAssistantUsageRepo
	Commands       mongorepo.IAssistantCommandRepo
	Pinger         drivers.IPinger
}

// NewMemoryRepositories returns fresh in-memory repositories (tests and STORE=memory).
func NewMemoryRepositories() *Repositories {
	r := &Repositories{Users: memory.NewUserRepo(), Spaces: memory.NewSpaceRepo(), Memberships: memory.NewMembershipRepo(),
		Entities: memory.NewEntityRepo(), Ops: memory.NewOpRepo(), OTPs: memory.NewOTPRepo(), Sessions: memory.NewSessionRepo(), AuthFailures: memory.NewAuthFailureRepo(),
		ChatSessions: memory.NewChatSessionRepo(), ChatMessages: memory.NewChatMessageRepo(), Connections: memory.NewConnectionRepo(),
		DMs: memory.NewDirectMessageRepo(), Cheers: memory.NewCheerRepo(), Challenges: memory.NewChallengeRepo(), AssistantUsage: memory.NewAssistantUsageRepo(), Commands: memory.NewAssistantCommandRepo(), Pinger: memory.Pinger{}}
	r.Accounts = memory.NewAccountRepo(r.Users, r.Spaces, r.Memberships, r.Entities, r.Ops, r.OTPs, r.Sessions, r.ChatSessions, r.ChatMessages,
		r.Connections, r.DMs, r.Cheers, r.Challenges, r.AssistantUsage, r.Commands)
	return r
}

// NewRepositories builds the repositories for cfg.StoreKind. For MongoDB it connects and pings, then
// ensures indexes in the background; the returned cleanup disconnects.
func NewRepositories(cfg *config.Store, log logger.ILogger) (*Repositories, func(), error) {
	if cfg.StoreKind == constants.StoreMemory {
		return NewMemoryRepositories(), func() {}, nil
	}
	ctx, cancel := context.WithTimeout(context.Background(), 30*time.Second)
	defer cancel()
	started := time.Now()
	db, err := drivers.NewMongoDB(ctx, cfg.MongoURI, cfg.MongoDB)
	if err != nil {
		return nil, nil, err
	}
	log.Info(ctx, "mongo connected", map[string]any{"ms": time.Since(started).Milliseconds()})
	// Index creation is idempotent and the indexes already exist after the first start, so a cold start (Vercel scales
	// to zero) must not make its first request wait for it.
	go func() {
		ictx, icancel := context.WithTimeout(context.Background(), 2*time.Minute)
		defer icancel()
		began := time.Now()
		if err := mongorepo.EnsureIndexes(ictx, db); err != nil {
			log.Error(ictx, "ensure indexes failed", map[string]any{"err": err.Error()})
			return
		}
		log.Info(ictx, "indexes ensured", map[string]any{"ms": time.Since(began).Milliseconds()})
	}()
	cleanup := func() {
		c, cancel := context.WithTimeout(context.Background(), 5*time.Second)
		defer cancel()
		_ = db.Close(c)
	}
	return &Repositories{
		Users: mongorepo.NewUserRepo(db, log), Spaces: mongorepo.NewSpaceRepo(db, log),
		Memberships: mongorepo.NewMembershipRepo(db, log), Entities: mongorepo.NewEntityRepo(db, log),
		Ops: mongorepo.NewOpRepo(db, log), OTPs: mongorepo.NewOTPRepo(db, log), Sessions: mongorepo.NewSessionRepo(db, log),
		AuthFailures: mongorepo.NewAuthFailureRepo(db, log),
		ChatSessions: mongorepo.NewChatSessionRepo(db, log), ChatMessages: mongorepo.NewChatMessageRepo(db, log),
		Connections:    mongorepo.NewConnectionRepo(db, log),
		DMs:            mongorepo.NewDirectMessageRepo(db, log),
		Cheers:         mongorepo.NewCheerRepo(db, log),
		Challenges:     mongorepo.NewChallengeRepo(db, log),
		Accounts:       mongorepo.NewAccountRepo(db, log),
		AssistantUsage: mongorepo.NewAssistantUsageRepo(db, log),
		Commands:       mongorepo.NewAssistantCommandRepo(db, log),
		Pinger:         db,
	}, cleanup, nil
}
