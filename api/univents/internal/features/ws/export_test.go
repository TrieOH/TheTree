package ws

import (
	"encoding/json"
	"uuid"
)

// Test-only accessors (export_test pattern): expose hub internals to the
// external test package without widening the real API.

// FrameShape is the testable view of one outbound frame.
type FrameShape struct {
	Type     string
	Terminal bool
}

// FramesForForTest maps a purchase status to the frames the hub would push,
// without needing a live socket. Exercises the dedupe/terminal logic.
func (o *Operations) FramesForForTest(status string, purchaseID uuid.UUID, intentID *uuid.UUID, statusChanged bool) []FrameShape {
	out := o.hub.framesFor(status, purchaseID, intentID, statusChanged)
	shapes := make([]FrameShape, 0, len(out))
	for _, f := range out {
		var decoded frame
		_ = json.Unmarshal(f.data, &decoded)
		shapes = append(shapes, FrameShape{Type: decoded.Type, Terminal: f.terminal})
	}
	return shapes
}
