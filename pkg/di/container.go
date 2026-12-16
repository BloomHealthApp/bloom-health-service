//go:generate go run github.com/google/wire/cmd/wire
//go:build wireinject
// +build wireinject

package di

import (
	"github.com/google/wire"

	"github.com/BloomHealthApp/bloom-health-service/config"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/service"
	"github.com/BloomHealthApp/bloom-health-service/pkg/drivers"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/transport/llm"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/transport/smtp"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils/clock"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils/ratelimit"
)

// services are shared by the production and the test injector.
var services = wire.NewSet(
	service.NewAuthService,
	service.NewUserService,
	service.NewHabitService,
	service.NewDailyLogService,
	service.NewWorkoutService,
	service.NewPeriodService,
	service.NewSettingsService,
	service.NewSyncService,
	service.NewStatsService,
	service.NewProvisionService,
	service.NewHealthService,
	service.NewChatService,
	service.NewConnectionService,
	service.NewDMService,
	service.NewCheerService,
	service.NewChallengeService,
	service.NewAssistantService,
)

var repositoryFields = wire.FieldsOf(new(*Repositories),
	"Users", "Spaces", "Memberships", "Entities", "Ops", "OTPs", "Sessions", "ChatSessions", "ChatMessages", "Connections", "DMs", "Cheers", "Challenges", "Accounts",
	"AssistantUsage", "Pinger")

var app = wire.NewSet(
	ratelimit.NewSet,
	services,
	repositoryFields,
	wire.Struct(new(appLogic), "*"),
	wire.Bind(new(AppInterface), new(*appLogic)),
)

// InitializeApp builds the production object graph from the environment.
func InitializeApp() (AppInterface, func(), error) {
	wire.Build(
		config.NewConfig,
		logger.NewLogger,
		clock.NewRealClock,
		smtp.NewMailer,
		drivers.NewGoogleVerifier,
		drivers.NewExpoPushSender,
		NewModelClient,
		NewRepositories,
		app,
	)
	return nil, nil, nil
}

// InitializeTestApp builds the graph from explicit dependencies (in-memory repositories, fake clock,
// capturing mailer, fake Google verifier) so tests exercise the real services and HTTP layer.
func InitializeTestApp(cfg *config.Store, log logger.ILogger, clk clock.Clock, mailer smtp.IMailer, google drivers.IGoogleVerifier,
	push drivers.IPushSender, model llm.IClient, repos *Repositories) (AppInterface, error) {
	wire.Build(app)
	return nil, nil
}
