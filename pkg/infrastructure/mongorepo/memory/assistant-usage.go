package memory

import (
	"context"
	"sync"
	"time"

	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
)

type assistantUsageRepo struct {
	mu     sync.Mutex
	counts map[string]map[string]int // userID -> day -> count
}

func NewAssistantUsageRepo() mongorepo.IAssistantUsageRepo {
	return &assistantUsageRepo{counts: map[string]map[string]int{}}
}

func (r *assistantUsageRepo) Increment(_ context.Context, userID, day string, _ time.Time) (int, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	if r.counts[userID] == nil {
		r.counts[userID] = map[string]int{}
	}
	r.counts[userID][day]++
	return r.counts[userID][day], nil
}
