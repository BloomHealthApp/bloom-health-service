package dao

import "time"

// Cheer is a one-tap encouragement from one friend to another. It carries only its kind, never habit or health data.
// MongoDB's TTL removes it after constants.CheerRetention.
type Cheer struct {
	ID        string     `bson:"_id"`
	PairKey   string     `bson:"pairKey"`
	From      string     `bson:"from"`
	To        string     `bson:"to"`
	Kind      string     `bson:"kind"`
	CreatedAt time.Time  `bson:"createdAt"`
	ReadAt    *time.Time `bson:"readAt,omitempty"`
}
