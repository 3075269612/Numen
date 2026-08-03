// Package agent defines the single-agent lifecycle and orchestration domain.
//
// ConversationLoop is the only execution loop shared by plain chat and SSE
// streams. Plain chat simply runs without an EventSink.
package agent
