package response

// AssistantAction is one change the app can make once the user confirms it.
type AssistantAction struct {
	Tool string         `json:"tool"`
	Args map[string]any `json:"args"`
}

// AssistantCommandResponse is the body of POST /assistant/commands.
type AssistantCommandResponse struct {
	Reply   string            `json:"reply"`
	Actions []AssistantAction `json:"actions"`
}
