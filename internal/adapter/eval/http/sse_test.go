package evalhttp

import (
	"strings"
	"testing"
)

func TestParseSSE(t *testing.T) {
	input := "event: text_delta\ndata: {\"text\":\"hi\"}\n\nevent: done\ndata: {\"status\":\"succeeded\"}\n\n"
	var events []SSEEvent
	if err := ParseSSE(strings.NewReader(input), func(ev SSEEvent) error {
		events = append(events, ev)
		return nil
	}); err != nil {
		t.Fatal(err)
	}
	if len(events) != 2 || events[0].Event != "text_delta" || events[1].Event != "done" {
		t.Fatalf("unexpected events %+v", events)
	}
}
