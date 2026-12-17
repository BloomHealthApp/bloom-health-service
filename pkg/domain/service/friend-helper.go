package service

import (
	"context"
	"strings"
	"time"

	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	"github.com/BloomHealthApp/bloom-health-service/pkg/drivers"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
)

// acceptedFriend is friendID's account and the pair key when they are me's accepted friend. ok is false for anyone
// else (yourself, an unknown id, a stranger, a pending request, an account pending deletion), so callers can answer
// all of them with the same 404.
func acceptedFriend(ctx context.Context, users mongorepo.IUserRepo, connections mongorepo.IConnectionRepo, me, friendID string) (
	friend *dao.User, pairKey string, ok bool, err error) {
	if friendID == "" || friendID == me {
		return nil, "", false, nil
	}
	c, err := connections.ByPair(ctx, me, friendID)
	if apperrors.IsNotFound(err) {
		return nil, "", false, nil
	}
	if err != nil {
		return nil, "", false, err
	}
	if c.Status != dao.ConnectionAccepted {
		return nil, "", false, nil
	}
	u, err := users.ByID(ctx, friendID)
	if apperrors.IsNotFound(err) {
		return nil, "", false, nil
	}
	if err != nil {
		return nil, "", false, err
	}
	if u.PendingDeletion() {
		return nil, "", false, nil
	}
	return u, c.PairKey, true, nil
}

// firstName is the first word of u's display name, for push text.
func firstName(u *dao.User) string {
	if f := strings.Fields(u.DisplayName); len(f) > 0 {
		return f[0]
	}
	return "A friend"
}

// pushToUser sends body to every device of to. A failure is only logged, never returned, and tokens Expo reports as
// gone are dropped. Never put message text, habit or health data in body: it shows on the lock screen.
func pushToUser(ctx context.Context, log logger.ILogger, users mongorepo.IUserRepo, push drivers.IPushSender, to *dao.User,
	body string, data map[string]string) {
	if len(to.PushTokens) == 0 {
		return
	}
	msgs := make([]drivers.PushMessage, 0, len(to.PushTokens))
	for _, t := range to.PushTokens {
		msgs = append(msgs, drivers.PushMessage{To: t.Token, Title: "LittleBy", Body: body, Data: data, ChannelID: "messages", Sound: "default"})
	}
	pctx, cancel := context.WithTimeout(ctx, 3*time.Second)
	defer cancel()
	res, err := push.Send(pctx, msgs)
	if err != nil {
		log.Warn(ctx, "push failed", map[string]any{"type": data["type"], "err": err.Error()})
		return
	}
	if len(res.Unregistered) > 0 {
		if err := users.RemovePushTokens(ctx, res.Unregistered); err != nil {
			log.Warn(ctx, "stale push token cleanup failed", map[string]any{"err": err.Error()})
		}
	}
}

// utcDayStart is the start of now's UTC day and how many seconds remain until the next one, for daily caps.
func utcDayStart(now time.Time) (time.Time, int) {
	n := now.UTC()
	start := time.Date(n.Year(), n.Month(), n.Day(), 0, 0, 0, 0, time.UTC)
	return start, int(start.Add(24*time.Hour).Sub(n).Seconds()) + 1
}
