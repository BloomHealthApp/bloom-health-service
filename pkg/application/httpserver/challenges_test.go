package httpserver_test

import (
	"context"
	"fmt"
	"testing"
	"time"

	"github.com/stretchr/testify/require"
)

// clockDay is the fake clock's UTC date, offset by days.
func (e *env) clockDay(days int) string {
	return e.clock.Now().UTC().AddDate(0, 0, days).Format("2006-01-02")
}

// jump moves the fake clock forward by d. Tokens expire across a jump, so callers sign in again.
func (e *env) jump(d time.Duration) {
	e.clock.SetOffset(e.clock.Now().Sub(time.Now()) + d)
}

func (e *env) logValue(tok, habitID, date string, v float64) {
	e.t.Helper()
	st, body := e.do("PUT", "/v1/logs/"+habitID+"/"+date, tok, map[string]any{"value": v, "baseVersion": 0})
	require.Equal(e.t, 200, st, body)
}

func (e *env) challenge(tok, friendID string, days int, habitID string) (int, map[string]any) {
	e.t.Helper()
	return e.do("POST", "/v1/challenges", tok, map[string]any{"friendId": friendID, "days": days, "habitId": habitID})
}

func side(c map[string]any, name string) map[string]any { return c[name].(map[string]any) }

func TestFriendsRunAChallengeAndSeeOnlyDoneDays(t *testing.T) {
	e := setup(t)
	e.relaxLimits()
	e.atNoonUTC()
	anu, _ := e.login("anu@example.com")
	other, _ := e.login("other-owner@example.com")
	stranger, _ := e.login("other-viewer@example.com")
	anuID, otherID := e.meID(anu), e.meID(other)

	st, _ := e.challenge(anu, otherID, 7, "default-no-sugar")
	require.Equal(t, 404, st, "not friends yet")
	e.befriend(anu, other)
	e.pushToken(other, "ExponentPushToken[other-phone]")
	e.pushToken(anu, "ExponentPushToken[anu-phone]")

	for _, body := range []map[string]any{
		{"friendId": otherID, "days": 14, "habitId": "default-no-sugar"},
		{"friendId": otherID, "days": 7},
		{"friendId": otherID, "days": 7, "habitId": "default-no-sugar", "status": "active"},
	} {
		st, resp := e.do("POST", "/v1/challenges", anu, body)
		require.Equal(t, 400, st, "%v %v", body, resp)
	}
	st, _ = e.challenge(anu, otherID, 7, "no-such-habit")
	require.Equal(t, 404, st)

	st, c := e.challenge(anu, otherID, 7, "default-no-sugar")
	require.Equal(t, 201, st, c)
	id := c["id"].(string)
	require.Equal(t, []string{"createdAt", "createdByMe", "days", "endDate", "friend", "id", "me", "startDate", "status", "them"}, keys(c))
	require.Equal(t, "pending", c["status"])
	require.Nil(t, c["startDate"])
	require.Equal(t, true, c["createdByMe"])
	require.Equal(t, []string{"avatar", "displayName", "id"}, keys(c["friend"].(map[string]any)), "public profile, no stats")
	require.Equal(t, []string{"icon", "id", "title"}, keys(side(c, "me")["habit"].(map[string]any)))
	require.Nil(t, side(c, "them")["habit"], "the friend hasn't picked yet")

	// The invite push names the sender and the length, never the habit.
	pushes := e.push.messages()
	require.Len(t, pushes, 1)
	require.Equal(t, "ExponentPushToken[other-phone]", pushes[0].To)
	require.Equal(t, "Anu challenged you to a 7-day habit challenge 🏁", pushes[0].Body)
	require.Equal(t, map[string]string{"type": "challenge", "id": id}, pushes[0].Data)

	st, dup := e.challenge(other, anuID, 30, "default-water")
	require.Equal(t, 409, st, dup)
	require.Equal(t, "challenge_pending", dup["error"].(map[string]any)["details"].(map[string]any)["reason"])

	_, theirs := e.do("GET", "/v1/challenges", other, nil)
	require.Len(t, list(theirs, "items"), 1)
	invite := list(theirs, "items")[0].(map[string]any)
	require.Equal(t, false, invite["createdByMe"])
	require.Equal(t, []string{"icon", "title"}, keys(side(invite, "them")["habit"].(map[string]any)), "never the friend's habit id")

	st, _ = e.do("GET", "/v1/challenges/"+id, stranger, nil)
	require.Equal(t, 404, st)
	st, _ = e.do("POST", "/v1/challenges/"+id+"/accept", stranger, map[string]any{"habitId": "default-water"})
	require.Equal(t, 404, st)
	st, _ = e.do("POST", "/v1/challenges/"+id+"/accept", anu, map[string]any{"habitId": "default-water"})
	require.Equal(t, 403, st, "only the invited friend accepts")

	st, acc := e.do("POST", "/v1/challenges/"+id+"/accept", other, map[string]any{"habitId": "default-water"})
	require.Equal(t, 200, st, acc)
	require.Equal(t, "active", acc["status"])
	require.Equal(t, e.clockDay(1), acc["startDate"], "starts the day after accepting")
	require.Equal(t, e.clockDay(7), acc["endDate"])
	pushes = e.push.messages()
	require.Len(t, pushes, 2)
	require.Equal(t, "Other accepted your 7-day challenge 💪", pushes[1].Body)

	// Day one: both complete their habit. Day two: Anu logs a value that misses the target.
	e.jump(24 * time.Hour)
	anu, _ = e.login("anu@example.com")
	other, _ = e.login("other-owner@example.com")
	day1 := e.clockDay(0)
	e.logValue(anu, "default-no-sugar", day1, 1)
	e.logValue(other, "default-water", day1, 2100)
	st, got := e.do("GET", "/v1/challenges/"+id, anu, nil)
	require.Equal(t, 200, st, got)
	require.Equal(t, []string{"doneCount", "doneDates", "habit", "todayDone"}, keys(side(got, "me")))
	require.Equal(t, []any{day1}, side(got, "me")["doneDates"])
	require.Equal(t, true, side(got, "me")["todayDone"])
	require.Equal(t, []any{day1}, side(got, "them")["doneDates"])
	require.EqualValues(t, 1, side(got, "them")["doneCount"])

	e.jump(24 * time.Hour)
	anu, _ = e.login("anu@example.com")
	e.logValue(anu, "default-no-sugar", e.clockDay(0), 0)
	_, got = e.do("GET", "/v1/challenges/"+id, anu, nil)
	require.Equal(t, []any{day1}, side(got, "me")["doneDates"], "a missed day just isn't listed")
	require.Equal(t, false, side(got, "me")["todayDone"])
	require.NotContains(t, fmt.Sprint(got), "2100", "no log values")

	// Once both members are past the end it completes, and both hear about it once.
	e.jump(7 * 24 * time.Hour)
	anu, _ = e.login("anu@example.com")
	other, _ = e.login("other-owner@example.com")
	_, mine := e.do("GET", "/v1/challenges", anu, nil)
	done := list(mine, "items")[0].(map[string]any)
	require.Equal(t, "completed", done["status"])
	require.Equal(t, false, side(done, "me")["todayDone"])
	_, _ = e.do("GET", "/v1/challenges/"+id, other, nil)
	pushes = e.push.messages()
	require.Len(t, pushes, 4)
	bodies := []string{pushes[2].Body, pushes[3].Body}
	require.ElementsMatch(t, []string{"Your 7-day challenge with Other is done 🎉", "Your 7-day challenge with Anu is done 🎉"}, bodies)

	st, _ = e.do("DELETE", "/v1/challenges/"+id, anu, nil)
	require.Equal(t, 204, st)
	_, still := e.do("GET", "/v1/challenges/"+id, anu, nil)
	require.Equal(t, "completed", still["status"], "leaving an ended challenge changes nothing")

	// Ended challenges drop off the list after 30 days.
	e.jump(31 * 24 * time.Hour)
	anu, _ = e.login("anu@example.com")
	_, later := e.do("GET", "/v1/challenges", anu, nil)
	require.Empty(t, list(later, "items"))
}

