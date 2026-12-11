package helpers

import (
	"slices"

	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/bo"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/dto/response"
	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
	"github.com/BloomHealthApp/bloom-health-service/pkg/enums/challengestatus"
)

// FriendChallengeResponse renders c for me, with the friend's public profile (no stats) and each side's progress (nil
// before it starts).
func FriendChallengeResponse(c *dao.Challenge, me string, friend *dao.User, mine, theirs *bo.HabitProgress) response.FriendChallengeResponse {
	out := response.FriendChallengeResponse{ID: c.ID, Status: c.Status, Days: c.Days, CreatedAt: c.CreatedAt, CreatedByMe: c.CreatedBy == me,
		Friend: PublicProfileResponse(friend, nil),
		Me:     challengeSide(c, c.Member(me), true, mine),
		Them:   challengeSide(c, c.Other(me), false, theirs)}
	if c.StartDate != "" {
		start, end := c.StartDate, c.EndDate
		out.StartDate, out.EndDate = &start, &end
	}
	return out
}

func challengeSide(c *dao.Challenge, m *dao.ChallengeMember, withID bool, p *bo.HabitProgress) response.FriendChallengeSideResponse {
	side := response.FriendChallengeSideResponse{DoneDates: []string{}}
	if m != nil && m.HabitID != "" {
		side.Habit = &response.FriendChallengeHabitResponse{Title: m.HabitTitle, Icon: m.HabitIcon}
		if withID {
			side.Habit.ID = m.HabitID
		}
	}
	if p != nil {
		side.DoneDates = append(side.DoneDates, p.DoneDates...)
		side.DoneCount = len(p.DoneDates)
		side.TodayDone = c.Status == challengestatus.Active && p.Today >= c.StartDate && p.Today <= c.EndDate &&
			slices.Contains(p.DoneDates, p.Today)
	}
	return side
}
