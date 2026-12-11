package service

import (
	"context"
	"strconv"
	"time"

	"github.com/google/uuid"

	"github.com/BloomHealthApp/bloom-health-service/pkg/constants"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/bo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/request"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/response"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/helpers"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	"github.com/BloomHealthApp/bloom-health-service/pkg/drivers"
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/challengestatus"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils/clock"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils/scoring"
)

// IChallengeService handles challenges: two friends each keep one of their own habits for 7 or 30 days and see each
// other's completed days. Only completion is shared, never values, missed days or rest days. Only accepted friends who
// both own a space can take part; everything else about a challenge is the same 404 for anyone but its two members.
type IChallengeService interface {
	// Create invites a friend and pushes the invite to them.
	Create(ctx context.Context, actor *bo.Actor, req *request.CreateChallengeReq) (*response.FriendChallengeResponse, apperrors.IHttpError)
	// Accept starts a pending challenge the caller was invited to, on the day after their local today.
	Accept(ctx context.Context, actor *bo.Actor, req *request.AcceptChallengeReq) (*response.FriendChallengeResponse, apperrors.IHttpError)
	// Decline turns down an invite the caller received.
	Decline(ctx context.Context, actor *bo.Actor, id string) apperrors.IHttpError
	// Leave cancels an open challenge (withdraws an invite, declines one, or leaves an active one). Ended ones are left as they are.
	Leave(ctx context.Context, actor *bo.Actor, id string) apperrors.IHttpError
	// List returns the caller's open challenges and those ended in the last 30 days, newest first.
	List(ctx context.Context, actor *bo.Actor) (*response.FriendChallengesResponse, apperrors.IHttpError)
	// Get returns one of the caller's challenges.
	Get(ctx context.Context, actor *bo.Actor, id string) (*response.FriendChallengeResponse, apperrors.IHttpError)
}

type challengeService struct {
	log         logger.ILogger
	users       mongorepo.IUserRepo
	connections mongorepo.IConnectionRepo
	challenges  mongorepo.IChallengeRepo
	stats       IStatsService
	push        drivers.IPushSender
	clock       clock.Clock
}

func NewChallengeService(log logger.ILogger, users mongorepo.IUserRepo, connections mongorepo.IConnectionRepo,
	challenges mongorepo.IChallengeRepo, stats IStatsService, push drivers.IPushSender, clk clock.Clock) IChallengeService {
	return &challengeService{log: log, users: users, connections: connections, challenges: challenges, stats: stats, push: push, clock: clk}
}

func challengeConflict(reason, msg string) apperrors.IHttpError {
	return apperrors.ConflictError(msg, map[string]any{"reason": reason})
}

func challengePushData(id string) map[string]string {
	return map[string]string{"type": "challenge", "id": id}
}

func (s *challengeService) Create(ctx context.Context, actor *bo.Actor, req *request.CreateChallengeReq) (*response.FriendChallengeResponse, apperrors.IHttpError) {
	me := actor.User.ID
	friend, pairKey, ok, err := acceptedFriend(ctx, s.users, s.connections, me, req.FriendID)
	if err != nil {
		return nil, internalErr(s.log, ctx, "challenge: friend lookup failed", err)
	}
	if ok {
		ok, err = s.stats.OwnsSpace(ctx, friend.ID)
		if err != nil {
			return nil, internalErr(s.log, ctx, "challenge: friend space lookup failed", err)
		}
	}
	if !ok {
		return nil, apperrors.NotFoundError("friend not found")
	}
	habit, err := s.stats.ChallengeHabit(ctx, me, req.HabitID)
	if err != nil {
		return nil, internalErr(s.log, ctx, "challenge: habit lookup failed", err)
	}
	if habit == nil {
		return nil, apperrors.NotFoundError("habit not found")
	}
	pending, err := s.challenges.PendingForPair(ctx, pairKey)
	if err != nil {
		return nil, internalErr(s.log, ctx, "challenge: pending lookup failed", err)
	}
	if pending {
		return nil, challengeConflict("challenge_pending", "there's already an invite waiting between you two")
	}
	if herr := s.checkOpenLimit(ctx, me, challengestatus.Pending, challengestatus.Active); herr != nil {
		return nil, herr
	}
	c := &dao.Challenge{ID: uuid.NewString(), PairKey: pairKey, CreatedBy: me, Days: req.Days, Status: challengestatus.Pending,
		Members:   []dao.ChallengeMember{{UserID: me, HabitID: habit.ID, HabitTitle: habit.Title, HabitIcon: habit.Icon}, {UserID: friend.ID}},
		CreatedAt: s.clock.Now()}
	if err := s.challenges.Insert(ctx, c); err != nil {
		return nil, internalErr(s.log, ctx, "challenge: insert failed", err)
	}
	// The habit stays out of the push: it shows on the lock screen.
	pushToUser(ctx, s.log, s.users, s.push, friend,
		firstName(actor.User)+" challenged you to a "+strconv.Itoa(c.Days)+"-day habit challenge 🏁", challengePushData(c.ID))
	return s.view(ctx, c, actor.User, friend)
}

