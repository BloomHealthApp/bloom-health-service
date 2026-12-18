package dao

import "time"

// AuthFailure counts wrong sign-in codes for one account in a window. The id is a hash of the email, never the email.
type AuthFailure struct {
	ID        string    `bson:"_id"`
	Count     int       `bson:"count"`
	ExpiresAt time.Time `bson:"expiresAt"`
}
