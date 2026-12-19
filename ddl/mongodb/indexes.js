// Documented MongoDB index set for LittleBy. The service creates the same indexes at startup
// (pkg/infrastructure/mongorepo/common.go: EnsureIndexes); run this script manually to provision a
// database up front, e.g. when the application user has no createIndex privilege:
//
//   mongosh "$MONGODB_URI" --file ddl/mongodb/indexes.js
//
// Collections: users, memberships, sharedSpaces, habits, dailyHabitLogs, workoutSessions, settings, periods,
// appliedOperations, otpChallenges, authFailures, refreshSessions, counters (per-space sync sequence), chatSessions, chatMessages, assistantCommands,
// connections.
// Writes use single-document compare-and-swap on `version`; no multi-document transactions are needed.

const dbName = process.env.MONGODB_DB || "bubu_bloom";
const d = db.getSiblingDB(dbName);

// One user per lower-cased email.
d.users.createIndex({ emailLower: 1 }, { unique: true });
// One user per E.164 phone; partial so legacy users without a phone field do not collide.
d.users.createIndex({ phone: 1 }, { unique: true, partialFilterExpression: { phone: { $type: "string" } } });
// One user per linked Google account; partial so users who never used Google sign-in do not collide.
d.users.createIndex({ googleSub: 1 }, { unique: true, partialFilterExpression: { googleSub: { $type: "string" } } });
d.users.createIndex({ profileLinkCode: 1 }, { unique: true, partialFilterExpression: { profileLinkCode: { $type: "string" } } });
// Accounts scheduled for deletion (DELETE /v1/me); the daily purge finds the due ones by it.
d.users.createIndex({ deleteAfter: 1 }, { sparse: true });

// One membership per user per space; lookup by user on every authenticated request.
d.memberships.createIndex({ sharedSpaceId: 1, userId: 1 }, { unique: true });
d.memberships.createIndex({ userId: 1 });

// Entity collections: sync pull cursor is (spaceId, seq).
["habits", "dailyHabitLogs", "workoutSessions", "settings", "periods"].forEach((c) => {
  d[c].createIndex({ spaceId: 1, seq: 1 });
});
// Daily logs are unique per habit and local date within a space.
d.dailyHabitLogs.createIndex({ spaceId: 1, "data.habitId": 1, "data.localDate": 1 }, { unique: true });
d.dailyHabitLogs.createIndex({ spaceId: 1, "data.localDate": 1 });
d.workoutSessions.createIndex({ spaceId: 1, "data.localDate": 1 });
// Periods (private to the space owner; filtered out of viewer reads in the service layer).
d.periods.createIndex({ spaceId: 1, "data.startDate": 1 });

// Idempotency records for sync operations, retained 60 days (>= 30 days required by the contract).
d.appliedOperations.createIndex({ createdAt: 1 }, { expireAfterSeconds: 60 * 60 * 24 * 60 });

// One-time codes expire at expiresAt; refresh sessions are hashed, unique and expire at expiresAt.
// Challenges are keyed by challengeId (_id); the (email, createdAt) index serves the resend cooldown lookup.
d.otpChallenges.createIndex({ expiresAt: 1 }, { expireAfterSeconds: 0 });
d.otpChallenges.createIndex({ email: 1, createdAt: 1 });
d.authFailures.createIndex({ expiresAt: 1 }, { expireAfterSeconds: 0 });
d.refreshSessions.createIndex({ tokenHash: 1 }, { unique: true });
d.refreshSessions.createIndex({ familyId: 1 });
d.refreshSessions.createIndex({ expiresAt: 1 }, { expireAfterSeconds: 0 });

// AI chat (shared with bloom-health-task-worker, see docs/chat-contract.md): sessions listed per user by
// recency; messages unique per (sessionId, idx); (status, runAt, createdAt) serves the worker's claim
// query; (userId, role, createdAt) serves the daily message cap.
d.chatSessions.createIndex({ userId: 1, updatedAt: -1 });
// Deleted sessions (deletedAt set, title cleared, messages already erased) expire after 7 days; null deletedAt never expires.
d.chatSessions.createIndex({ deletedAt: 1 }, { expireAfterSeconds: 7 * 24 * 3600 });
d.chatMessages.createIndex({ sessionId: 1, idx: 1 }, { unique: true });
d.chatMessages.createIndex({ status: 1, runAt: 1, createdAt: 1 });
d.assistantUsage.createIndex({ userId: 1 });
d.assistantUsage.createIndex({ expiresAt: 1 }, { expireAfterSeconds: 0 });
d.assistantCommands.createIndex({ status: 1, runAt: 1, createdAt: 1 });
d.assistantCommands.createIndex({ userId: 1 });
d.assistantCommands.createIndex({ expiresAt: 1 }, { expireAfterSeconds: 0 });
d.chatMessages.createIndex({ userId: 1, role: 1, createdAt: 1 });

// Friends: one connection per pair (pairKey is the two user ids sorted), lists by either side, and declined-request
// cooldown markers expire at expiresAt (pending and accepted connections have none, so they never expire).
d.connections.createIndex({ pairKey: 1 }, { unique: true });
d.connections.createIndex({ requesterId: 1, status: 1 });
d.connections.createIndex({ addresseeId: 1, status: 1 });
d.connections.createIndex({ expiresAt: 1 }, { expireAfterSeconds: 0 });

// Messages between friends: one thread per pair (_id is the pair key), messages numbered per thread.
// Push tokens live in users.pushTokens; this finds who holds one.
d.users.createIndex({ "pushTokens.token": 1 }, { sparse: true });
d.dmThreads.createIndex({ members: 1, "last.createdAt": -1 });
d.directMessages.createIndex({ pairKey: 1, seq: 1 }, { unique: true });
d.directMessages.createIndex({ senderId: 1, createdAt: 1 });

// Cheers between friends: received list, daily cap per friend, unfriend cascade, 30-day TTL.
d.cheers.createIndex({ to: 1, createdAt: -1 });
d.cheers.createIndex({ from: 1, to: 1, createdAt: 1 });
d.cheers.createIndex({ pairKey: 1 });
d.cheers.createIndex({ createdAt: 1 }, { expireAfterSeconds: 2592000 });

// Challenges between friends: a user's list and open count, the pair's pending invite and unfriend cascade, and a
// 30-day TTL on endedAt (open challenges have no endedAt, so they never expire).
d.challenges.createIndex({ "members.userId": 1, createdAt: -1 });
d.challenges.createIndex({ pairKey: 1, status: 1 });
d.challenges.createIndex({ endedAt: 1 }, { expireAfterSeconds: 2592000 });
