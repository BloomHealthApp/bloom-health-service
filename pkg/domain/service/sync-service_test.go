package service

import (
	"context"
	"errors"
	"fmt"
	"testing"
	"time"

	"github.com/golang/mock/gomock"
	"github.com/stretchr/testify/require"

	"github.com/BloomHealthApp/bloom-health-service/pkg/constants"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/bo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/request"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/entitytype"
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/opstatus"
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/userrole"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/logger"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils"
	"github.com/BloomHealthApp/bloom-health-service/pkg/utils/clock"
)

type syncMocks struct {
	entities *mongorepo.MockIEntityRepo
	ops      *mongorepo.MockIOpRepo
	clock    *clock.Fake
}

func createSyncService(ctrl *gomock.Controller, setup func(m *syncMocks)) (ISyncService, *syncMocks) {
	m := &syncMocks{entities: mongorepo.NewMockIEntityRepo(ctrl), ops: mongorepo.NewMockIOpRepo(ctrl), clock: clock.NewFake()}
	if setup != nil {
		setup(m)
	}
	return NewSyncService(logger.NewDiscard(), m.entities, m.ops, m.clock), m
}

func actorWithRole(role userrole.Role) *bo.Actor {
	return &bo.Actor{
		User:       &dao.User{ID: "u1", Timezone: "UTC"},
		Membership: &dao.Membership{ID: "m1", SpaceID: "space1", UserID: "u1", Role: role},
	}
}

func habitEntity(version int, updated time.Time) *dao.Entity {
	return &dao.Entity{ID: "h1", Type: entitytype.Habit, SpaceID: "space1", Version: version, CreatedAt: updated, UpdatedAt: updated,
		Data: map[string]any{"title": "Read", "trackingType": "boolean", "category": "custom", "targetComparison": "atLeast",
			"target": float64(1), "targetMax": nil, "unit": nil, "icon": "x", "schedule": map[string]any{"days": []any{}},
			"reminder": nil, "isActive": true, "sortOrder": float64(0), "isDefault": false}}
}

func TestApplyViewerGuardTouchesNothing(t *testing.T) {
	ctrl := gomock.NewController(t) // no expectations: any repo call fails the test
	svc, _ := createSyncService(ctrl, nil)
	res, herr := svc.Apply(context.Background(), actorWithRole(userrole.Viewer), bo.ApplyOp{
		OperationID: "op1", EntityType: entitytype.Habit, EntityID: "h1", Op: "delete", BaseVersion: 1})
	require.Nil(t, herr)
	require.Equal(t, opstatus.Rejected, res.Status)
	require.Equal(t, "forbidden", res.Reason)

	_, herr = svc.Push(context.Background(), actorWithRole(userrole.Viewer), &request.SyncPushReq{Operations: []request.PushOp{{OperationID: "op1"}}})
	require.NotNil(t, herr)
	require.Equal(t, apperrors.CodeForbidden, herr.GetCode())
}

