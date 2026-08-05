package context

// PromptSources are the stable components rendered into the system prefix.
type PromptSources struct {
	RoleCard         string
	StyleConstraints string
	ToolInstructions string
	SkillIndex       string
	RoleCardID       string
	StyleIDs         []string
	Fallback         bool
}

// PromptBuildRequest is the input to one prompt construction.
type PromptBuildRequest struct {
	Sources               PromptSources
	History               []Message
	TemporaryInstructions string
}

// PromptBuildResult is the output of prompt construction.
type PromptBuildResult struct {
	StableSystemPrompt string
	Messages           []Message
	TokenEstimate      int
}

// PromptBuilder constructs model-ready messages from stable sources and history.
type PromptBuilder interface {
	Build(PromptBuildRequest) (PromptBuildResult, error)
}
