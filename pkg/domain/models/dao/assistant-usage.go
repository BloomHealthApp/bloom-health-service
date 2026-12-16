package dao

import "time"

// AssistantUsage counts one user's assistant commands on one UTC day. No command text is stored.
type AssistantUsage struct {
	ID        string    `bson:"_id"`
	UserID    string    `bson:"userId"`
	Count     int       `bson:"count"`
	ExpiresAt time.Time `bson:"expiresAt"`
}
