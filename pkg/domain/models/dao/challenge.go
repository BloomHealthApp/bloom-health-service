package dao

import "time"

// Challenge is two friends each keeping one of their own habits for Days days. It stores only which habit, never log
// values. MongoDB's TTL removes it ChallengeEndedRetention after EndedAt.
type Challenge struct {
	ID        string `bson:"_id"`
	PairKey   string `bson:"pairKey"`
	CreatedBy string `bson:"createdBy"`
	Days      int    `bson:"days"`
	Status    string `bson:"status"`
	// StartDate and EndDate (YYYY-MM-DD, inclusive) are set on accept: the day after the acceptor's local today.
	StartDate string            `bson:"startDate,omitempty"`
	EndDate   string            `bson:"endDate,omitempty"`
	Members   []ChallengeMember `bson:"members"`
	CreatedAt time.Time         `bson:"createdAt"`
	EndedAt   *time.Time        `bson:"endedAt,omitempty"`
}

// ChallengeMember is one side of a challenge. HabitID is empty for the invitee until they accept.
type ChallengeMember struct {
	UserID     string `bson:"userId"`
	HabitID    string `bson:"habitId,omitempty"`
	HabitTitle string `bson:"habitTitle,omitempty"`
	HabitIcon  string `bson:"habitIcon,omitempty"`
}

// Member is userID's side of the challenge, or nil if they aren't in it.
func (c *Challenge) Member(userID string) *ChallengeMember {
	for i := range c.Members {
		if c.Members[i].UserID == userID {
			return &c.Members[i]
		}
	}
	return nil
}

// Other is the side of the challenge that isn't userID's.
func (c *Challenge) Other(userID string) *ChallengeMember {
	for i := range c.Members {
		if c.Members[i].UserID != userID {
			return &c.Members[i]
		}
	}
	return nil
}
