package whatsmeow_service

import (
	"context"
	"time"

	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/types"
)

// KRIONIX: when WhatsApp only sends the @lid (no sender_pn / peer_recipient_pn), the webhook used to go out
// without any phone number and consumers dropped the message. whatsmeow keeps every LID<->PN mapping it has
// learnt (contacts, history sync, earlier messages); look the phone number up there before the webhook.

// pnForLIDGetter is the part of whatsmeow's LID store used here (store.LIDStore satisfies it).
type pnForLIDGetter interface {
	GetPNForLID(ctx context.Context, lid types.JID) (types.JID, error)
}

// The lookup is a single indexed query on the auth database; never let it hold the event handler for long.
const lidLookupTimeout = 2 * time.Second

func lidStoreOf(client *whatsmeow.Client) pnForLIDGetter {
	if client == nil || client.Store == nil || client.Store.LIDs == nil {
		return nil
	}
	return client.Store.LIDs
}

func isPhoneJID(jid types.JID) bool {
	return jid.Server == types.DefaultUserServer && jid.User != ""
}

// lookupPNForLID returns the phone-number JID (without device) whatsmeow has stored for lid.
func lookupPNForLID(getter pnForLIDGetter, lid types.JID) (types.JID, bool) {
	if getter == nil || lid.Server != types.HiddenUserServer || lid.User == "" {
		return types.EmptyJID, false
	}
	ctx, cancel := context.WithTimeout(context.Background(), lidLookupTimeout)
	defer cancel()
	pn, err := getter.GetPNForLID(ctx, lid.ToNonAD())
	if err != nil || !isPhoneJID(pn) {
		return types.EmptyJID, false
	}
	return pn.ToNonAD(), true
}

// fillSenderAltFromLIDStore sets SenderAlt to the stored phone number when Sender is a @lid and WhatsApp sent
// no phone alternative. The existing swap then delivers Sender/Chat as the phone and SenderAlt as the @lid,
// exactly as when WhatsApp itself sends sender_pn. Unknown LIDs leave the event untouched.
//
// Own messages are left to fillOwnFromLIDStore: the swap below would also overwrite an @lid Chat (the
// recipient) with the sender's phone, which for an own message is the owner's number.
func fillSenderAltFromLIDStore(getter pnForLIDGetter, info *types.MessageInfo) bool {
	if info.IsFromMe || info.Sender.Server != types.HiddenUserServer || isPhoneJID(info.SenderAlt) {
		return false
	}
	pn, ok := lookupPNForLID(getter, info.Sender)
	if !ok {
		return false
	}
	info.SenderAlt = pn
	return true
}

// fillOwnFromLIDStore covers messages sent from the owner's phone when WhatsApp only sent @lid addresses:
//   - Sender (the owner) @lid without a phone alternative: Sender becomes the phone, SenderAlt the @lid;
//   - Chat (the contact, not groups) @lid without peer_recipient_pn: Chat becomes the phone, RecipientAlt the @lid.
//
// Each side is resolved on its own; whatever is unknown stays as it is.
func fillOwnFromLIDStore(getter pnForLIDGetter, info *types.MessageInfo) (senderResolved, chatResolved bool) {
	if !info.IsFromMe {
		return false, false
	}
	if info.Sender.Server == types.HiddenUserServer && !isPhoneJID(info.SenderAlt) {
		if pn, ok := lookupPNForLID(getter, info.Sender); ok {
			info.SenderAlt = info.Sender.ToNonAD()
			info.Sender = pn
			senderResolved = true
		}
	}
	if !info.IsGroup && info.Chat.Server == types.HiddenUserServer && !isPhoneJID(info.RecipientAlt) {
		if pn, ok := lookupPNForLID(getter, info.Chat); ok {
			info.RecipientAlt = info.Chat.ToNonAD()
			info.Chat = pn
			chatResolved = true
		}
	}
	return senderResolved, chatResolved
}