func (s *challengeService) checkOpenLimit(ctx context.Context, userID string, statuses ...string) apperrors.IHttpError {
	n, err := s.challenges.CountOpen(ctx, userID, statuses...)
	if err != nil {
		return internalErr(s.log, ctx, "challenge: open count failed", err)
	}
	if n >= constants.MaxOpenChallenges {
		return challengeConflict("challenge_limit", "you're already in "+strconv.Itoa(constants.MaxOpenChallenges)+" challenges")
	}
	return nil
}

// member loads challenge id for the caller with the friend's account. It is a 404 unless the caller is a member and
// the two are still friends.
func (s *challengeService) member(ctx context.Context, me, id string) (*dao.Challenge, *dao.User, apperrors.IHttpError) {
	c, err := s.challenges.ByID(ctx, id)
	if apperrors.IsNotFound(err) {
		return nil, nil, apperrors.NotFoundError("challenge not found")
	}
	if err != nil {
		return nil, nil, internalErr(s.log, ctx, "challenge: lookup failed", err)
	}
	other := c.Other(me)
	if c.Member(me) == nil || other == nil {
		return nil, nil, apperrors.NotFoundError("challenge not found")
	}
	friend, _, ok, err := acceptedFriend(ctx, s.users, s.connections, me, other.UserID)
	if err != nil {
		return nil, nil, internalErr(s.log, ctx, "challenge: friend lookup failed", err)
	}
	if !ok {
		return nil, nil, apperrors.NotFoundError("challenge not found")
	}
	return c, friend, nil
}

func (s *challengeService) Accept(ctx context.Context, actor *bo.Actor, req *request.AcceptChallengeReq) (*response.FriendChallengeResponse, apperrors.IHttpError) {
	me := actor.User.ID
	c, friend, herr := s.member(ctx, me, req.ID)
	if herr != nil {
		return nil, herr
	}
	if c.CreatedBy == me {
		return nil, apperrors.ForbiddenError("only the invited friend can accept")
	}
	if c.Status != challengestatus.Pending {
		return nil, challengeConflict("challenge_not_pending", "this challenge isn't waiting for an answer")
	}
	habit, err := s.stats.ChallengeHabit(ctx, me, req.HabitID)
	if err != nil {
		return nil, internalErr(s.log, ctx, "challenge: habit lookup failed", err)
	}
	if habit == nil {
		return nil, apperrors.NotFoundError("habit not found")
	}
	if herr := s.checkOpenLimit(ctx, me, challengestatus.Active); herr != nil {
		return nil, herr
	}
	today, _ := time.Parse(utils.DateLayout, scoring.LocalDate(s.clock.Now(), actor.User.Timezone))
	start := today.AddDate(0, 0, 1)
	m := c.Member(me)
	m.HabitID, m.HabitTitle, m.HabitIcon = habit.ID, habit.Title, habit.Icon
	c.Status = challengestatus.Active
	c.StartDate = start.Format(utils.DateLayout)
	c.EndDate = start.AddDate(0, 0, c.Days-1).Format(utils.DateLayout)
	won, err := s.challenges.Replace(ctx, c, challengestatus.Pending)
	if err != nil {
		return nil, internalErr(s.log, ctx, "challenge: accept failed", err)
	}
	if !won {
		return nil, challengeConflict("challenge_not_pending", "this challenge isn't waiting for an answer")
	}
	pushToUser(ctx, s.log, s.users, s.push, friend,
		firstName(actor.User)+" accepted your "+strconv.Itoa(c.Days)+"-day challenge 💪", challengePushData(c.ID))
	return s.view(ctx, c, actor.User, friend)
}

func (s *challengeService) Decline(ctx context.Context, actor *bo.Actor, id string) apperrors.IHttpError {
	me := actor.User.ID
	c, _, herr := s.member(ctx, me, id)
	if herr != nil {
		return herr
	}
	if c.CreatedBy == me {
		return apperrors.ForbiddenError("only the invited friend can decline")
	}
	return s.end(ctx, c, challengestatus.Pending, challengestatus.Declined)
}

func (s *challengeService) Leave(ctx context.Context, actor *bo.Actor, id string) apperrors.IHttpError {
	me := actor.User.ID
	c, _, herr := s.member(ctx, me, id)
	if herr != nil {
		return herr
	}
	switch {
	case c.Status == challengestatus.Pending && c.CreatedBy != me:
		return s.end(ctx, c, challengestatus.Pending, challengestatus.Declined)
	case challengestatus.Open(c.Status):
		return s.end(ctx, c, c.Status, challengestatus.Cancelled)
	default:
		return nil
	}
}

