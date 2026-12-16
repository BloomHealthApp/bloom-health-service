package config

// AssistantConfig is the "assistant" section of the config file: the habit voice assistant, whose model
// call bloom-health-task-worker makes from the queue.
type AssistantConfig struct {
	// Enabled turns the endpoints on. Turn it on only where a worker is running.
	Enabled bool `mapstructure:"enabled"`
	// Model is the vendor's model id, queued with each command.
	Model string `mapstructure:"model"`
	// ReasoningEffort is sent when set ("low" keeps commands fast on reasoning models).
	ReasoningEffort string `mapstructure:"reasoningEffort"`
	// DailyCap is the number of commands a user may send per UTC day.
	DailyCap int `mapstructure:"dailyCap"`
}

// WithDefaults fills unset values.
func (c AssistantConfig) WithDefaults() AssistantConfig {
	if c.Model == "" {
		c.Model = "openai/gpt-oss-120b"
	}
	if c.DailyCap <= 0 {
		c.DailyCap = 100
	}
	return c
}
