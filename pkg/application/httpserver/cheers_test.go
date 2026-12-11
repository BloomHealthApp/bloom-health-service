package httpserver_test

import (
	"context"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/BloomHealthApp/bloom-health-service/pkg/constants"
)

func (e *env) cheer(tok, to, kind string) (int, map[string]any) {
	e.t.Helper()
	return e.do("POST", "/v1/friends/"+to+"/cheers", tok, map[string]any{"kind": kind})
}

// atNoonUTC moves the fake clock to the next UTC noon, so a test never straddles the daily cap's midnight.
func (e *env) atNoonUTC() {
	now := time.Now().UTC()
	noon := time.Date(now.Year(), now.Month(), now.Day(), 12, 0, 0, 0, time.UTC)
	if noon.Before(now) {
		noon = noon.Add(24 * time.Hour)
	}
	e.clock.SetOffset(noon.Sub(now))
}

func TestFriendsCheerEachOther(t *testing.T) {
	e := setup(t)
	e.atNoonUTC()
	anu, _ := e.login("anu@example.com")
	other, _ := e.login("other-owner@example.com")
	stranger, _ := e.login("other-viewer@example.com")
	anuID, otherID := e.meID(anu), e.meID(other)

	st, _ := e.cheer(other, anuID, "proud")
	require.Equal(t, 404, st, "not friends yet")
	e.befriend(anu, other)
	e.pushToken(anu, "ExponentPushToken[anu-phone]")

	st, sent := e.cheer(other, anuID, "proud")
	require.Equal(t, 201, st, sent)
	require.Equal(t, []string{"createdAt", "id", "kind"}, keys(sent))

	// The push names the sender and the kind of cheer, nothing else.
	pushes := e.push.messages()
	require.Len(t, pushes, 1)
	require.Equal(t, "ExponentPushToken[anu-phone]", pushes[0].To)
	require.Equal(t, "Other is proud of you 🌟", pushes[0].Body)
	require.Equal(t, map[string]string{"type": "cheer", "from": otherID}, pushes[0].Data)

	st, _ = e.cheer(other, anuID, "nudge")
	require.Equal(t, 201, st)
	st, list1 := e.do("GET", "/v1/cheers", anu, nil)
	require.Equal(t, 200, st, list1)
	require.EqualValues(t, 2, list1["unreadCount"])
	items := list(list1, "items")
	require.Len(t, items, 2)
	first := items[0].(map[string]any)
	require.Equal(t, []string{"createdAt", "from", "id", "kind", "read"}, keys(first))
	require.Equal(t, []string{"avatar", "displayName", "id"}, keys(first["from"].(map[string]any)), "public profile, no stats")
	require.Equal(t, "nudge", first["kind"], "newest first")
	_, sentList := e.do("GET", "/v1/cheers", other, nil)
	require.Empty(t, list(sentList, "items"), "only received cheers are listed")

	st, _ = e.do("POST", "/v1/cheers/read", anu, nil)
	require.Equal(t, 204, st)
	_, afterRead := e.do("GET", "/v1/cheers", anu, nil)
	require.EqualValues(t, 0, afterRead["unreadCount"])
	require.Equal(t, true, list(afterRead, "items")[0].(map[string]any)["read"])

	// Strangers, yourself and unknown ids all get the same 404; bad bodies a 400.
	for _, tc := range []struct{ tok, to string }{{stranger, anuID}, {anu, anuID}, {anu, "nobody"}} {
		st, _ = e.cheer(tc.tok, tc.to, "proud")
		require.Equal(t, 404, st, tc.to)
	}
	for _, body := range []map[string]any{{"kind": "hug"}, {}, {"kind": "proud", "from": "x"}} {
		st, resp := e.do("POST", "/v1/friends/"+otherID+"/cheers", anu, body)
		require.Equal(t, 400, st, "%v %v", body, resp)
	}

	// Cheers older than 30 days drop off. Tokens expire across the jump, so sign in again.
	e.clock.SetOffset(e.clock.Now().Sub(time.Now()) + constants.CheerRetention + time.Hour)
	anu, _ = e.login("anu@example.com")
	st, old := e.do("GET", "/v1/cheers", anu, nil)
	require.Equal(t, 200, st, old)
	require.Empty(t, list(old, "items"))
}

func TestCheersStopAtTheDailyCapPerFriend(t *testing.T) {
	e := setup(t)
	e.atNoonUTC()
	anu, _ := e.login("anu@example.com")
	other, _ := e.login("other-owner@example.com")
	e.befriend(anu, other)
	anuID := e.meID(anu)
	for i := 0; i < constants.CheerDailyCap; i++ {
		st, _ := e.cheer(other, anuID, "keepGoing")
		require.Equal(t, 201, st)
	}
	resp, body := raw(t, e, "POST", "/v1/friends/"+anuID+"/cheers", other, `{"kind":"keepGoing"}`)
	require.Equal(t, 429, resp.StatusCode, body)
	require.NotEmpty(t, resp.Header.Get("Retry-After"))

	// The cap is per friend, and resets the next UTC day.
	st, _ := e.cheer(anu, e.meID(other), "keepGoing")
	require.Equal(t, 201, st)
	e.clock.SetOffset(e.clock.Now().Sub(time.Now()) + 24*time.Hour)
	other, _ = e.login("other-owner@example.com")
	st, resp2 := e.cheer(other, anuID, "keepGoing")
	require.Equal(t, 201, st, resp2)
}

func TestUnfriendingOrErasingRemovesCheers(t *testing.T) {
	e := setup(t)
	anu, _ := e.login("anu@example.com")
	other, _ := e.login("other-owner@example.com")
	e.befriend(anu, other)
	anuID, otherID := e.meID(anu), e.meID(other)
	st, _ := e.cheer(other, anuID, "highFive")
	require.Equal(t, 201, st)

	_, conns := e.do("GET", "/v1/connections", anu, nil)
	st, _ = e.do("DELETE", "/v1/connections/"+list(conns, "friends")[0].(map[string]any)["id"].(string), other, nil)
	require.Equal(t, 204, st)
	e.befriend(anu, other)
	st, after := e.do("GET", "/v1/cheers", anu, nil)
	require.Equal(t, 200, st, after)
	require.Empty(t, list(after, "items"), "befriending again starts with no cheers")

	st, _ = e.cheer(anu, otherID, "proud")
	require.Equal(t, 201, st)
	ctx := context.Background()
	u, err := e.repos.Users.ByID(ctx, anuID)
	require.NoError(t, err)
	require.NoError(t, e.repos.Accounts.EraseUser(ctx, u))
	got, err := e.repos.Cheers.Received(ctx, otherID, time.Time{}, 50)
	require.NoError(t, err)
	require.Empty(t, got, "the erased account's cheers are gone")
}
