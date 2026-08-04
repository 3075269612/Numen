package run

import "context"

// RunContext carries the run identity into adapters and tools.
type RunContext struct {
	RunID     string
	SessionID string
	UserID    string
	RoleID    string
}

type runContextKey struct{}

func WithRunContext(ctx context.Context, rc RunContext) context.Context {
	return context.WithValue(ctx, runContextKey{}, rc)
}

func RunContextFrom(ctx context.Context) (RunContext, bool) {
	rc, ok := ctx.Value(runContextKey{}).(RunContext)
	return rc, ok
}
