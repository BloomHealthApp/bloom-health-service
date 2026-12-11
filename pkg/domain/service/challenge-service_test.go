package service

import (
	"context"
	"testing"

	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/require"

	"github.com/BloomHealthApp/bloom-health-service/pkg/constants"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/bo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/request"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	"github.com/BloomHealthApp/bloom-health-service/pkg/drivers"
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/challengestatus"
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/userrole"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils/clock"
)

type challengeMocks struct {
	users      *mongorepo.MockIUserRepo
	conns      *mongorepo.MockIConnectionRepo
	challenges *mongorepo.MockIChallengeRepo
	stats      *MockIStatsService
	push       *drivers.MockIPushSender
}

func createChallengeService(ctrl *gomock.Controller, setup func(m *challengeMocks)) IChallengeService {
	m := &challengeMocks{users: mongorepo.NewMockIUserRepo(ctrl), conns: mongorepo.NewMockIConnectionRepo(ctrl),
		challenges: mongorepo.NewMockIChallengeRepo(ctrl), stats: NewMockIStatsService(ctrl), push: drivers.NewMockIPushSender(ctrl)}
	setup(m)
	return NewChallengeService(logger.NewDiscard(), m.users, m.conns, m.challenges, m.stats, m.push, clock.NewFake())
}

// friends makes u1 and u2 accepted friends, u2 an owner.
func (m *challengeMocks) friends() {
	m.conns.EXPECT().ByPair(gomock.Any(), "u1", "u2").Return(&dao.Connection{PairKey: dao.PairKey("u1", "u2"), Status: dao.ConnectionAccepted}, nil).AnyTimes()
	m.users.EXPECT().ByID(gomock.Any(), "u2").Return(&dao.User{ID: "u2", DisplayName: "Riya Sen"}, nil).AnyTimes()
}

func conflictReason(t *testing.T, herr apperrors.IHttpError) string {
	t.Helper()
	require.Equal(t, 409, status(herr))
	reason, _ := herr.(*apperrors.HttpError).Details["reason"].(string)
	return reason
}

func TestChallengeCreateRefusesAViewerFriendAndTheOpenLimit(t *testing.T) {
	req := &request.CreateChallengeReq{FriendID: "u2", Days: 7, HabitID: "h1"}
	svc := createChallengeService(gomock.NewController(t), func(m *challengeMocks) {
		m.friends()
		m.stats.EXPECT().OwnsSpace(gomock.Any(), "u2").Return(false, nil)
	})
	_, herr := svc.Create(context.Background(), actorWithRole(userrole.Owner), req)
	require.Equal(t, 404, status(herr), "a viewer friend looks like no friend")

	svc = createChallengeService(gomock.NewController(t), func(m *challengeMocks) {
		m.friends()
		m.stats.EXPECT().OwnsSpace(gomock.Any(), "u2").Return(true, nil)
		m.stats.EXPECT().ChallengeHabit(gomock.Any(), "u1", "h1").Return(&bo.ChallengeHabit{ID: "h1", Title: "Read"}, nil)
		m.challenges.EXPECT().PendingForPair(gomock.Any(), dao.PairKey("u1", "u2")).Return(false, nil)
		m.challenges.EXPECT().CountOpen(gomock.Any(), "u1", challengestatus.Pending, challengestatus.Active).Return(constants.MaxOpenChallenges, nil)
	})
	_, herr = svc.Create(context.Background(), actorWithRole(userrole.Owner), req)
	require.Equal(t, "challenge_limit", conflictReason(t, herr))
}

