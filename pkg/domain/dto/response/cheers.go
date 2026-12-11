package response

import "time"

// CheerSentResponse is POST /friends/:userId/cheers.
type CheerSentResponse struct {
	ID        string    `json:"id"`
	Kind      string    `json:"kind"`
	CreatedAt time.Time `json:"createdAt"`
}

// CheerResponse is one cheer you received. From is only ever a public profile, without stats.
type CheerResponse struct {
	ID        string                `json:"id"`
	From      PublicProfileResponse `json:"from"`
	Kind      string                `json:"kind"`
	CreatedAt time.Time             `json:"createdAt"`
	Read      bool                  `json:"read"`
}

// CheersResponse is GET /cheers: cheers from current friends in the last 30 days, newest first.
type CheersResponse struct {
	Items       []CheerResponse `json:"items"`
	UnreadCount int             `json:"unreadCount"`
}
