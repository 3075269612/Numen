package evalhttp

import (
	"bufio"
	"fmt"
	"io"
	"strings"
)

// SSEEvent is one parsed Server-Sent Event frame.
type SSEEvent struct {
	Event string
	Data  []byte
}

// ParseSSE reads `event:` and `data:` lines and invokes onEvent for each frame.
func ParseSSE(r io.Reader, onEvent func(SSEEvent) error) error {
	scanner := bufio.NewScanner(r)
	scanner.Buffer(make([]byte, 0, 64*1024), 4*1024*1024)
	var event string
	var data strings.Builder
	flush := func() error {
		if event == "" && data.Len() == 0 {
			return nil
		}
		if err := onEvent(SSEEvent{Event: event, Data: []byte(data.String())}); err != nil {
			return err
		}
		event = ""
		data.Reset()
		return nil
	}
	for scanner.Scan() {
		line := scanner.Text()
		if line == "" {
			if err := flush(); err != nil {
				return err
			}
			continue
		}
		if strings.HasPrefix(line, "event:") {
			event = strings.TrimSpace(strings.TrimPrefix(line, "event:"))
			continue
		}
		if strings.HasPrefix(line, "data:") {
			if data.Len() > 0 {
				data.WriteByte('\n')
			}
			data.WriteString(strings.TrimPrefix(line, "data:"))
			continue
		}
	}
	if err := scanner.Err(); err != nil {
		return err
	}
	if err := flush(); err != nil {
		return err
	}
	if event != "" || data.Len() > 0 {
		return fmt.Errorf("unterminated SSE frame")
	}
	return nil
}
