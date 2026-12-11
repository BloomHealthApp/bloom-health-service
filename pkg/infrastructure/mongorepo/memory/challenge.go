package memory

import (
	"context"
	"slices"
	"sort"
	"sync"
	"time"

	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/challengestatus"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
)

type challengeRepo struct {
	mu         sync.Mutex
	challenges map[string]*dao.Challenge
}

func NewChallengeRepo() mongorepo.IChallengeRepo {
	return &challengeRepo{challenges: map[string]*dao.Challenge{}}
}

func copyChallenge(c *dao.Challenge) *dao.Challenge {
	cp := *c
	cp.Members = append([]dao.ChallengeMember(nil), c.Members...)
	if c.EndedAt != nil {
		t := *c.EndedAt
		cp.EndedAt = &t
	}
	return &cp
}

func (r *challengeRepo) Insert(_ context.Context, c *dao.Challenge) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	if _, ok := r.challenges[c.ID]; ok {
		return apperrors.ErrRepoConflict
	}
	r.challenges[c.ID] = copyChallenge(c)
	return nil
}

func (r *challengeRepo) ByID(_ context.Context, id string) (*dao.Challenge, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.challenges[id]
	if !ok {
		return nil, apperrors.ErrRepoNotFound
	}
	return copyChallenge(c), nil
}

func (r *challengeRepo) ForUser(_ context.Context, userID string, endedSince time.Time, limit int) ([]dao.Challenge, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []dao.Challenge{}
	for _, c := range r.challenges {
		if c.Member(userID) != nil && (c.EndedAt == nil || !c.EndedAt.Before(endedSince)) {
			out = append(out, *copyChallenge(c))
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *challengeRepo) CountOpen(_ context.Context, userID string, statuses ...string) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, c := range r.challenges {
		if c.Member(userID) != nil && slices.Contains(statuses, c.Status) {
			n++
		}
	}
	return n, nil
}

func (r *challengeRepo) PendingForPair(_ context.Context, pairKey string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.challenges {
		if c.PairKey == pairKey && c.Status == challengestatus.Pending {
			return true, nil
		}
	}
	return false, nil
}

func (r *challengeRepo) Replace(_ context.Context, c *dao.Challenge, fromStatus string) (bool, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	cur, ok := r.challenges[c.ID]
	if !ok || cur.Status != fromStatus {
		return false, nil
	}
	r.challenges[c.ID] = copyChallenge(c)
	return true, nil
}

func (r *challengeRepo) DeletePair(_ context.Context, pairKey string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, c := range r.challenges {
		if c.PairKey == pairKey {
			delete(r.challenges, id)
		}
	}
	return nil
}

// eraseUser drops every challenge userID is in (account erase).
func (r *challengeRepo) eraseUser(userID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, c := range r.challenges {
		if c.Member(userID) != nil {
			delete(r.challenges, id)
		}
	}
}
