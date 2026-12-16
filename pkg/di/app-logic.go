// Package di wires the application with google/wire. AppLogic is the process-wide accessor the HTTP
// layer uses to reach services, the logger and the configuration.
package di

import (
	"github.com/BloomHealthApp/bloom-health-service/config"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/service"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils/clock"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils/ratelimit"
)

// AppLogic is set once at startup (cmd/server/main.go) or per test.
var AppLogic AppInterface

// AppInterface exposes every dependency the HTTP layer needs.
type AppInterface interface {
	GetLogger() logger.ILogger
	GetConfig() *config.Store
	GetClock() clock.Clock
	GetRateLimiters() *ratelimit.Set
	GetAuthService() service.IAuthService
	GetUserService() service.IUserService
	GetHabitService() service.IHabitService
	GetDailyLogService() service.IDailyLogService
	GetWorkoutService() service.IWorkoutService
	GetPeriodService() service.IPeriodService
	GetSettingsService() service.ISettingsService
	GetSyncService() service.ISyncService
	GetStatsService() service.IStatsService
	GetProvisionService() service.IProvisionService
	GetHealthService() service.IHealthService
	GetChatService() service.IChatService
	GetConnectionService() service.IConnectionService
	GetDMService() service.IDMService
	GetCheerService() service.ICheerService
	GetChallengeService() service.IChallengeService
	GetAssistantService() service.IAssistantService
}

type appLogic struct {
	logger     logger.ILogger
	config     *config.Store
	clock      clock.Clock
	limiters   *ratelimit.Set
	auth       service.IAuthService
	user       service.IUserService
	habit      service.IHabitService
	dailyLog   service.IDailyLogService
	workout    service.IWorkoutService
	period     service.IPeriodService
	settings   service.ISettingsService
	sync       service.ISyncService
	stats      service.IStatsService
	provision  service.IProvisionService
	health     service.IHealthService
	chat       service.IChatService
	connection service.IConnectionService
	dm         service.IDMService
	cheer      service.ICheerService
	challenge  service.IChallengeService
	assistant  service.IAssistantService
}

func (a *appLogic) GetLogger() logger.ILogger                        { return a.logger }
func (a *appLogic) GetConfig() *config.Store                         { return a.config }
func (a *appLogic) GetClock() clock.Clock                            { return a.clock }
func (a *appLogic) GetRateLimiters() *ratelimit.Set                  { return a.limiters }
func (a *appLogic) GetAuthService() service.IAuthService             { return a.auth }
func (a *appLogic) GetUserService() service.IUserService             { return a.user }
func (a *appLogic) GetHabitService() service.IHabitService           { return a.habit }
func (a *appLogic) GetDailyLogService() service.IDailyLogService     { return a.dailyLog }
func (a *appLogic) GetWorkoutService() service.IWorkoutService       { return a.workout }
func (a *appLogic) GetPeriodService() service.IPeriodService         { return a.period }
func (a *appLogic) GetSettingsService() service.ISettingsService     { return a.settings }
func (a *appLogic) GetSyncService() service.ISyncService             { return a.sync }
func (a *appLogic) GetStatsService() service.IStatsService           { return a.stats }
func (a *appLogic) GetProvisionService() service.IProvisionService   { return a.provision }
func (a *appLogic) GetHealthService() service.IHealthService         { return a.health }
func (a *appLogic) GetChatService() service.IChatService             { return a.chat }
func (a *appLogic) GetConnectionService() service.IConnectionService { return a.connection }
func (a *appLogic) GetDMService() service.IDMService                 { return a.dm }
func (a *appLogic) GetCheerService() service.ICheerService           { return a.cheer }
func (a *appLogic) GetChallengeService() service.IChallengeService   { return a.challenge }
func (a *appLogic) GetAssistantService() service.IAssistantService   { return a.assistant }
