package defaultcompress

import (
	"context"
	"encoding/json"
	"fmt"
	"strings"
	"time"

	corectx "numen/internal/core/context"
	"numen/internal/core/memory"
)

// Compressor implements the usage-driven dual-watermark context compressor.
type Compressor struct {
	Now func() time.Time
}

// New returns a compressor.
func New() *Compressor {
	return &Compressor{Now: time.Now}
}

// ShouldCompress reports whether real usage crossed the high watermark.
func (c *Compressor) ShouldCompress(usage corectx.UsageInfo, policy corectx.CompressionPolicy) bool {
	if policy.MaxContextTokens <= 0 {
		return false
	}
	return float64(usage.InputTokens)/float64(policy.MaxContextTokens) >= policy.HighWatermark
}

// Compress summarizes the middle of history without modifying raw history.
func (c *Compressor) Compress(
	ctx context.Context,
	history []corectx.Message,
	sessionID string,
	userID string,
	roleID string,
	policy corectx.CompressionPolicy,
	client corectx.ModelClient,
	writer memory.SerializedMemoryWriter,
	checkpoints corectx.ContextCheckpointStore,
) (corectx.CompressionResult, error) {
	if err := policy.Validate(); err != nil {
		return corectx.CompressionResult{}, err
	}
	if client == nil {
		return corectx.CompressionResult{}, fmt.Errorf("model client required")
	}
	first := minInt(policy.ProtectFirstMessages, len(history))
	tail := policy.ProtectRecentRounds * 2
	tailStart := len(history) - tail
	if tailStart < first {
		tailStart = first
	}
	midStart := adjustStart(history, first, tailStart)
	midEnd := adjustEnd(history, midStart, tailStart)
	if midEnd <= midStart {
		return corectx.CompressionResult{Compressed: false}, nil
	}
	mid := append([]corectx.Message(nil), history[midStart:midEnd]...)
	prompt := buildCompressionPrompt(mid)
	resp, err := client.Chat(ctx, corectx.ChatRequest{
		Messages:    []corectx.Message{{ID: "compress", Role: corectx.RoleUser, Content: prompt}},
		MaxTokens:   2048,
		Temperature: 0.2,
	})
	if err != nil {
		return corectx.CompressionResult{Compressed: false}, err
	}
	summaryText, writes := parseSummary(resp.Content)
	now := c.Now()
	checkpoint := &corectx.ContextCheckpoint{
		CheckpointID:          fmt.Sprintf("checkpoint-%s-%d", sessionID, now.UnixNano()),
		SessionID:             sessionID,
		SummaryText:           summaryText,
		FirstRemovedMessageID: mid[0].ID,
		LastRemovedMessageID:  mid[len(mid)-1].ID,
		CreatedAt:             now,
	}
	if checkpoints != nil {
		if err := checkpoints.Save(*checkpoint); err != nil {
			return corectx.CompressionResult{Compressed: false}, err
		}
	}
	var memoryWrites []memory.MemoryWriteRequest
	if writer != nil && len(writes) > 0 {
		for _, w := range writes {
			req := memory.MemoryWriteRequest{
				MemoryID:        fmt.Sprintf("mem-%d-%d", now.UnixNano(), len(memoryWrites)),
				UserID:          userID,
				RoleID:          roleID,
				Category:        w.Category,
				Scope:           memory.ScopeRole,
				Content:         w.Content,
				SourceSessionID: sessionID,
				SourceTraceID:   checkpoint.CheckpointID,
				Confidence:      80,
			}
			if _, err := writer.SubmitAsync(req); err == nil {
				memoryWrites = append(memoryWrites, req)
			}
		}
	}
	summaryMsg := corectx.Message{
		ID:   fmt.Sprintf("summary-%s", checkpoint.CheckpointID),
		Role: corectx.RoleUser,
		Content: fmt.Sprintf("[Context Summary checkpoint=%s first=%s last=%s]\n%s",
			checkpoint.CheckpointID, checkpoint.FirstRemovedMessageID, checkpoint.LastRemovedMessageID, summaryText),
		CreatedAt: now,
	}
	contextMessages := append([]corectx.Message(nil), history[:midStart]...)
	contextMessages = append(contextMessages, summaryMsg)
	contextMessages = append(contextMessages, history[midEnd:]...)
	return corectx.CompressionResult{
		Compressed:       true,
		Checkpoint:       checkpoint,
		MemoryWrites:     memoryWrites,
		ContextMessages:  contextMessages,
		RetainedEstimate: estimateMessages(contextMessages),
	}, nil
}

type parsedWrite struct {
	Category memory.MemoryCategory
	Content  string
}

func parseSummary(raw string) (string, []parsedWrite) {
	var payload struct {
		Summary      string `json:"summary"`
		MemoryWrites []struct {
			Category string `json:"category"`
			Content  string `json:"content"`
		} `json:"memory_writes"`
	}
	if err := json.Unmarshal([]byte(raw), &payload); err == nil && payload.Summary != "" {
		var writes []parsedWrite
		for _, w := range payload.MemoryWrites {
			if cat, ok := memory.ParseMemoryCategory(w.Category); ok && w.Content != "" {
				writes = append(writes, parsedWrite{Category: cat, Content: w.Content})
			}
		}
		return payload.Summary, writes
	}
	return strings.TrimSpace(raw), nil
}

func buildCompressionPrompt(messages []corectx.Message) string {
	var b strings.Builder
	b.WriteString("以下是一段对话历史，请提炼摘要。输出必须是合法 JSON：\n")
	b.WriteString("{\"summary\":\"...\",\"memory_writes\":[{\"category\":\"EVENT|GOAL|PREFERENCE|RELATIONSHIP|PROFILE|SUMMARY\",\"content\":\"...\"}]}\n")
	b.WriteString("只把可跨会话的持久事实放入 memory_writes。对话历史：\n")
	for _, m := range messages {
		fmt.Fprintf(&b, "[%s]: %s\n", strings.ToUpper(string(m.Role)), m.Content)
	}
	return b.String()
}

func adjustStart(history []corectx.Message, start, end int) int {
	for start < end && history[start].Role == corectx.RoleTool {
		start++
	}
	return start
}

func adjustEnd(history []corectx.Message, start, end int) int {
	for end > start {
		last := history[end-1]
		if last.Role == corectx.RoleAssistant && len(last.ToolCalls) > 0 {
			end--
			continue
		}
		if last.Role == corectx.RoleTool {
			assistant := end - 2
			if assistant >= start && history[assistant].Role == corectx.RoleAssistant && len(history[assistant].ToolCalls) > 0 {
				end = assistant
				continue
			}
		}
		break
	}
	return end
}

func estimateMessages(messages []corectx.Message) int {
	n := 0
	for _, m := range messages {
		n += len(m.Content)
	}
	return n / 4
}

func minInt(a, b int) int {
	if a < b {
		return a
	}
	return b
}