func TestChallengeInvitesCanBeDeclinedWithdrawnOrLeft(t *testing.T) {
	e := setup(t)
	e.atNoonUTC()
	anu, _ := e.login("anu@example.com")
	other, _ := e.login("other-owner@example.com")
	viewer, _ := e.login("aman@example.com")
	otherID := e.meID(other)
	e.befriend(anu, other)
	e.befriend(other, viewer)

	st, _ := e.challenge(other, e.meID(viewer), 7, "default-water")
	require.Equal(t, 404, st, "a viewer has no habits of their own to challenge")

	_, c := e.challenge(anu, otherID, 7, "default-no-sugar")
	id := c["id"].(string)
	st, _ = e.do("POST", "/v1/challenges/"+id+"/decline", anu, nil)
	require.Equal(t, 403, st, "the creator withdraws, not declines")
	st, _ = e.do("POST", "/v1/challenges/"+id+"/decline", other, nil)
	require.Equal(t, 204, st)
	_, got := e.do("GET", "/v1/challenges/"+id, anu, nil)
	require.Equal(t, "declined", got["status"])
	st, again := e.do("POST", "/v1/challenges/"+id+"/accept", other, map[string]any{"habitId": "default-water"})
	require.Equal(t, 409, st, again)
	require.Equal(t, "challenge_not_pending", again["error"].(map[string]any)["details"].(map[string]any)["reason"])

	_, c = e.challenge(anu, otherID, 30, "default-no-sugar")
	id = c["id"].(string)
	st, _ = e.do("DELETE", "/v1/challenges/"+id, anu, nil)
	require.Equal(t, 204, st)
	_, got = e.do("GET", "/v1/challenges/"+id, other, nil)
	require.Equal(t, "cancelled", got["status"])

	_, c = e.challenge(anu, otherID, 7, "default-no-sugar")
	id = c["id"].(string)
	st, _ = e.do("POST", "/v1/challenges/"+id+"/accept", other, map[string]any{"habitId": "default-water"})
	require.Equal(t, 200, st)
	st, _ = e.do("DELETE", "/v1/challenges/"+id, other, nil)
	require.Equal(t, 204, st)
	_, got = e.do("GET", "/v1/challenges/"+id, anu, nil)
	require.Equal(t, "cancelled", got["status"])
	require.Len(t, e.push.messages(), 0, "no devices registered")
}

