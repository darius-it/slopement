package matrix

import (
	"net/http"
	"strings"

	"maunium.net/go/mautrix/event"

	"slopement/model"
)

var _ model.SyncPresenceControl = (*Source)(nil)

// SyncPresence is the session's requested poll setting, not Me().Presence.
func (s *Source) SyncPresence() model.SyncPresence {
	s.kick.mu.Lock()
	defer s.kick.mu.Unlock()
	return s.kick.presence
}

// SetSyncPresence changes subsequent /sync requests without interrupting
// the current poll or processing its response.
func (s *Source) SetSyncPresence(mode model.SyncPresence) bool {
	switch mode {
	case model.SyncPresenceActive, model.SyncPresenceIdle, model.SyncPresencePassive:
	default:
		return false
	}
	s.kick.mu.Lock()
	s.kick.presence = mode
	s.kick.mu.Unlock()
	return true
}

// bindSyncPresence installs the hook before the client is used concurrently.
// mautrix reads SyncPresence inside its loop, so don't mutate that field.
// Add the latest selection to each outgoing poll instead, without touching
// the SDK's request/response lifecycle or its retry and token handling.
func (s *Source) bindSyncPresence() {
	previous := s.cli.RequestHook
	s.cli.RequestHook = func(req *http.Request) {
		if req.Method == http.MethodGet && strings.HasSuffix(req.URL.Path, "/_matrix/client/v3/sync") {
			query := req.URL.Query()
			query.Set("set_presence", string(wireSyncPresence(s.SyncPresence())))
			req.URL.RawQuery = query.Encode()
		}
		if previous != nil {
			previous(req)
		}
	}
}

func wireSyncPresence(mode model.SyncPresence) event.Presence {
	switch mode {
	case model.SyncPresenceIdle:
		return event.PresenceUnavailable
	case model.SyncPresencePassive:
		return event.PresenceOffline
	default:
		return event.PresenceOnline
	}
}
