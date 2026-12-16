package response

// AssistantAction is one change the app can make once the user confirms it.
type AssistantAction struct {
	Tool string         `json:"tool"`
	Args map[string]any `json:"args"`
}

// AssistantQueuedResponse is the 202 body of POST /assistant/commands.
type AssistantQueuedResponse struct {
	ID     string `json:"id"`
	Status string `json:"status"`
}

// AssistantCommandResponse is the body of GET /assistant/commands/:id. Reply and Actions are filled once
// Status is succeeded, ErrorCode once it is failed.
type AssistantCommandResponse struct {
	ID        string            `json:"id"`
	Status    string            `json:"status"`
	Reply     string            `json:"reply"`
	Actions   []AssistantAction `json:"actions"`
	ErrorCode string            `json:"errorCode,omitempty"`
}