func TestApplyIdempotency(t *testing.T) {
	ctx := context.Background()
	prior := &dao.OpRecord{OperationID: "op1", SpaceID: "space1", Status: opstatus.Applied, Entity: habitEntity(1, time.Now())}

	t.Run("replay of an applied operation is a duplicate and writes nothing", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		svc, _ := createSyncService(ctrl, func(m *syncMocks) { m.ops.EXPECT().Get(gomock.Any(), "op1").Return(prior, nil) })
		res, herr := svc.Apply(ctx, actorWithRole(userrole.Owner), bo.ApplyOp{OperationID: "op1", EntityType: entitytype.Habit, EntityID: "h1", Op: "upsert"})
		require.Nil(t, herr)
		require.Equal(t, opstatus.Duplicate, res.Status)
		require.Equal(t, 1, res.Entity.Version)
	})
	t.Run("replayed conflict stays a conflict", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		rec := &dao.OpRecord{OperationID: "op1", SpaceID: "space1", Status: opstatus.Conflict, Entity: habitEntity(2, time.Now())}
		svc, _ := createSyncService(ctrl, func(m *syncMocks) { m.ops.EXPECT().Get(gomock.Any(), "op1").Return(rec, nil) })
		res, _ := svc.Apply(ctx, actorWithRole(userrole.Owner), bo.ApplyOp{OperationID: "op1", EntityType: entitytype.Habit, EntityID: "h1", Op: "upsert"})
		require.Equal(t, opstatus.Conflict, res.Status)
	})
	t.Run("operation id from another space is rejected without leaking the record", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		other := *prior
		other.SpaceID = "space2"
		svc, _ := createSyncService(ctrl, func(m *syncMocks) { m.ops.EXPECT().Get(gomock.Any(), "op1").Return(&other, nil) })
		res, _ := svc.Apply(ctx, actorWithRole(userrole.Owner), bo.ApplyOp{OperationID: "op1", EntityType: entitytype.Habit, EntityID: "h1", Op: "upsert"})
		require.Equal(t, opstatus.Rejected, res.Status)
		require.Nil(t, res.Entity)
	})
	t.Run("lost race on the op record returns the stored outcome", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		svc, _ := createSyncService(ctrl, func(m *syncMocks) {
			gomock.InOrder(
				m.ops.EXPECT().Get(gomock.Any(), "op1").Return(nil, apperrors.ErrRepoNotFound),
				m.ops.EXPECT().Get(gomock.Any(), "op1").Return(prior, nil),
			)
			m.entities.EXPECT().Get(gomock.Any(), "space1", entitytype.Habit, "h1").Return(nil, apperrors.ErrRepoNotFound)
			m.entities.EXPECT().Save(gomock.Any(), gomock.Any()).Return(nil)
			m.ops.EXPECT().Save(gomock.Any(), gomock.Any()).Return(apperrors.ErrRepoConflict)
		})
		res, herr := svc.Apply(ctx, actorWithRole(userrole.Owner), bo.ApplyOp{OperationID: "op1", EntityType: entitytype.Habit, EntityID: "h1", Op: "upsert",
			Payload: map[string]any{"title": "Read", "trackingType": "boolean"}})
		require.Nil(t, herr)
		require.Equal(t, opstatus.Duplicate, res.Status)
	})
}

