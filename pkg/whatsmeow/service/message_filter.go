package whatsmeow_service

import (
	"go.mau.fi/whatsmeow/types"
)

// KRIONIX: chat classification and webhook filtering for incoming messages.

// Chat types exposed as data.chatType in the Message webhook payload.
const (
	chatTypeUser       = "user"       // @s.whatsapp.net or @lid
	chatTypeGroup      = "group"      // @g.us
	chatTypeNewsletter = "newsletter" // @newsletter (WhatsApp channel)
	chatTypeStatus     = "status"     // status@broadcast
	chatTypeBroadcast  = "broadcast"  // other @broadcast (broadcast lists)
	chatTypeOther      = "other"
)

// classifyChat returns the chat type of a JID by its server.
func classifyChat(chat types.JID) string {
	switch chat.Server {
	case types.DefaultUserServer, types.HiddenUserServer, types.LegacyUserServer:
		return chatTypeUser
	case types.GroupServer:
		return chatTypeGroup
	case types.NewsletterServer:
		return chatTypeNewsletter
	case types.BroadcastServer:
		if chat.User == types.StatusBroadcastJID.User {
			return chatTypeStatus
		}
		return chatTypeBroadcast
	default:
		return chatTypeOther
	}
}

// annotateChatType adds top-level chat flags to the Message webhook payload. It never
// touches Info: Info.IsGroup keeps whatsmeow's meaning (groups and broadcast lists),
// while isGroup here is true only for @g.us.
func annotateChatType(dataMap map[string]interface{}, chat types.JID) {
	chatType := classifyChat(chat)
	dataMap["chatType"] = chatType
	dataMap["isGroup"] = chatType == chatTypeGroup
	dataMap["isNewsletter"] = chatType == chatTypeNewsletter
}

// shouldIgnoreNewsletter reports whether a channel (@newsletter) event must be dropped,
// either globally (EVENT_IGNORE_NEWSLETTER) or for this instance (ignoreNewsletters).
func shouldIgnoreNewsletter(globalIgnore, instanceIgnore bool, chat types.JID) bool {
	return (globalIgnore || instanceIgnore) && chat.Server == types.NewsletterServer
}

// unsupportedMessageTypes are utils.GetMessageType results with no displayable content.
// Forwarding them made consumers render empty "unsupported message" bubbles.
var unsupportedMessageTypes = map[string]bool{
	"unknown":                true,
	"placeholder":            true,
	"keep in chat":           true,
	"message history bundle": true,
	"encrypted reaction":     true,
	"encrypted comment":      true,
	"secret encrypted":       true,
}

// isUnsupportedMessage reports whether a message should be withheld from webhooks:
// a type without displayable content, or an edit whose new content could not be
// decrypted (only the encrypted envelope would be forwarded).
func isUnsupportedMessage(parsedMessageType string, decryptFailed bool) bool {
	return decryptFailed || unsupportedMessageTypes[parsedMessageType]
}
