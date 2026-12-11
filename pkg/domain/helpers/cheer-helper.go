package helpers

import (
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/response"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
)

// CheerResponse renders a received cheer with its sender's public profile (no stats).
func CheerResponse(c *dao.Cheer, from *dao.User) response.CheerResponse {
	return response.CheerResponse{ID: c.ID, From: PublicProfileResponse(from, nil), Kind: c.Kind, CreatedAt: c.CreatedAt, Read: c.ReadAt != nil}
}