func TestApplyWrites(t *testing.T) {
	ctx := context.Background()
	owner := actorWithRole(userrole.Owner)
	create := bo.ApplyOp{EntityType: entitytype.Habit, EntityID: "h1", Op: "upsert", BaseVersion: 0,
		Payload: map[string]any{"title": " Read ", "trackingType": "boolean", "isDefault": true}}

	t.Run("create assigns version 1, trims input and protects server-only fields", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		var saved *dao.Entity
		svc, _ := createSyncService(ctrl, func(m *syncMocks) {
			m.entities.EXPECT().Get(gomock.Any(), "space1", entitytype.Habit, "h1").Return(nil, apperrors.ErrRepoNotFound)
			m.entities.EXPECT().Save(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, e *dao.Entity) error {
				saved = e
				return nil
			})
		})
		res, herr := svc.Apply(ctx, owner, create)
		require.Nil(t, herr)
		require.Equal(t, opstatus.Applied, res.Status)
		require.Equal(t, 1, saved.Version)
		require.Equal(t, "Read", saved.Data["title"])
		require.Equal(t, false, saved.Data["isDefault"])
		require.Equal(t, "space1", saved.SpaceID)
	})
	t.Run("stale base version is a conflict carrying the server record", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		svc, _ := createSyncService(ctrl, func(m *syncMocks) {
			m.entities.EXPECT().Get(gomock.Any(), "space1", entitytype.Habit, "h1").Return(habitEntity(3, time.Now()), nil)
		})
		res, herr := svc.Apply(ctx, owner, bo.ApplyOp{EntityType: entitytype.Habit, EntityID: "h1", Op: "upsert", BaseVersion: 1, Payload: map[string]any{"target": 5.0}})
		require.Nil(t, herr)
		require.Equal(t, opstatus.Conflict, res.Status)
		require.Equal(t, 3, res.Entity.Version)
	})
	t.Run("compare-and-swap failure at save time becomes a conflict with the current record", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		svc, _ := createSyncService(ctrl, func(m *syncMocks) {
			gomock.InOrder(
				m.entities.EXPECT().Get(gomock.Any(), "space1", entitytype.Habit, "h1").Return(habitEntity(1, time.Now()), nil),
				m.entities.EXPECT().Get(gomock.Any(), "space1", entitytype.Habit, "h1").Return(habitEntity(2, time.Now()), nil),
			)
			m.entities.EXPECT().Save(gomock.Any(), gomock.Any()).DoAndReturn(func(_ context.Context, e *dao.Entity) error {
				require.Equal(t, 2, e.Version, "writes version+1 and relies on CAS against version-1")
				return apperrors.ErrRepoConflict
			})
		})
		res, herr := svc.Apply(ctx, owner, bo.ApplyOp{EntityType: entitytype.Habit, EntityID: "h1", Op: "upsert", BaseVersion: 1, Payload: map[string]any{"target": 5.0}})
		require.Nil(t, herr)
		require.Equal(t, opstatus.Conflict, res.Status)
		require.Equal(t, 2, res.Entity.Version)
	})
	t.Run("mass-assignment of server fields is rejected", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		svc, _ := createSyncService(ctrl, func(m *syncMocks) {
			m.entities.EXPECT().Get(gomock.Any(), "space1", entitytype.Habit, "h1").Return(nil, apperrors.ErrRepoNotFound)
		})
		res, _ := svc.Apply(ctx, owner, bo.ApplyOp{EntityType: entitytype.Habit, EntityID: "h1", Op: "upsert",
			Payload: map[string]any{"title": "x", "trackingType": "boolean", "sharedSpaceId": "evil"}})
		require.Equal(t, opstatus.Rejected, res.Status)
		require.Contains(t, res.Reason, "validation_failed")
	})
	t.Run("repository failure is an internal error", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		svc, _ := createSyncService(ctrl, func(m *syncMocks) {
			m.entities.EXPECT().Get(gomock.Any(), "space1", entitytype.Habit, "h1").Return(nil, errors.New("boom"))
		})
		res, herr := svc.Apply(ctx, owner, create)
		require.Nil(t, res)
		require.NotNil(t, herr)
		require.Equal(t, apperrors.CodeInternal, herr.GetCode())
		require.NotContains(t, herr.Error(), "boom")
	})
	t.Run("daily log last-writer-wins when the client timestamp is newer", func(t *testing.T) {
		ctrl := gomock.NewController(t)
		today := time.Now().UTC().Format("2006-01-02")
		server := &dao.Entity{ID: "h1:" + today, Type: entitytype.DailyLog, SpaceID: "space1", Version: 2, UpdatedAt: time.Now().Add(-time.Hour),
			CreatedAt: time.Now().Add(-time.Hour), Data: map[string]any{"habitId": "h1", "localDate": today, "value": 1.0, "status": "complete", "note": nil}}
		svc, _ := createSyncService(ctrl, func(m *syncMocks) {
			m.entities.EXPECT().Get(gomock.Any(), "space1", entitytype.Habit, "h1").Return(habitEntity(1, time.Now()), nil)
			m.entities.EXPECT().Get(gomock.Any(), "space1", entitytype.DailyLog, "h1:"+today).Return(server, nil)
			m.entities.EXPECT().Save(gomock.Any(), gomock.Any()).Return(nil)
		})
		ts := time.Now().Add(time.Minute)
		res, herr := svc.Apply(ctx, owner, bo.ApplyOp{EntityType: entitytype.DailyLog, EntityID: "h1:" + today, Op: "upsert",
			BaseVersion: 1, Payload: map[string]any{"value": 0.0}, ClientTimestamp: &ts})
		require.Nil(t, herr)
		require.Equal(t, opstatus.Applied, res.Status)
		require.Equal(t, "lww", res.Resolved)
		require.Equal(t, 3, res.Entity.Version)
		require.Equal(t, "incomplete", res.Entity.Data["status"], "status recomputed from the habit target")
	})
}

func TestPushRecordsOutcomePerOperation(t *testing.T) {
	ctrl := gomock.NewController(t)
	svc, _ := createSyncService(ctrl, func(m *syncMocks) {
		m.ops.EXPECT().Get(gomock.Any(), "dup").Return(&dao.OpRecord{OperationID: "dup", SpaceID: "space1", Status: opstatus.Applied, Entity: habitEntity(1, time.Now())}, nil)
	})
	resp, herr := svc.Push(context.Background(), actorWithRole(userrole.Owner), &request.SyncPushReq{Operations: []request.PushOp{
		{OperationID: "", EntityType: entitytype.Habit},
		{OperationID: "dup", EntityType: entitytype.Habit, EntityID: "h1", Op: "upsert"},
	}})
	require.Nil(t, herr)
	require.Len(t, resp.Results, 2)
	require.Equal(t, "invalid_operation_id", resp.Results[0].Reason)
	require.Equal(t, opstatus.Duplicate, resp.Results[1].Status)
	require.Equal(t, entitytype.Habit, resp.Results[1].EntityType)
}

