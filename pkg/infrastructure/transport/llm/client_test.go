package llm_test

import (
	"io"
	"net/http"
	"net/http/httptest"
	"testing"
	"time"

	"github.com/stretchr/testify/require"

	"github.com/BloomHealthApp/bloom-health-service/pkg/infrastructure/transport/llm"
)

func TestCompleteSendsToolsAndReadsToolCalls(t *testing.T) {
	var sent, auth, path string
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, r *http.Request) {
		b, _ := io.ReadAll(r.Body)
		sent, auth, path = string(b), r.Header.Get("Authorization"), r.URL.Path
		_, _ = w.Write([]byte(`{"choices":[{"message":{"content":null,"tool_calls":[{"function":{"name":"add_water","arguments":"{\"ml\":500}"}}]}}]}`))
	}))
	defer srv.Close()

	reply, err := llm.NewClient(srv.URL, "k", time.Second).Complete(t.Context(), llm.Request{Model: "m",
		Tools: []llm.Tool{{Type: "function", Function: llm.Function{Name: "add_water"}}}, ReasoningEffort: "low"})
	require.NoError(t, err)
	require.Equal(t, []llm.ToolCall{{Name: "add_water", Arguments: `{"ml":500}`}}, reply.ToolCalls)
	require.Equal(t, "/chat/completions", path)
	require.Equal(t, "Bearer k", auth)
	require.Contains(t, sent, `"reasoning_effort":"low"`)
	require.Contains(t, sent, `"tools"`)
}

func TestCompleteKeepsVendorErrorBodyOut(t *testing.T) {
	srv := httptest.NewServer(http.HandlerFunc(func(w http.ResponseWriter, _ *http.Request) {
		http.Error(w, "echo of the private prompt", http.StatusTooManyRequests)
	}))
	defer srv.Close()

	_, err := llm.NewClient(srv.URL, "k", time.Second).Complete(t.Context(), llm.Request{Model: "m"})
	require.ErrorContains(t, err, "429")
	require.NotContains(t, err.Error(), "private")
}
