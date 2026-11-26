package whatsmeow_service

import (
	"testing"

	"go.mau.fi/whatsmeow/store"
)

func TestIsNewerWAVersion(t *testing.T) {
	tests := []struct {
		a, b store.WAVersionContainer
		want bool
	}{
		{store.WAVersionContainer{2, 3000, 1052556849}, store.WAVersionContainer{2, 3000, 1046691727}, true},
		{store.WAVersionContainer{2, 3000, 1046691727}, store.WAVersionContainer{2, 3000, 1052556849}, false},
		{store.WAVersionContainer{2, 3001, 1}, store.WAVersionContainer{2, 3000, 1052556849}, true},
		{store.WAVersionContainer{2, 3000, 1}, store.WAVersionContainer{2, 3000, 1}, false},
	}
	for _, tt := range tests {
		if got := isNewerWAVersion(tt.a, tt.b); got != tt.want {
			t.Errorf("isNewerWAVersion(%v, %v) = %v, want %v", tt.a, tt.b, got, tt.want)
		}
	}
}

func TestApplyHandshakeVersion(t *testing.T) {
	original := store.GetWAVersion()
	t.Cleanup(func() { store.SetWAVersion(original) })

	var w whatsmeowService // nil loggerWrapper: applyHandshakeVersion must not log

	// The floor replaces the older built-in default.
	w.applyHandshakeVersion("test", waVersionFloor, false)
	floor := store.WAVersionContainer{2, 3000, 1052556849}
	if got := store.GetWAVersion(); got != floor {
		t.Fatalf("floor not applied: %v", got)
	}
	if got := store.BaseClientPayload.UserAgent.AppVersion.GetTertiary(); got != floor[2] {
		t.Fatalf("payload AppVersion not refreshed: %d", got)
	}

	// A newer fetched version wins.
	w.applyHandshakeVersion("test", clientVersion{2, 3000, 1060000000}, false)
	if got := store.GetWAVersion(); got[2] != 1060000000 {
		t.Fatalf("newer version not applied: %v", got)
	}

	// An older fetched version never downgrades...
	w.applyHandshakeVersion("test", clientVersion{2, 3000, 1050000000}, false)
	if got := store.GetWAVersion(); got[2] != 1060000000 {
		t.Fatalf("unexpected downgrade: %v", got)
	}

	// ...unless it was configured explicitly (WHATSAPP_VERSION_*).
	w.applyHandshakeVersion("test", clientVersion{2, 3000, 1050000000}, true)
	if got := store.GetWAVersion(); got[2] != 1050000000 {
		t.Fatalf("configured version not forced: %v", got)
	}

	// Zero/invalid versions are ignored.
	w.applyHandshakeVersion("test", clientVersion{}, true)
	if got := store.GetWAVersion(); got[2] != 1050000000 {
		t.Fatalf("zero version applied: %v", got)
	}
}
