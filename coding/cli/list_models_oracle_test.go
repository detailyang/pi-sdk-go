package cli

// pi: packages/coding-agent/src/cli/list-models.ts

type listModelsProbe struct {
	Models []listModelsModel `json:"models"`
	Search string            `json:"search"`
}

type listModelsModel struct {
	Provider      string   `json:"provider"`
	ID            string   `json:"id"`
	ContextWindow int      `json:"contextWindow"`
	MaxTokens     int      `json:"maxTokens"`
	Reasoning     bool     `json:"reasoning"`
	Input         []string `json:"input"`
}
