package agent

import (
	"numen/internal/core/run"
	"numen/internal/core/tool"
)

// unfinishedCalls returns tool calls that were received but never started.
func unfinishedCalls(r run.Run) []tool.Call {
	out := make([]tool.Call, 0)
	for _, c := range r.ToolCalls {
		if c.Status == tool.CallUnfinished {
			out = append(out, c)
		}
	}
	return out
}