func TestPullPaginatesByCursor(t *testing.T) {
	ctrl := gomock.NewController(t)
	rows := []dao.Entity{*habitEntity(1, time.Now()), *habitEntity(1, time.Now()), *habitEntity(1, time.Now())}
	for i := range rows {
		rows[i].Seq = int64(i + 1)
	}
	svc, _ := createSyncService(ctrl, func(m *syncMocks) {
		m.entities.EXPECT().Changes(gomock.Any(), "space1", int64(0), 3).Return(rows, nil) // limit+1 rows requested
	})
	resp, herr := svc.Pull(context.Background(), actorWithRole(userrole.Viewer), &request.SyncPullReq{Limit: 2})
	require.Nil(t, herr)
	require.True(t, resp.HasMore)
	require.Len(t, resp.Changes["habits"], 2)
	require.Equal(t, "czoy", resp.Cursor) // base64url("s:2")
}

func TestPullHoldsCursorBeforeAFreshGap(t *testing.T) {
	now := time.Now()
	row := func(seq int64, typ string, takenAgo time.Duration) dao.Entity {
		e := *habitEntity(1, now)
		e.ID, e.Type, e.Seq = fmt.Sprintf("e%d", seq), typ, seq
		if takenAgo >= 0 {
			e.SeqAt = now.Add(-takenAgo)
		}
		return e
	}
	old := time.Hour
	fresh := 2 * time.Second
	legacy := time.Duration(-1) // no seqAt stored
	tests := []struct {
		name       string
		after      int64
		rows       []dao.Entity
		role       userrole.Role
		limit      int // 0: one per row
		wantCursor int64
		wantSent   int
		wantMore   bool
	}{
		{name: "no gap advances to the last row", after: 4, rows: []dao.Entity{row(5, entitytype.Habit, fresh), row(6, entitytype.Habit, fresh)}, wantCursor: 6, wantSent: 2},
		{name: "a gap before a fresh row holds the cursor but still sends every row", after: 4,
			rows: []dao.Entity{row(5, entitytype.Habit, old), row(7, entitytype.Habit, fresh), row(8, entitytype.Habit, fresh)}, wantCursor: 5, wantSent: 3},
		{name: "a gap right after the cursor holds it in place", after: 4,
			rows: []dao.Entity{row(6, entitytype.Habit, fresh)}, wantCursor: 4, wantSent: 1},
		{name: "an old gap (overwritten or failed seq) is skipped", after: 4,
			rows: []dao.Entity{row(7, entitytype.Habit, constants.SyncSettleWindow+time.Second), row(9, entitytype.Habit, old)}, wantCursor: 9, wantSent: 2},
		{name: "rows saved before seqAt existed never hold the cursor", after: 0,
			rows: []dao.Entity{row(3, entitytype.Habit, legacy), row(10, entitytype.Habit, legacy)}, wantCursor: 10, wantSent: 2},
		{name: "viewer: filtered period rows still advance the cursor", after: 0, role: userrole.Viewer,
			rows: []dao.Entity{row(1, entitytype.Period, old), row(2, entitytype.Habit, old)}, wantCursor: 2, wantSent: 1},
		{name: "a held cursor on a full page reports no more pages", after: 0, limit: 2,
			rows: []dao.Entity{row(1, entitytype.Habit, old), row(3, entitytype.Habit, fresh), row(4, entitytype.Habit, fresh)}, wantCursor: 1, wantSent: 2},
	}
	for _, tc := range tests {
		t.Run(tc.name, func(t *testing.T) {
			ctrl := gomock.NewController(t)
			limit := tc.limit
			if limit == 0 {
				limit = len(tc.rows)
			}
			svc, _ := createSyncService(ctrl, func(m *syncMocks) {
				m.entities.EXPECT().Changes(gomock.Any(), "space1", tc.after, limit+1).Return(tc.rows, nil)
			})
			role := tc.role
			if role == "" {
				role = userrole.Owner
			}
			resp, herr := svc.Pull(context.Background(), actorWithRole(role), &request.SyncPullReq{After: tc.after, Limit: limit})
			require.Nil(t, herr)
			require.Equal(t, utils.EncodeCursor(tc.wantCursor), resp.Cursor)
			sent := 0
			for _, list := range resp.Changes {
				sent += len(list)
			}
			require.Equal(t, tc.wantSent, sent)
			require.Equal(t, tc.wantMore, resp.HasMore)
		})
	}
}
