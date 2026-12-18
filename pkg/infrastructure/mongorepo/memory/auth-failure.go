package memory

import (
	"context"
	"sync"
	"time"

	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
)

type authFailure struct {
	count int
	until time.Time
}

type authFailureRepo struct {
	mu       sync.Mutex
	failures map[string]authFailure
}

func NewAuthFailureRepo() mongorepo.IAuthFailureRepo {
	return &authFailureRepo{failures: map[string]authFailure{}}
}

func (r *authFailureRepo) Add(_ context.Context, key string, now time.Time, window time.Duration) (int, time.Time, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f := r.failures[key]
	if !f.until.After(now) {
		f = authFailure{until: now.Add(window)}
	}
	f.count++
	r.failures[key] = f
	return f.count, f.until, nil
}

func (r *authFailureRepo) Get(_ context.Context, key string, now time.Time) (int, time.Time, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	f := r.failures[key]
	if !f.until.After(now) {
		return 0, time.Time{}, nil
	}
	return f.count, f.until, nil
}

func (r *authFailureRepo) Clear(_ context.Context, key string) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	delete(r.failures, key)
	return nil
}