func TestUnfriendingOrErasingRemovesChallenges(t *testing.T) {
	e := setup(t)
	anu, _ := e.login("anu@example.com")
	other, _ := e.login("other-owner@example.com")
	e.befriend(anu, other)
	anuID, otherID := e.meID(anu), e.meID(other)
	_, c := e.challenge(anu, otherID, 7, "default-no-sugar")
	id := c["id"].(string)

	_, conns := e.do("GET", "/v1/connections", anu, nil)
	st, _ := e.do("DELETE", "/v1/connections/"+list(conns, "friends")[0].(map[string]any)["id"].(string), other, nil)
	require.Equal(t, 204, st)
	st, _ = e.do("GET", "/v1/challenges/"+id, anu, nil)
	require.Equal(t, 404, st)
	e.befriend(anu, other)
	_, after := e.do("GET", "/v1/challenges", anu, nil)
	require.Empty(t, list(after, "items"), "befriending again starts with no challenges")

	st, _ = e.challenge(other, anuID, 7, "default-water")
	require.Equal(t, 201, st)
	ctx := context.Background()
	u, err := e.repos.Users.ByID(ctx, anuID)
	require.NoError(t, err)
	require.NoError(t, e.repos.Accounts.EraseUser(ctx, u))
	n, err := e.repos.Challenges.CountOpen(ctx, otherID, "pending", "active")
	require.NoError(t, err)
	require.Zero(t, n, "the erased account's challenges are gone")
}
