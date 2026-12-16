package memory

import (
	"context"
	"sync"

	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	apperrors "github.com/BloomHealthApp/bloom-health-service/pkg/errors"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/mongorepo"
)

type assistantCommandRepo struct {
	mu       sync.Mutex
	commands map[string]dao.AssistantCommand
}

func NewAssistantCommandRepo() mongorepo.IAssistantCommandRepo {
	return &assistantCommandRepo{commands: map[string]dao.AssistantCommand{}}
}

func (r *assistantCommandRepo) Insert(_ context.Context, c *dao.AssistantCommand) error {
	r.mu.Lock()
	defer r.mu.Unlock()
	r.commands[c.ID] = *c
	return nil
}

func (r *assistantCommandRepo) Get(_ context.Context, userID, id string) (*dao.AssistantCommand, error) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c, ok := r.commands[id]
	if !ok || c.UserID != userID {
		return nil, apperrors.ErrRepoNotFound
	}
	return &c, nil
}

// Update edits a stored command, standing in for the worker in tests.
func (r *assistantCommandRepo) Update(id string, fn func(*dao.AssistantCommand)) {
	r.mu.Lock()
	defer r.mu.Unlock()
	c := r.commands[id]
	fn(&c)
	r.commands[id] = c
}
