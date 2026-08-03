package agent

import "numen/internal/core/run"

// LifecycleState aliases the run lifecycle stage taxonomy.
type LifecycleState = run.Stage

const (
	StateStarted               LifecycleState = run.StageStarted
	StatePromptBuilt           LifecycleState = run.StagePromptBuilt
	StateModelRequested        LifecycleState = run.StageModelRequested
	StateModelResponded        LifecycleState = run.StageModelResponded
	StateToolCallReceived      LifecycleState = run.StageToolCallReceived
	StateToolExecutionStarted  LifecycleState = run.StageToolExecutionStarted
	StateToolExecutionFinished LifecycleState = run.StageToolExecutionFinished
	StatePermissionDenied      LifecycleState = run.StagePermissionDenied
	StateContextCompressed     LifecycleState = run.StageContextCompressed
	StateSessionPersisted      LifecycleState = run.StageSessionPersisted
	StateFinalResponse         LifecycleState = run.StageFinalResponse
	StateFailed                LifecycleState = run.StageFailed
	StateInterrupted           LifecycleState = run.StageInterrupted
	StateBudgetExceeded        LifecycleState = run.StageBudgetExceeded
)
