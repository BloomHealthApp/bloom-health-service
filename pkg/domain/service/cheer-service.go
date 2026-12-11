package service

import (
	"context"
	"strconv"

	"github.com/google/uuid"

	"github.com/BloomHealthApp/bloom-health-service/pkg/constants"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/bo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/request"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/response"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/helpers"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	"github.com/BloomHealthApp/bloom-health-service/pkg/drivers"
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/cheerkind"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils/clock"
)

// ICheerService handles cheers: one-tap encouragements between friends. A cheer carries only its kind, never habit or
// health data. Only accepted friends can cheer each other; anyone else gets the same 404.
type ICheerService interface {
	// Send saves a cheer to a friend and pushes it to their devices.
	Send(ctx context.Context, actor *bo.Actor, req *request.SendCheerReq) (*response.CheerSentResponse, apperrors.IHttpError)
	// Received lists the caller's cheers from current friends in the last 30 days, newest first.
	Received(ctx context.Context, actor *bo.Actor) (*response.CheersResponse, apperrors.IHttpError)
	// MarkRead marks every cheer the caller has received as read.
	MarkRead(ctx context.Context, actor *bo.Actor) apperrors.IHttpError
}

type cheerService struct {
	log         logger.ILogger
	users       mongorepo.IUserRepo
	connections mongorepo.IConnectionRepo
	cheers      mongorepo.ICheerRepo
	push        drivers.IPushSender
	clock       clock.Clock
}

func NewCheerService(log logger.ILogger, users mongorepo.IUserRepo, connections mongorepo.IConnectionRepo, cheers mongorepo.ICheerRepo,
	push drivers.IPushSender, clk clock.Clock) ICheerService {
	return &cheerService{log: log, users: users, connections: connections, cheers: cheers, push: push, clock: clk}
}

func (s *cheerService) Send(ctx context.Context, actor *bo.Actor, req *request.SendCheerReq) (*response.CheerSentResponse, apperrors.IHttpError) {
	me := actor.User.ID
	friend, pairKey, ok, err := acceptedFriend(ctx, s.users, s.connections, me, req.FriendID)
	if err != nil {
		return nil, internalErr(s.log, ctx, "cheer: friend lookup failed", err)
	}
	if !ok {
		return nil, apperrors.NotFoundError("friend not found")
	}
	now := s.clock.Now()
	dayStart, retry := utcDayStart(now)
	n, err := s.cheers.CountSentSince(ctx, me, friend.ID, dayStart)
	if err != nil {
		return nil, internalErr(s.log, ctx, "cheer: daily count failed", err)
	}
	if n >= constants.CheerDailyCap {
		return nil, apperrors.TooManyRequestsError("you've sent plenty of cheers today, try again tomorrow", strconv.Itoa(retry))
	}
	c := &dao.Cheer{ID: uuid.NewString(), PairKey: pairKey, From: me, To: friend.ID, Kind: req.Kind, CreatedAt: now}
	if err := s.cheers.Insert(ctx, c); err != nil {
		return nil, internalErr(s.log, ctx, "cheer: insert failed", err)
	}
	pushToUser(ctx, s.log, s.users, s.push, friend, cheerkind.PushBody(c.Kind, firstName(actor.User)), map[string]string{"type": "cheer", "from": me})
	return &response.CheerSentResponse{ID: c.ID, Kind: c.Kind, CreatedAt: c.CreatedAt}, nil
}

func (s *cheerService) Received(ctx context.Context, actor *bo.Actor) (*response.CheersResponse, apperrors.IHttpError) {
	me := actor.User.ID
	conns, err := s.connections.ListForUser(ctx, me, constants.MaxConnectionsListed)
	if err != nil {
		return nil, internalErr(s.log, ctx, "cheer: connections failed", err)
	}
	// Only current friends: cheers whose deletion after an unfriend failed must not show.
	friends := map[string]bool{}
	for i := range conns {
		if conns[i].Status == dao.ConnectionAccepted {
			friends[conns[i].PairKey] = true
		}
	}
	// The TTL index can lag, so older cheers are filtered here too.
	cheers, err := s.cheers.Received(ctx, me, s.clock.Now().Add(-constants.CheerRetention), constants.MaxCheersListed)
	if err != nil {
		return nil, internalErr(s.log, ctx, "cheer: list failed", err)
	}
	out := &response.CheersResponse{Items: []response.CheerResponse{}}
	senders := map[string]*dao.User{}
	for i := range cheers {
		c := &cheers[i]
		if !friends[c.PairKey] {
			continue
		}
		u, seen := senders[c.From]
		if !seen {
			u, err = s.users.ByID(ctx, c.From)
			if err != nil && !apperrors.IsNotFound(err) {
				return nil, internalErr(s.log, ctx, "cheer: user lookup failed", err)
			}
			if u != nil && u.PendingDeletion() {
				u = nil
			}
			senders[c.From] = u
		}
		if u == nil {
			continue
		}
		item := helpers.CheerResponse(c, u)
		if !item.Read {
			out.UnreadCount++
		}
		out.Items = append(out.Items, item)
	}
	return out, nil
}

func (s *cheerService) MarkRead(ctx context.Context, actor *bo.Actor) apperrors.IHttpError {
	if err := s.cheers.MarkAllRead(ctx, actor.User.ID, s.clock.Now()); err != nil {
		return internalErr(s.log, ctx, "cheer: mark read failed", err)
	}
	return nil
}
