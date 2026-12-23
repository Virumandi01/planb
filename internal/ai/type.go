package ai

// Config controls whether the AI subsystem is active.
type Config struct {
	Enabled  bool   `json:"enabled"`
	Endpoint string `json:"endpoint"` // e.g., http://127.0.0.1:11434/v1/chat/completions
	Model    string `json:"model"`    // e.g., qwen3:0.6b or smollm2:135m
	APIKey   string `json:"api_key,omitempty"`
}

// ActionRequest is the strict JSON returned when parsing natural language.
type ActionRequest struct {
	Action string `json:"action"` // "start", "stop", "restart", "port", "info", "delete"
	ID     string `json:"id"`
	Port   int    `json:"port,omitempty"`
	Reason string `json:"reason,omitempty"`
}

// ErrorReport is the structured JSON saved to errors.jsonl on failure.
type ErrorReport struct {
	ID              string `json:"id"`
	ErrorCode       string `json:"error_code"`
	Severity        string `json:"severity"` // "INFO", "WARN", "HIGH", "CRITICAL"
	Summary         string `json:"summary"`
	SuggestedAction string `json:"suggested_action"`
	LogsExcerpt     string `json:"logs_excerpt"`
}
