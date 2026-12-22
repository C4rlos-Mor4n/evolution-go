package user_service

import "go.mau.fi/whatsmeow/types"

// BlocklistResponse keeps the response shape of 0.7.2 ({DHash, JIDs}) that clients already read, and adds the
// fields of the new whatsmeow blocklist (Items, AddressingMode). Upstream 0.7.3 replaced JIDs with Items; here
// both are returned so no existing field disappears.
type BlocklistResponse struct {
	DHash          string
	JIDs           []types.JID
	Items          []types.BlocklistItem
	AddressingMode types.AddressingMode
}

func newBlocklistResponse(bl *types.Blocklist) *BlocklistResponse {
	if bl == nil {
		return nil
	}

	jids := make([]types.JID, 0, len(bl.Items))
	for _, item := range bl.Items {
		// 0.7.2 listed the blocked users' JIDs: prefer the phone number, fall back to the LID when it is unknown
		if !item.PN.IsEmpty() {
			jids = append(jids, item.PN)
		} else {
			jids = append(jids, item.LID)
		}
	}

	return &BlocklistResponse{
		DHash:          bl.DHash,
		JIDs:           jids,
		Items:          bl.Items,
		AddressingMode: bl.AddressingMode,
	}
}
