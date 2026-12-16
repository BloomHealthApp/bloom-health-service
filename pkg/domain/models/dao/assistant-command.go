package dao

import "time"

// AssistantCommand is one queued model call in assistantCommands, shared with bloom-health-task-worker
// (docs/assistant-contract.md). It holds private command text and habit titles until ExpiresAt: never log it.
type AssistantCommand struct {
	ID     string `bson:"_id"`
	UserID string `bson:"userId"`
	Status string `bson:"status"`

	Attempt     int        `bson:"attempt"`
	RunAt       time.Time  `bson:"runAt"`
	LockedUntil *time.Time `bson:"lockedUntil"`

	Model           string             `bson:"model"`
	ReasoningEffort string             `bson:"reasoningEffort"`
	MaxTokens       int                `bson:"maxTokens"`
	Temperature     float64            `bson:"temperature"`
	Messages        []AssistantMessage `bson:"messages"`
	// ToolsJSON is the tool list as JSON text, passed to the model unchanged.
	ToolsJSON string `bson:"toolsJson"`
	// HabitsJSON is the habit list sent with the command, to check the tool calls against.
	HabitsJSON string `bson:"habitsJson"`

	Content   string              `bson:"content"`
	ToolCalls []AssistantToolCall `bson:"toolCalls"`
	ErrorCode string              `bson:"errorCode"`

	CreatedAt time.Time `bson:"createdAt"`
	UpdatedAt time.Time `bson:"updatedAt"`
	ExpiresAt time.Time `bson:"expiresAt"`
}

// AssistantMessage is one message of the prompt.
type AssistantMessage struct {
	Role    string `bson:"role"`
	Content string `bson:"content"`
}

// AssistantToolCall is a tool the model asked for. Arguments is the raw JSON text it wrote.
type AssistantToolCall struct {
	Name      string `bson:"name"`
	Arguments string `bson:"arguments"`
}
