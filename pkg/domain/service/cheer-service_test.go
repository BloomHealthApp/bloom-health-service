package service

import (
	"context"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/require"

	"github.com/BloomHealthApp/bloom-health-service/pkg/constants"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/request"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	"github.com/BloomHealthApp/bloom-health-service/pkg/drivers"
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/cheerkind"
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/userrole"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils/clock"
)

type cheerMocks struct {
	users  *mongorepo.MockIUserRepo
	conns  *mongorepo.MockIConnectionRepo
	cheers *mongorepo.MockICheerRepo
	push   *drivers.MockIPushSender
}

func createCheerService(ctrl *gomock.Controller, setup func(m *cheerMocks)) ICheerService {
	m := &cheerMocks{users: mongorepo.NewMockIUserRepo(ctrl), conns: mongorepo.NewMockIConnectionRepo(ctrl),
		cheers: mongorepo.NewMockICheerRepo(ctrl), push: drivers.NewMockIPushSender(ctrl)}
	setup(m)
	return NewCheerService(logger.NewDiscard(), m.users, m.conns, m.cheers, m.push, clock.NewFake())
}

func TestCheerOnlyReachesFriends(t *testing.T) {
	soon := time.Now().Add(time.Hour)
	cases := map[string]func(m *cheerMocks){
		"stranger": func(m *cheerMocks) {
			m.conns.EXPECT().ByPair(gomock.Any(), "u1", "u2").Return(nil, apperrors.ErrRepoNotFound)
		},
		"pending request": func(m *cheerMocks) {
			m.conns.EXPECT().ByPair(gomock.Any(), "u1", "u2").Return(&dao.Connection{Status: dao.ConnectionPending}, nil)
		},
		"leaving": func(m *cheerMocks) {
			m.conns.EXPECT().ByPair(gomock.Any(), "u1", "u2").Return(&dao.Connection{PairKey: dao.PairKey("u1", "u2"), Status: dao.ConnectionAccepted}, nil)
			m.users.EXPECT().ByID(gomock.Any(), "u2").Return(&dao.User{ID: "u2", DeleteAfter: &soon}, nil)
		},
	}
	for name, setup := range cases {
		t.Run(name, func(t *testing.T) {
			svc := createCheerService(gomock.NewController(t), setup)
			_, herr := svc.Send(context.Background(), actorWithRole(userrole.Owner), &request.SendCheerReq{FriendID: "u2", Kind: cheerkind.Proud})
			require.Equal(t, 404, status(herr))
		})
	}
	svc := createCheerService(gomock.NewController(t), func(*cheerMocks) {})
	_, herr := svc.Send(context.Background(), actorWithRole(userrole.Owner), &request.SendCheerReq{FriendID: "u1", Kind: cheerkind.Proud})
	require.Equal(t, 404, status(herr), "not yourself")
}

func TestCheerStopsAtTheDailyCapPerFriend(t *testing.T) {
	svc := createCheerService(gomock.NewController(t), func(m *cheerMocks) {
		m.conns.EXPECT().ByPair(gomock.Any(), "u1", "u2").Return(&dao.Connection{PairKey: dao.PairKey("u1", "u2"), Status: dao.ConnectionAccepted}, nil)
		m.users.EXPECT().ByID(gomock.Any(), "u2").Return(&dao.User{ID: "u2"}, nil)
		m.cheers.EXPECT().CountSentSince(gomock.Any(), "u1", "u2", gomock.Any()).Return(constants.CheerDailyCap, nil)
	})
	_, herr := svc.Send(context.Background(), actorWithRole(userrole.Owner), &request.SendCheerReq{FriendID: "u2", Kind: cheerkind.HighFive})
	require.Equal(t, 429, status(herr))
}

func TestReceivedCheersOnlyFromCurrentFriends(t *testing.T) {
	now := time.Now()
	read := now
	soon := now.Add(time.Hour)
	svc := createCheerService(gomock.NewController(t), func(m *cheerMocks) {
		m.conns.EXPECT().ListForUser(gomock.Any(), "u1", gomock.Any()).Return([]dao.Connection{
			{PairKey: dao.PairKey("u1", "u2"), Status: dao.ConnectionAccepted},
			{PairKey: dao.PairKey("u1", "u3"), Status: dao.ConnectionPending},
			{PairKey: dao.PairKey("u1", "u4"), Status: dao.ConnectionAccepted},
		}, nil)
		m.cheers.EXPECT().Received(gomock.Any(), "u1", gomock.Any(), constants.MaxCheersListed).Return([]dao.Cheer{
			{ID: "c1", PairKey: dao.PairKey("u1", "u2"), From: "u2", To: "u1", Kind: cheerkind.Proud, CreatedAt: now},
			{ID: "c2", PairKey: dao.PairKey("u1", "u3"), From: "u3", To: "u1", Kind: cheerkind.Proud, CreatedAt: now},
			{ID: "c3", PairKey: dao.PairKey("u1", "u2"), From: "u2", To: "u1", Kind: cheerkind.Nudge, CreatedAt: now, ReadAt: &read},
			{ID: "c4", PairKey: dao.PairKey("u1", "u4"), From: "u4", To: "u1", Kind: cheerkind.KeepGoing, CreatedAt: now},
			{ID: "c5", PairKey: dao.PairKey("u1", "u5"), From: "u5", To: "u1", Kind: cheerkind.KeepGoing, CreatedAt: now},
		}, nil)
		// Each sender is looked up once.
		m.users.EXPECT().ByID(gomock.Any(), "u2").Return(&dao.User{ID: "u2", DisplayName: "Riya"}, nil).Times(1)
		m.users.EXPECT().ByID(gomock.Any(), "u4").Return(&dao.User{ID: "u4", DeleteAfter: &soon}, nil).Times(1)
	})
	got, herr := svc.Received(context.Background(), actorWithRole(userrole.Owner))
	require.Nil(t, herr)
	require.Len(t, got.Items, 2, "stranger, pending request and leaving account are left out")
	require.Equal(t, []string{"c1", "c3"}, []string{got.Items[0].ID, got.Items[1].ID})
	require.Equal(t, "Riya", got.Items[0].From.DisplayName)
	require.Nil(t, got.Items[0].From.Stats)
	require.Equal(t, 1, got.UnreadCount)
}

func TestCheerPushNamesTheSenderOnly(t *testing.T) {
	for kind, want := range map[string]string{
		cheerkind.KeepGoing: "Asha says keep going! 💪",
		cheerkind.Proud:     "Asha is proud of you 🌟",
		cheerkind.HighFive:  "Asha sent you a high five 🙌",
		cheerkind.Nudge:     "Asha is cheering you on to check in today 🌱",
	} {
		require.Equal(t, want, cheerkind.PushBody(kind, "Asha"))
	}
}
