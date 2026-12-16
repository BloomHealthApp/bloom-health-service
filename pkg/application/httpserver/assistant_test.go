package httpserver_test

import (
	"encoding/json"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/BloomHealthApp/bloom-health-service/pkg/domain/models/dao"
)

func command(text string) map[string]any {
	habit := func(id, title, tracking string) map[string]any {
		return map[string]any{"id": id, "title": title, "trackingType": tracking, "target": 1, "targetMax": nil,
			"targetComparison": "atLeast", "unit": nil, "window": nil, "todayValue": nil, "todayStatus": ""}
	}
	return map[string]any{"text": text, "localDate": today(), "history": []any{},
		"habits": []any{habit("default-wakeup", "Wake up early", "timeOfDay"), habit("h-read", "Read", "boolean")}}
}

func call(name, args string) dao.AssistantToolCall {
	return dao.AssistantToolCall{Name: name, Arguments: args}
}

// work does what the worker does to a queued command and returns what it was given.
func (e *env) work(id string, change func(*dao.AssistantCommand)) dao.AssistantCommand {
	var seen dao.AssistantCommand
	e.repos.Commands.(interface {
		Update(string, func(*dao.AssistantCommand))
	}).Update(id, func(c *dao.AssistantCommand) {
		seen = *c
		change(c)
	})
	return seen
}

func (e *env) submit(tok string) string {
	st, body := e.do("POST", "/v1/assistant/commands", tok, command("read, water, wake at 6"))
	require.Equal(e.t, 202, st, body)
	require.Equal(e.t, "pending", body["status"])
	return body["id"].(string)
}

func TestAssistantCommandIsQueuedThenReturnsOnlyValidActions(t *testing.T) {
	e := setup(t)
	tok, _ := e.login("anu@example.com")
	id := e.submit(tok)
	path := "/v1/assistant/commands/" + id

	queued := e.work(id, func(c *dao.AssistantCommand) { c.Status = "running" })
	require.Contains(t, queued.Messages[0].Content, "h-read")
	require.Equal(t, "read, water, wake at 6", queued.Messages[len(queued.Messages)-1].Content)
	var tools []map[string]any
	require.NoError(t, json.Unmarshal([]byte(queued.ToolsJSON), &tools))
	require.NotEmpty(t, tools)
	require.Equal(t, 10*time.Minute, queued.ExpiresAt.Sub(queued.CreatedAt))

	st, body := e.do("GET", path, tok, nil)
	require.Equal(t, 200, st, body)
	require.Equal(t, "pending", body["status"])

	e.work(id, func(c *dao.AssistantCommand) {
		c.Status = "succeeded"
		c.ToolCalls = []dao.AssistantToolCall{
			call("log_habit", `{"habitId":"h-read","value":1}`),
			call("edit_habit", `{"habitId":"default-wakeup","targetTime":"06:00"}`),
			call("add_water", `{"ml":500}`),
			call("log_habit", `{"habitId":"someone-elses","value":1}`),
			call("delete_account", `{}`),
			call("log_habit", `not json`),
		}
	})
	st, body = e.do("GET", path, tok, nil)
	require.Equal(t, 200, st, body)
	require.Equal(t, "succeeded", body["status"])
	actions := body["actions"].([]any)
	require.Len(t, actions, 3)
	edit := actions[1].(map[string]any)
	require.Equal(t, "edit_habit", edit["tool"])
	require.EqualValues(t, 360, edit["args"].(map[string]any)["target"])
	require.Equal(t, "I couldn't do part of that.", body["reply"])
}

func TestAssistantCommandFailsOrExpires(t *testing.T) {
	e := setup(t)
	tok, _ := e.login("anu@example.com")

	failed := e.submit(tok)
	e.work(failed, func(c *dao.AssistantCommand) { c.Status, c.ErrorCode = "failed", "rate_limited" })
	st, body := e.do("GET", "/v1/assistant/commands/"+failed, tok, nil)
	require.Equal(t, 200, st, body)
	require.Equal(t, "failed", body["status"])
	require.Equal(t, "rate_limited", body["errorCode"])

	stale := e.submit(tok)
	e.clock.SetOffset(31 * time.Second)
	defer e.clock.SetOffset(0)
	st, body = e.do("GET", "/v1/assistant/commands/"+stale, tok, nil)
	require.Equal(t, 200, st, body)
	require.Equal(t, "expired", body["errorCode"])
}

func TestAssistantCommandAccessAndLimits(t *testing.T) {
	e := setup(t)
	viewer, _ := e.login("aman@example.com")
	st, _ := e.do("POST", "/v1/assistant/commands", viewer, command("hi"))
	require.Equal(t, 403, st)
	st, _ = e.do("POST", "/v1/assistant/commands", "", command("hi"))
	require.Equal(t, 401, st)

	owner, _ := e.login("anu@example.com")
	st, _ = e.do("POST", "/v1/assistant/commands", owner, command("   "))
	require.Equal(t, 400, st)
	extra := command("hi")
	extra["periods"] = []any{}
	st, _ = e.do("POST", "/v1/assistant/commands", owner, extra)
	require.Equal(t, 400, st)

	id := e.submit(owner)
	st, _ = e.do("GET", "/v1/assistant/commands/"+id, viewer, nil)
	require.Equal(t, 403, st)
	theirs := e.submit(owner)
	e.work(theirs, func(c *dao.AssistantCommand) { c.UserID = "someone-else" })
	st, _ = e.do("GET", "/v1/assistant/commands/"+theirs, owner, nil)
	require.Equal(t, 404, st)
	st, _ = e.do("GET", "/v1/assistant/commands/unknown", owner, nil)
	require.Equal(t, 404, st)

	e.submit(owner)
	st, _ = e.do("POST", "/v1/assistant/commands", owner, command("hi"))
	require.Equal(t, 429, st)
}
