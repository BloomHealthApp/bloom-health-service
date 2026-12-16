package di

import (
	"time"

	"github.com/BloomHealthApp/bloom-health-service/config"
	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/transport/llm"
)

// NewModelClient builds the assistant's model client from the config.
func NewModelClient(cfg *config.Store) llm.IClient {
	a := cfg.Assistant
	return llm.NewClient(a.BaseURL, a.APIKey, time.Duration(a.TimeoutSeconds)*time.Second)
}
