package memory

import (
	"context"
	"sort"
	"sync"
	"time"

	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
)

type cheerRepo struct {
	mu     sync.Mutex
	cheers map[string]*dao.Cheer
}

func NewCheerRepo() mongorepo.ICheerRepo {
	return &cheerRepo{cheers: map[string]*dao.Cheer{}}
}

func (r *cheerRepo) Insert(_ context.Context, c *dao.Cheer) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	cp := *c
	r.cheers[c.ID] = &cp
	return nil
}

func (r *cheerRepo) CountSentSince(_ context.Context, from, to string, since time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	n := 0
	for _, c := range r.cheers {
		if c.From == from && c.To == to && !c.CreatedAt.Before(since) {
			n++
		}
	}
	return n, nil
}

func (r *cheerRepo) Received(_ context.Context, userID string, since time.Time, limit int) ([]dao.Cheer, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	out := []dao.Cheer{}
	for _, c := range r.cheers {
		if c.To == userID && !c.CreatedAt.Before(since) {
			cp := *c
			if c.ReadAt != nil {
				at := *c.ReadAt
				cp.ReadAt = &at
			}
			out = append(out, cp)
		}
	}
	sort.Slice(out, func(i, j int) bool { return out[i].CreatedAt.After(out[j].CreatedAt) })
	if len(out) > limit {
		out = out[:limit]
	}
	return out, nil
}

func (r *cheerRepo) MarkAllRead(_ context.Context, userID string, at time.Time) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for _, c := range r.cheers {
		if c.To == userID && c.ReadAt == nil {
			t := at
			c.ReadAt = &t
		}
	}
	return nil
}

func (r *cheerRepo) DeletePair(_ context.Context, pairKey string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, c := range r.cheers {
		if c.PairKey == pairKey {
			delete(r.cheers, id)
		}
	}
	return nil
}

// eraseUser drops every cheer userID sent or received (account erase).
func (r *cheerRepo) eraseUser(userID string) {
	r.mu.Lock()
	defer r.mu.Unlock()
	for id, c := range r.cheers {
		if c.From == userID || c.To == userID {
			delete(r.cheers, id)
		}
	}
}
