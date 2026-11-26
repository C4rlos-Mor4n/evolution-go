package whatsmeow_service

import (
	"sync"

	"go.mau.fi/whatsmeow/store"
)

// Port of upstream PR #230 (evolution-foundation/evolution-go).
//
// whatsmeow sends its package-level waVersion in the handshake. StartClient used to
// write the fetched/configured version only to store.DeviceProps.Version, which is not
// part of the handshake, so the connection kept the library's built-in version and got
// rejected with "Client outdated (405)" once WhatsApp retired it.

var waVersionMu sync.Mutex

// waVersionFloor is applied first, so a failed WhatsApp Web lookup never falls back to
// the (possibly outdated) version built into the pinned whatsmeow.
var waVersionFloor = clientVersion{Major: 2, Minor: 3000, Patch: 1052556849}

// applyHandshakeVersion sets whatsmeow's global handshake version. It never downgrades
// unless force is true (an explicitly configured WHATSAPP_VERSION_*). StartClient runs
// per instance, hence the mutex. store.SetWAVersion also refreshes
// BaseClientPayload.UserAgent.AppVersion in the pinned whatsmeow.
func (w whatsmeowService) applyHandshakeVersion(instanceId string, v clientVersion, force bool) {
	if v.Major <= 0 || v.Minor < 0 || v.Patch < 0 {
		return
	}
	waVersionMu.Lock()
	defer waVersionMu.Unlock()

	next := store.WAVersionContainer{uint32(v.Major), uint32(v.Minor), uint32(v.Patch)}
	current := store.GetWAVersion()
	if next == current || (!force && !isNewerWAVersion(next, current)) {
		return
	}

	store.SetWAVersion(next)
	if w.loggerWrapper != nil {
		w.loggerWrapper.GetLogger(instanceId).LogInfo("[%s] Handshake WhatsApp version set to %s (was %s)", instanceId, next.String(), current.String())
	}
}

// isNewerWAVersion reports whether a is strictly newer than b.
func isNewerWAVersion(a, b store.WAVersionContainer) bool {
	for i := range a {
		if a[i] != b[i] {
			return a[i] > b[i]
		}
	}
	return false
}
