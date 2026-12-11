package response

import "time"

// FriendChallengeResponse is one challenge, seen by one of its two members: "me" is the caller, "them" the friend.
type FriendChallengeResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
	Days   int    `json:"days"`
	// StartDate and EndDate (inclusive) are null until the friend accepts.
	StartDate   *string                     `json:"startDate"`
	EndDate     *string                     `json:"endDate"`
	CreatedAt   time.Time                   `json:"createdAt"`
	CreatedByMe bool                        `json:"createdByMe"`
	Friend      PublicProfileResponse       `json:"friend"`
	Me          FriendChallengeSideResponse `json:"me"`
	Them        FriendChallengeSideResponse `json:"them"`
}

// FriendChallengeSideResponse is one member's habit and the days they completed it. Only completion, never values,
// missed days or rest days.
type FriendChallengeSideResponse struct {
	// Habit is null for the invited friend until they accept.
	Habit     *FriendChallengeHabitResponse `json:"habit"`
	DoneDates []string                      `json:"doneDates"`
	DoneCount int                           `json:"doneCount"`
	// TodayDone is whether they completed it on their own local today, while the challenge runs.
	TodayDone bool `json:"todayDone"`
}

// FriendChallengeHabitResponse is a member's picked habit. ID is only sent for your own.
type FriendChallengeHabitResponse struct {
	ID    string `json:"id,omitempty"`
	Title string `json:"title"`
	Icon  string `json:"icon"`
}

// FriendChallengesResponse is GET /challenges: open challenges and those ended in the last 30 days, newest first.
type FriendChallengesResponse struct {
	Items []FriendChallengeResponse `json:"items"`
}
