package session

import (
	"encoding/json"

	"github.com/yaoapp/tai-golang/types"
)

// RealtimeStartedReporter is implemented by Session and exposes the most
// recent successful realtime.started payload. It is an optional interface so
// existing Session mocks and wrappers are not broken.
type RealtimeStartedReporter interface {
	// LastRealtimeStarted returns a copy of the most recent successful
	// realtime.started, or false before start and after stop/error/close.
	LastRealtimeStarted() (*types.RealtimeStartedData, bool)
}

// LastRealtimeStarted returns a deep copy of the cached started payload.
func (s *Session) LastRealtimeStarted() (*types.RealtimeStartedData, bool) {
	s.mu.Lock()
	defer s.mu.Unlock()
	if s.lastRealtimeStarted == nil {
		return nil, false
	}
	return cloneRealtimeStarted(s.lastRealtimeStarted), true
}

// clearRealtimeStartedLocked must be called with s.mu held.
func (s *Session) clearRealtimeStartedLocked() {
	s.lastRealtimeStarted = nil
}

func cloneRealtimeStarted(in *types.RealtimeStartedData) *types.RealtimeStartedData {
	if in == nil {
		return nil
	}
	out := &types.RealtimeStartedData{
		AudioChannelID:  in.AudioChannelID,
		MotionChannelID: in.MotionChannelID,
	}
	if in.Capabilities != nil {
		out.Capabilities = make(json.RawMessage, len(in.Capabilities))
		copy(out.Capabilities, in.Capabilities)
	}
	return out
}
