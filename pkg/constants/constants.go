// Package constants groups values shared across layers.
package constants

import "time"

const (
	// RequestTimeout bounds each /v1 request, so a stuck database call fails fast with 503 instead of hanging until
	// the host kills it. 12s leaves room for a full 100-operation sync push and stays under the clients' 15s timeout.
	RequestTimeout = 12 * time.Second

	// ProfileLinkCodeLen is the length of the random base62 code in a profile link (about 71 bits).
	ProfileLinkCodeLen = 12
	// DeclinedRequestCooldown is how long a declined requester must wait before asking the same user again.
	DeclinedRequestCooldown = 7 * 24 * time.Hour
	// MaxConnectionsListed caps each list returned by GET /v1/connections.
	MaxConnectionsListed = 200

	// MaxBodyBytes is the request body limit (1 MiB).
	MaxBodyBytes = 1 << 20

	SettingsID = "settings"

	AccessTokenTTL  = 15 * time.Minute
	RefreshTokenTTL = 30 * 24 * time.Hour
	// RefreshReuseGrace is how long a just-rotated refresh token still works, for a phone that never got the reply.
	RefreshReuseGrace = 60 * time.Second
	OTPTTL            = 10 * time.Minute
	OTPMaxAttempts    = 5
	// AuthMaxFailures wrong codes for one account within AuthFailureWindow lock its sign-in, on every instance.
	AuthMaxFailures   = 10
	AuthFailureWindow = time.Hour

	MaxSyncOperations = 100
	MaxRangeDays      = 366
	DefaultPullLimit  = 500
	// SyncSettleWindow is how long after a seq is taken its write may still land (RequestTimeout plus margin). A pull
	// never moves its cursor past a missing seq that could still be written.
	SyncSettleWindow = 30 * time.Second
	MaxPullLimit     = 1000
	OpRetention      = 60 * 24 * time.Hour
	// DeletedChatRetention is how long a deleted chat session's empty tombstone is kept before MongoDB's TTL removes it.
	DeletedChatRetention = 7 * 24 * time.Hour
	// AccountDeletionGrace is how long a deleted account stays locked and restorable before it is erased.
	AccountDeletionGrace = 15 * 24 * time.Hour
	// PurgeBatch is how many due accounts one purge pass loads at a time.
	PurgeBatch = 50

	MaxChatContentChars   = 4000
	MaxChatTitleChars     = 80
	DefaultChatTitle      = "New chat"
	DefaultChatPageLimit  = 30
	MaxChatPageLimit      = 50
	MaxChatSessionsListed = 100
	// MaxDMChars is the longest message between friends, in runes.
	MaxDMChars = 1000
	// DefaultDMPageLimit and MaxDMPageLimit bound GET /dm/{userId}/messages.
	DefaultDMPageLimit = 30
	MaxDMPageLimit     = 100
	// DMDailyCap is how many messages one user can send per UTC day.
	DMDailyCap = 500
	// MaxDMUnreadCounted caps a chat's unread count, so counting stays cheap.
	MaxDMUnreadCounted = 99
	// MaxDMThreadsListed bounds the inbox.
	MaxDMThreadsListed = 200
	// MaxPushTokensPerUser keeps the newest devices only; older ones drop off.
	MaxPushTokensPerUser = 10
	// MaxPushTokenChars bounds a stored Expo push token.
	MaxPushTokenChars = 200
	// CheerDailyCap is how many cheers one user can send one friend per UTC day.
	CheerDailyCap = 5
	// CheerRetention is how long a cheer is kept; MongoDB's TTL removes older ones.
	CheerRetention = 30 * 24 * time.Hour
	// MaxCheersListed bounds GET /cheers.
	MaxCheersListed = 50
	// MaxOpenChallenges is how many pending or active challenges one user can be in at once.
	MaxOpenChallenges = 3
	// ChallengeEndedRetention is how long a finished, declined or cancelled challenge is kept; MongoDB's TTL removes
	// it after that.
	ChallengeEndedRetention = 30 * 24 * time.Hour
	// MaxChallengesListed bounds GET /challenges.
	MaxChallengesListed = 20
	// MaxAssistantActions caps the changes one spoken command can propose.
	MaxAssistantActions = 10
	// AssistantCommandWait is how long a command may stay unanswered; the worker claims nothing older.
	AssistantCommandWait = 30 * time.Second
	// AssistantCommandRetention is how long a queued command, with its text, is kept.
	AssistantCommandRetention = 10 * time.Minute
)

// Request header names understood by the generic-request-info middleware.
const (
	HeaderAuthorization = "Authorization"
	HeaderRequestID     = "X-Request-Id"
	HeaderDeviceID      = "X-Device-Id"
	HeaderClientType    = "X-Client-Type"
	HeaderAppVersion    = "X-App-Version"
	HeaderTimezone      = "X-Timezone"
)

// Environment names selected by ACTIVE_ENV.
const (
	EnvDev  = "DEV"
	EnvStag = "STAG"
	EnvProd = "PROD"
)

// Store kinds.
const (
	StoreMongo  = "mongo"
	StoreMemory = "memory"
)

// Mongo collection names.
const (
	CollUsers       = "users"
	CollSpaces      = "sharedSpaces"
	CollMemberships = "memberships"
	CollHabits      = "habits"
	CollDailyLogs   = "dailyHabitLogs"
	CollWorkouts    = "workoutSessions"
	CollSettings    = "settings"
	CollPeriods     = "periods"
	CollOps         = "appliedOperations"
	CollOTP         = "otpChallenges"
	CollSessions    = "refreshSessions"
	CollCounters    = "counters"
	// CollAuthFailures counts wrong sign-in codes per hashed email; documents expire at expiresAt.
	CollAuthFailures = "authFailures"
	// Chat collections are shared with bloom-health-task-worker (docs/chat-contract.md).
	CollChatSessions   = "chatSessions"
	CollChatMessages   = "chatMessages"
	CollConnections    = "connections"
	CollDMThreads      = "dmThreads"
	CollDMs            = "directMessages"
	CollCheers         = "cheers"
	CollChallenges     = "challenges"
	CollAssistantUsage = "assistantUsage"
	// CollAssistantCommands is the queue shared with bloom-health-task-worker.
	CollAssistantCommands = "assistantCommands"
)
