package user_service

import (
	"encoding/json"
	"testing"

	"go.mau.fi/whatsmeow/types"
)

// KRIONIX rc10: whatsmeow 0.7.3 replaced Blocklist.JIDs with Items; the API keeps JIDs and adds the new fields.
func TestBlocklistResponseKeepsJIDs(t *testing.T) {
	bl := &types.Blocklist{
		DHash: "1700000000",
		Items: []types.BlocklistItem{
			{LID: types.NewJID("111", types.HiddenUserServer), PN: types.NewJID("593991112233", types.DefaultUserServer), Active: true},
			{LID: types.NewJID("222", types.HiddenUserServer), Active: true},
		},
	}

	raw, err := json.Marshal(newBlocklistResponse(bl))
	if err != nil {
		t.Fatal(err)
	}
	var got map[string]interface{}
	if err := json.Unmarshal(raw, &got); err != nil {
		t.Fatal(err)
	}

	jids, _ := got["JIDs"].([]interface{})
	if got["DHash"] != "1700000000" || len(jids) != 2 || jids[0] != "593991112233@s.whatsapp.net" || jids[1] != "222@lid" {
		t.Fatalf("0.7.2 fields changed: %s", raw)
	}
	if items, _ := got["Items"].([]interface{}); len(items) != 2 {
		t.Fatalf("new Items missing: %s", raw)
	}
	if _, ok := got["AddressingMode"]; !ok {
		t.Fatalf("AddressingMode missing: %s", raw)
	}
	if newBlocklistResponse(nil) != nil {
		t.Fatal("nil blocklist must stay nil")
	}
}