// end moves c from status from to the ended status to, unless something else changed it first.
func (s *challengeService) end(ctx context.Context, c *dao.Challenge, from, to string) apperrors.IHttpError {
	if c.Status != from {
		return challengeConflict("challenge_not_pending", "this challenge isn't waiting for an answer")
	}
	now := s.clock.Now()
	c.Status, c.EndedAt = to, &now
	won, err := s.challenges.Replace(ctx, c, from)
	if err != nil {
		return internalErr(s.log, ctx, "challenge: end failed", err)
	}
	if !won {
		return challengeConflict("challenge_changed", "this challenge just changed, refresh and try again")
	}
	return nil
}

func (s *challengeService) List(ctx context.Context, actor *bo.Actor) (*response.FriendChallengesResponse, apperrors.IHttpError) {
	me := actor.User.ID
	conns, err := s.connections.ListForUser(ctx, me, constants.MaxConnectionsListed)
	if err != nil {
		return nil, internalErr(s.log, ctx, "challenge: connections failed", err)
	}
	// Only current friends: challenges whose deletion after an unfriend failed must not show.
	friends := map[string]bool{}
	for i := range conns {
		if conns[i].Status == dao.ConnectionAccepted {
			friends[conns[i].PairKey] = true
		}
	}
	items, err := s.challenges.ForUser(ctx, me, s.clock.Now().Add(-constants.ChallengeEndedRetention), constants.MaxChallengesListed)
	if err != nil {
		return nil, internalErr(s.log, ctx, "challenge: list failed", err)
	}
	out := &response.FriendChallengesResponse{Items: []response.FriendChallengeResponse{}}
	for i := range items {
		c := &items[i]
		other := c.Other(me)
		if !friends[c.PairKey] || other == nil {
			continue
		}
		friend, err := s.users.ByID(ctx, other.UserID)
		if apperrors.IsNotFound(err) || (err == nil && friend.PendingDeletion()) {
			continue
		}
		if err != nil {
			return nil, internalErr(s.log, ctx, "challenge: user lookup failed", err)
		}
		v, herr := s.view(ctx, c, actor.User, friend)
		if herr != nil {
			return nil, herr
		}
		out.Items = append(out.Items, *v)
	}
	return out, nil
}

func (s *challengeService) Get(ctx context.Context, actor *bo.Actor, id string) (*response.FriendChallengeResponse, apperrors.IHttpError) {
	c, friend, herr := s.member(ctx, actor.User.ID, id)
	if herr != nil {
		return nil, herr
	}
	return s.view(ctx, c, actor.User, friend)
}

// view renders c for me with both sides' progress, completing it first once both members' local dates are past
// its end.
func (s *challengeService) view(ctx context.Context, c *dao.Challenge, me, friend *dao.User) (*response.FriendChallengeResponse, apperrors.IHttpError) {
	var mine, theirs *bo.HabitProgress
	if c.StartDate != "" && (c.Status == challengestatus.Active || c.Status == challengestatus.Completed || c.Status == challengestatus.Cancelled) {
		var err error
		if mine, err = s.stats.HabitProgress(ctx, me.ID, c.Member(me.ID).HabitID, c.StartDate, c.EndDate); err != nil {
			return nil, internalErr(s.log, ctx, "challenge: progress failed", err)
		}
		if theirs, err = s.stats.HabitProgress(ctx, friend.ID, c.Other(me.ID).HabitID, c.StartDate, c.EndDate); err != nil {
			return nil, internalErr(s.log, ctx, "challenge: progress failed", err)
		}
		if c.Status == challengestatus.Active && mine.Today > c.EndDate && theirs.Today > c.EndDate {
			if herr := s.complete(ctx, c, me, friend); herr != nil {
				return nil, herr
			}
		}
	}
	out := helpers.FriendChallengeResponse(c, me.ID, friend, mine, theirs)
	return &out, nil
}

// complete marks an active challenge completed and tells both members. Only the request that wins the status change
// sends the pushes; a loser reloads what the winner saved.
func (s *challengeService) complete(ctx context.Context, c *dao.Challenge, me, friend *dao.User) apperrors.IHttpError {
	now := s.clock.Now()
	done := *c
	done.Status, done.EndedAt = challengestatus.Completed, &now
	won, err := s.challenges.Replace(ctx, &done, challengestatus.Active)
	if err != nil {
		return internalErr(s.log, ctx, "challenge: complete failed", err)
	}
	if !won {
		cur, err := s.challenges.ByID(ctx, c.ID)
		if err != nil {
			return internalErr(s.log, ctx, "challenge: reload failed", err)
		}
		*c = *cur
		return nil
	}
	*c = done
	days := strconv.Itoa(c.Days)
	pushToUser(ctx, s.log, s.users, s.push, me, "Your "+days+"-day challenge with "+firstName(friend)+" is done 🎉", challengePushData(c.ID))
	pushToUser(ctx, s.log, s.users, s.push, friend, "Your "+days+"-day challenge with "+firstName(me)+" is done 🎉", challengePushData(c.ID))
	return nil
}
