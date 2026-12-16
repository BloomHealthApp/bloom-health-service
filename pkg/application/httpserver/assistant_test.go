package httpserver_test

import (
	"context"
	"errors"
	"testing"

	"github.com/stretchr/testify/require"

	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/transport/llm"
)

type fakeModel struct {
	reply llm.Reply
	err   error
	last  llm.Request
}

func (f *fakeModel) Complete(_ context.Context, req llm.Request) (*llm.Reply, error) {
	f.last = req
	if f.err != nil {
		return nil, f.err
	}
	r := f.reply
	return &r, nil
}

func command(text string) map[string]any {
	habit := func(id, title, tracking string) map[string]any {
		return map[string]any{"id": id, "title": title, "trackingType": tracking, "target": 1, "targetMax": nil,
			"targetComparison": "atLeast", "unit": nil, "window": nil, "todayValue": nil, "todayStatus": ""}
	}
	return map[string]any{"text": text, "localDate": today(), "history": []any{},
		"habits": []any{habit("default-wakeup", "Wake up early", "timeOfDay"), habit("h-read", "Read", "boolean")}}
}

func call(name, args string) llm.ToolCall { return llm.ToolCall{Name: name, Arguments: args} }

func TestAssistantCommandReturnsOnlyValidActions(t *testing.T) {
	e := setup(t)
	tok, _ := e.login("anu@example.com")
	e.model.reply = llm.Reply{ToolCalls: []llm.ToolCall{
		call("log_habit", `{"habitId":"h-read","value":1}`),
		call("edit_habit", `{"habitId":"default-wakeup","targetTime":"06:00"}`),
		call("add_water", `{"ml":500}`),
		call("log_habit", `{"habitId":"someone-elses","value":1}`),
		call("delete_account", `{}`),
		call("log_habit", `not json`),
	}}
	st, body := e.do("POST", "/v1/assistant/commands", tok, command("read, water, wake at 6"))
	require.Equal(t, 200, st, body)
	actions := body["actions"].([]any)
	require.Len(t, actions, 3)
	edit := actions[1].(map[string]any)
	require.Equal(t, "edit_habit", edit["tool"])
	require.EqualValues(t, 360, edit["args"].(map[string]any)["target"])
	require.Equal(t, "I couldn't do part of that.", body["reply"])
	require.Contains(t, e.model.last.Messages[0].Content, "h-read")
	require.NotEmpty(t, e.model.last.Tools)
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

	for i := 0; i < 3; i++ {
		st, body := e.do("POST", "/v1/assistant/commands", owner, command("hi"))
		require.Equal(t, 200, st, body)
		require.Equal(t, []any{}, body["actions"])
		require.NotEmpty(t, body["reply"])
	}
	st, _ = e.do("POST", "/v1/assistant/commands", owner, command("hi"))
	require.Equal(t, 429, st)
}

func TestAssistantCommandModelFailureAndOff(t *testing.T) {
	e := setup(t)
	owner, _ := e.login("anu@example.com")
	e.model.err = errors.New("model vendor returned 429")
	st, _ := e.do("POST", "/v1/assistant/commands", owner, command("hi"))
	require.Equal(t, 503, st)
}