func TestChallengeAcceptChecksTheAcceptorsActiveLimit(t *testing.T) {
	pending := &dao.Challenge{ID: "c1", PairKey: dao.PairKey("u1", "u2"), CreatedBy: "u2", Days: 7, Status: challengestatus.Pending,
		Members: []dao.ChallengeMember{{UserID: "u2", HabitID: "h9"}, {UserID: "u1"}}}
	svc := createChallengeService(gomock.NewController(t), func(m *challengeMocks) {
		m.friends()
		m.challenges.EXPECT().ByID(gomock.Any(), "c1").Return(pending, nil)
		m.stats.EXPECT().ChallengeHabit(gomock.Any(), "u1", "h1").Return(&bo.ChallengeHabit{ID: "h1"}, nil)
		m.challenges.EXPECT().CountOpen(gomock.Any(), "u1", challengestatus.Active).Return(constants.MaxOpenChallenges, nil)
	})
	_, herr := svc.Accept(context.Background(), actorWithRole(userrole.Owner), &request.AcceptChallengeReq{ID: "c1", HabitID: "h1"})
	require.Equal(t, "challenge_limit", conflictReason(t, herr))
}

func TestChallengeCompletionLostToAnotherRequestSendsNoPush(t *testing.T) {
	active := &dao.Challenge{ID: "c1", PairKey: dao.PairKey("u1", "u2"), CreatedBy: "u1", Days: 7, Status: challengestatus.Active,
		StartDate: "2026-01-01", EndDate: "2026-01-07",
		Members: []dao.ChallengeMember{{UserID: "u1", HabitID: "h1"}, {UserID: "u2", HabitID: "h2"}}}
	completed := *active
	completed.Status = challengestatus.Completed
	svc := createChallengeService(gomock.NewController(t), func(m *challengeMocks) {
		m.friends()
		gomock.InOrder(
			m.challenges.EXPECT().ByID(gomock.Any(), "c1").Return(active, nil),
			m.challenges.EXPECT().ByID(gomock.Any(), "c1").Return(&completed, nil),
		)
		m.stats.EXPECT().HabitProgress(gomock.Any(), "u1", "h1", "2026-01-01", "2026-01-07").Return(&bo.HabitProgress{Today: "2026-02-01", DoneDates: []string{"2026-01-02"}}, nil)
		m.stats.EXPECT().HabitProgress(gomock.Any(), "u2", "h2", "2026-01-01", "2026-01-07").Return(&bo.HabitProgress{Today: "2026-02-01"}, nil)
		m.challenges.EXPECT().Replace(gomock.Any(), gomock.Any(), challengestatus.Active).Return(false, nil)
		// No push expectations: the request that won the update sent them.
	})
	got, herr := svc.Get(context.Background(), actorWithRole(userrole.Owner), "c1")
	require.Nil(t, herr)
	require.Equal(t, challengestatus.Completed, got.Status)
	require.Equal(t, 1, got.Me.DoneCount)
	require.False(t, got.Me.TodayDone)
}

func TestChallengeStaysActiveUntilBothMembersPassTheEnd(t *testing.T) {
	active := &dao.Challenge{ID: "c1", PairKey: dao.PairKey("u1", "u2"), CreatedBy: "u1", Days: 7, Status: challengestatus.Active,
		StartDate: "2026-01-01", EndDate: "2026-01-07",
		Members: []dao.ChallengeMember{{UserID: "u1", HabitID: "h1"}, {UserID: "u2", HabitID: "h2"}}}
	svc := createChallengeService(gomock.NewController(t), func(m *challengeMocks) {
		m.friends()
		m.challenges.EXPECT().ByID(gomock.Any(), "c1").Return(active, nil)
		// The friend is a timezone behind and still on the last day.
		m.stats.EXPECT().HabitProgress(gomock.Any(), "u1", "h1", gomock.Any(), gomock.Any()).Return(&bo.HabitProgress{Today: "2026-01-08"}, nil)
		m.stats.EXPECT().HabitProgress(gomock.Any(), "u2", "h2", gomock.Any(), gomock.Any()).Return(&bo.HabitProgress{Today: "2026-01-07", DoneDates: []string{"2026-01-07"}}, nil)
	})
	got, herr := svc.Get(context.Background(), actorWithRole(userrole.Owner), "c1")
	require.Nil(t, herr)
	require.Equal(t, challengestatus.Active, got.Status)
	require.True(t, got.Them.TodayDone)
}
