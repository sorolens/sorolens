package cmd

import (
	"context"
	"testing"

	"github.com/sorolens/sorolens/cli/internal/client"
)

func TestStreamEventsWithCount(t *testing.T) {
	frames := []client.StreamMessage{
		{Type: "connected"},
		{Type: "ping"},
		{Type: "event", Event: &client.Event{ID: "evt-1", Type: "transfer"}},
		{Type: "ping"},
		{Type: "event", Event: &client.Event{ID: "evt-2", Type: "mint"}},
		{Type: "event", Event: &client.Event{ID: "evt-3", Type: "burn"}},
	}

	var printed []string
	err := streamEventsWithCount(context.Background(), func(ctx context.Context, handler func(client.StreamMessage) error) error {
		for _, frame := range frames {
			if ctx.Err() != nil {
				break
			}
			if err := handler(frame); err != nil {
				return err
			}
		}
		return nil
	}, 2, func(msg client.StreamMessage) error {
		if msg.Type == "event" && msg.Event != nil {
			printed = append(printed, msg.Event.ID)
		}
		return nil
	})
	if err != nil {
		t.Fatalf("unexpected error: %v", err)
	}

	if len(printed) != 2 || printed[0] != "evt-1" || printed[1] != "evt-2" {
		t.Fatalf("printed events = %v, want [evt-1 evt-2]", printed)
	}
}
