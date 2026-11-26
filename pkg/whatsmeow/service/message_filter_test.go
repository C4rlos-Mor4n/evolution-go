package whatsmeow_service

import (
	"testing"

	"go.mau.fi/whatsmeow/types"
)

func mustJID(t *testing.T, s string) types.JID {
	t.Helper()
	jid, err := types.ParseJID(s)
	if err != nil {
		t.Fatalf("parse %q: %v", s, err)
	}
	return jid
}

func TestClassifyChat(t *testing.T) {
	cases := map[string]string{
		"5215512345678@s.whatsapp.net":  chatTypeUser,
		"184467440737095@lid":           chatTypeUser,
		"120363025246125486@g.us":       chatTypeGroup,
		"120363414420215202@newsletter": chatTypeNewsletter,
		"status@broadcast":              chatTypeStatus,
		"1795706924@broadcast":          chatTypeBroadcast,
	}
	for in, want := range cases {
		if got := classifyChat(mustJID(t, in)); got != want {
			t.Errorf("classifyChat(%s) = %s, want %s", in, got, want)
		}
	}
}

func TestAnnotateChatType(t *testing.T) {
	data := map[string]interface{}{"Info": map[string]interface{}{"IsGroup": true}}
	annotateChatType(data, mustJID(t, "120363414420215202@newsletter"))
	if data["chatType"] != chatTypeNewsletter || data["isNewsletter"] != true || data["isGroup"] != false {
		t.Fatalf("unexpected flags: %#v", data)
	}
	if info := data["Info"].(map[string]interface{}); info["IsGroup"] != true {
		t.Fatalf("Info must stay untouched: %#v", info)
	}

	data = map[string]interface{}{}
	annotateChatType(data, mustJID(t, "120363025246125486@g.us"))
	if data["chatType"] != chatTypeGroup || data["isGroup"] != true || data["isNewsletter"] != false {
		t.Fatalf("unexpected flags: %#v", data)
	}
}

func TestShouldIgnoreNewsletter(t *testing.T) {
	channel := mustJID(t, "120363414420215202@newsletter")
	group := mustJID(t, "120363025246125486@g.us")
	user := mustJID(t, "5215512345678@s.whatsapp.net")

	tests := []struct {
		name             string
		global, instance bool
		chat             types.JID
		want             bool
	}{
		{"off", false, false, channel, false},
		{"instance", false, true, channel, true},
		{"global", true, false, channel, true},
		{"group untouched", true, true, group, false},
		{"user untouched", true, true, user, false},
	}
	for _, tt := range tests {
		if got := shouldIgnoreNewsletter(tt.global, tt.instance, tt.chat); got != tt.want {
			t.Errorf("%s: got %v, want %v", tt.name, got, tt.want)
		}
	}
}

func TestIsUnsupportedMessage(t *testing.T) {
	for _, typ := range []string{"unknown", "placeholder", "keep in chat", "message history bundle", "encrypted reaction", "encrypted comment", "secret encrypted"} {
		if !isUnsupportedMessage(typ, false) {
			t.Errorf("%q should be unsupported", typ)
		}
	}
	for _, typ := range []string{"text", "image image/jpeg", "sticker image/webp", "reaction", "edit", "revoke", "poll update", "buttons response", "list response"} {
		if isUnsupportedMessage(typ, false) {
			t.Errorf("%q should be forwarded", typ)
		}
	}
	if !isUnsupportedMessage("edit", true) {
		t.Error("an edit that failed to decrypt must not be forwarded")
	}
}

func TestMoveOwnerPushName(t *testing.T) {
	fromMe := map[string]interface{}{"Info": map[string]interface{}{"IsFromMe": true, "PushName": "Cesar Proaño Cevallos"}}
	moveOwnerPushName(fromMe)
	if fromMe["Info"].(map[string]interface{})["PushName"] != "" || fromMe["ownerPushName"] != "Cesar Proaño Cevallos" {
		t.Fatalf("owner name not moved: %#v", fromMe)
	}

	inbound := map[string]interface{}{"Info": map[string]interface{}{"IsFromMe": false, "PushName": "María López"}}
	moveOwnerPushName(inbound)
	if inbound["Info"].(map[string]interface{})["PushName"] != "María López" {
		t.Fatalf("contact name must be kept: %#v", inbound)
	}
	if _, exists := inbound["ownerPushName"]; exists {
		t.Fatalf("ownerPushName must only be set for IsFromMe: %#v", inbound)
	}

	emptyName := map[string]interface{}{"Info": map[string]interface{}{"IsFromMe": true, "PushName": ""}}
	moveOwnerPushName(emptyName)
	if _, exists := emptyName["ownerPushName"]; exists {
		t.Fatalf("empty owner name must not be emitted: %#v", emptyName)
	}

	moveOwnerPushName(map[string]interface{}{}) // no Info: must not panic
}
