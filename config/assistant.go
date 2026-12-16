package config

// AssistantConfig is the "assistant" section of the config file: the habit voice assistant, which calls the
// model from this service so a command is answered in one request.
type AssistantConfig struct {
	// BaseURL is an OpenAI-compatible API root, ".../v1".
	BaseURL string `mapstructure:"baseUrl"`
	Model   string `mapstructure:"model"`
	// ReasoningEffort is sent when set ("low" keeps commands fast on reasoning models).
	ReasoningEffort string `mapstructure:"reasoningEffort"`
	// TimeoutSeconds bounds the model call and must stay under the request timeout.
	TimeoutSeconds int `mapstructure:"timeoutSeconds"`
	// DailyCap is the number of commands a user may send per UTC day.
	DailyCap int `mapstructure:"dailyCap"`
	// APIKey comes from GROQ_API_KEY only. Empty turns the assistant off.
	APIKey string `mapstructure:"-"`
}

// WithDefaults fills unset values.
func (c AssistantConfig) WithDefaults() AssistantConfig {
	if c.BaseURL == "" {
		c.BaseURL = "https://api.groq.com/openai/v1"
	}
	if c.Model == "" {
		c.Model = "openai/gpt-oss-120b"
	}
	if c.TimeoutSeconds <= 0 || c.TimeoutSeconds > 10 {
		c.TimeoutSeconds = 9
	}
	if c.DailyCap <= 0 {
		c.DailyCap = 100
	}
	return c
}
