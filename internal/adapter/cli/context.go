package cli

import (
	"context"
	"fmt"

	corectx "numen/internal/core/context"
	"numen/internal/core/persona"
)

// SessionShow prints one session.
func (a *App) SessionShow(sessionID string) {
	if a.Sessions == nil {
		Failure("tool_error", "SESSION_STORE_UNAVAILABLE", "session store not configured")
		return
	}
	s, err := a.Sessions.Get(sessionID)
	if err != nil {
		Failure("not_found", "SESSION_NOT_FOUND", err.Error())
		return
	}
	Success(s)
}

// SessionMessages prints the raw message history.
func (a *App) SessionMessages(sessionID string, limit int) {
	if a.Sessions == nil {
		Failure("tool_error", "SESSION_STORE_UNAVAILABLE", "session store not configured")
		return
	}
	messages, err := a.Sessions.LoadMessages(sessionID)
	if err != nil {
		Failure("not_found", "SESSION_NOT_FOUND", err.Error())
		return
	}
	if limit > 0 && len(messages) > limit {
		messages = messages[len(messages)-limit:]
	}
	Success(map[string]any{"messages": messages})
}

// SessionList prints all sessions for one user, newest first.
func (a *App) SessionList(userID string) {
	if a.Sessions == nil {
		Failure("tool_error", "SESSION_STORE_UNAVAILABLE", "session store not configured")
		return
	}
	list, err := a.Sessions.ListByUser(userID)
	if err != nil {
		Failure("invalid", "SESSION_LIST_FAILED", err.Error())
		return
	}
	Success(map[string]any{"sessions": list})
}

// ContextBuild builds a prompt and prints stable prefix plus messages.
func (a *App) ContextBuild(sessionID, instructions string) {
	if a.Sessions == nil {
		Failure("tool_error", "SESSION_STORE_UNAVAILABLE", "session store not configured")
		return
	}
	s, err := a.Sessions.Get(sessionID)
	if err != nil {
		Failure("not_found", "SESSION_NOT_FOUND", err.Error())
		return
	}
	a.ContextBuildWithRole(sessionID, s.UserID, "default", instructions)
}

// ContextBuildWithRole builds a prompt with explicit user and role persona sources.
func (a *App) ContextBuildWithRole(sessionID, userID, roleID, instructions string) {
	if a.Sessions == nil || a.PromptBuilder == nil {
		Failure("tool_error", "PROMPT_BUILDER_UNAVAILABLE", "prompt builder not configured")
		return
	}
	session, err := a.Sessions.Get(sessionID)
	if err != nil {
		Failure("not_found", "SESSION_NOT_FOUND", err.Error())
		return
	}
	if userID == "" {
		userID = session.UserID
	}
	if userID != session.UserID {
		Failure("denied", "IDENTITY_BOUNDARY", "user does not own session")
		return
	}
	if roleID == "" {
		roleID = "default"
	}
	history, err := a.Sessions.LoadMessages(sessionID)
	if err != nil {
		Failure("not_found", "SESSION_NOT_FOUND", err.Error())
		return
	}
	sources := corectx.PromptSources{
		RoleCard:         "Numen agent",
		StyleConstraints: "Concise, structured, and verifiable.",
	}
	if a.Personas != nil {
		sources, _, err = a.Personas.Resolve(userID, roleID)
		if err != nil {
			Failure("invalid", "ROLE_RESOLVE_FAILED", err.Error())
			return
		}
	} else {
		sources = persona.DefaultSources()
	}
	res, err := a.PromptBuilder.Build(corectx.PromptBuildRequest{
		Sources:               sources,
		History:               history,
		TemporaryInstructions: instructions,
	})
	if err != nil {
		Failure("invalid", "PROMPT_BUILD_FAILED", err.Error())
		return
	}
	Success(map[string]any{
		"stableSystemPrompt": res.StableSystemPrompt,
		"messages":           res.Messages,
		"tokenEstimate":      res.TokenEstimate,
	})
}

// ContextCompress runs a compression pass and prints the result.
func (a *App) ContextCompress(sessionID string, inputTokens int) {
	if a.Sessions == nil || a.Compressor == nil || a.ModelClient == nil {
		Failure("tool_error", "COMPRESSOR_UNAVAILABLE", "compressor not configured")
		return
	}
	session, err := a.Sessions.Get(sessionID)
	if err != nil {
		Failure("not_found", "SESSION_NOT_FOUND", err.Error())
		return
	}
	history, err := a.Sessions.LoadMessages(sessionID)
	if err != nil {
		Failure("not_found", "SESSION_NOT_FOUND", err.Error())
		return
	}
	policy := corectx.DefaultCompressionPolicy()
	usage := corectx.UsageInfo{InputTokens: inputTokens}
	if !a.Compressor.ShouldCompress(usage, policy) {
		a.trace("context", "context_compression_skipped", map[string]any{
			"sessionId": sessionID, "inputTokens": inputTokens,
		})
		Success(map[string]any{"compressed": false, "checkpoint": nil, "contextMessages": nil, "retainedEstimate": 0})
		return
	}
	res, err := a.Compressor.Compress(
		context.Background(),
		history,
		sessionID,
		session.UserID,
		"default",
		policy,
		a.ModelClient,
		a.MemoryWriter,
		a.Checkpoints,
	)
	if err != nil {
		a.trace("context", "context_compress_failed", map[string]any{"sessionId": sessionID, "error": errText(err)})
		Failure("tool_error", "COMPRESS_FAILED", err.Error())
		return
	}
	a.trace("context", "context_compressed", map[string]any{
		"sessionId": sessionID, "compressed": res.Compressed,
		"checkpointId": checkpointID(res.Checkpoint),
	})
	Success(map[string]any{
		"compressed":       res.Compressed,
		"checkpoint":       res.Checkpoint,
		"contextMessages":  res.ContextMessages,
		"retainedEstimate": res.RetainedEstimate,
	})
}

// ContextCheckpoints lists checkpoints for a session.
func (a *App) ContextCheckpoints(sessionID string) {
	if a.Checkpoints == nil {
		Failure("tool_error", "CHECKPOINT_STORE_UNAVAILABLE", "checkpoint store not configured")
		return
	}
	list, err := a.Checkpoints.ListBySession(sessionID)
	if err != nil {
		a.trace("context", "checkpoint_list_failed", map[string]any{"sessionId": sessionID, "error": errText(err)})
		Failure("tool_error", "CHECKPOINT_LIST_FAILED", err.Error())
		return
	}
	a.trace("context", "checkpoint_listed", map[string]any{"sessionId": sessionID, "count": len(list)})
	Success(map[string]any{"checkpoints": list})
}

// ContextCheckpointGet prints one checkpoint.
func (a *App) ContextCheckpointGet(id string) {
	if a.Checkpoints == nil {
		Failure("tool_error", "CHECKPOINT_STORE_UNAVAILABLE", "checkpoint store not configured")
		return
	}
	c, err := a.Checkpoints.Get(id)
	if err != nil {
		a.trace("context", "checkpoint_get_failed", map[string]any{"checkpointId": id, "error": errText(err)})
		Failure("not_found", "CHECKPOINT_NOT_FOUND", err.Error())
		return
	}
	a.trace("context", "checkpoint_get", map[string]any{"checkpointId": id})
	Success(c)
}

func errText(err error) string {
	if err == nil {
		return ""
	}
	return fmt.Sprint(err)
}

func checkpointID(c *corectx.ContextCheckpoint) string {
	if c == nil {
		return ""
	}
	return c.CheckpointID
}
