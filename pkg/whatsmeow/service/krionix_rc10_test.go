package whatsmeow_service

// KRIONIX rc10: end-to-end through myEventHandler. These tests only use types that also exist in rc9, so the
// same file runs against rc9 and fails there on behaviour (not on compilation).

import (
	"context"
	"encoding/json"
	"os"
	"path/filepath"
	"strings"
	"testing"
	"time"

	instance_model "github.com/evolution-foundation/evolution-go/pkg/instance/model"
	instance_repository "github.com/evolution-foundation/evolution-go/pkg/instance/repository"
	"github.com/evolution-foundation/evolution-go/pkg/passkey/ceremony"
	"github.com/patrickmn/go-cache"
	"go.mau.fi/whatsmeow"
	"go.mau.fi/whatsmeow/proto/waE2E"
	"go.mau.fi/whatsmeow/store"
	"go.mau.fi/whatsmeow/types"
	"go.mau.fi/whatsmeow/types/events"
	"google.golang.org/protobuf/proto"
)

const (
	rc10ContactPhone = "593991112233"
	rc10ContactLID   = "123456789012345"
	rc10OwnerPhone   = "593987654321"
	rc10OwnerLID     = "998877665544332"
)

// fakeLIDStore implements store.LIDStore with an in-memory LID -> PN map.
type fakeLIDStore struct{ pnByLID map[string]string }

func (f *fakeLIDStore) PutManyLIDMappings(context.Context, []store.LIDMapping) error { return nil }
func (f *fakeLIDStore) PutLIDMapping(context.Context, types.JID, types.JID) error    { return nil }
func (f *fakeLIDStore) GetLIDForPN(context.Context, types.JID) (types.JID, error) {
	return types.EmptyJID, nil
}
func (f *fakeLIDStore) GetManyLIDsForPNs(context.Context, []types.JID) (map[types.JID]types.JID, error) {
	return nil, nil
}
func (f *fakeLIDStore) GetPNForLID(_ context.Context, lid types.JID) (types.JID, error) {
	if pn, ok := f.pnByLID[lid.User]; ok {
		return types.NewJID(pn, types.DefaultUserServer), nil
	}
	return types.EmptyJID, nil
}

func clientWithLIDs(mapping map[string]string) *whatsmeow.Client {
	return &whatsmeow.Client{Store: &store.Device{LIDs: &fakeLIDStore{pnByLID: mapping}}}
}

func lidJID(user string) types.JID { return types.NewJID(user, types.HiddenUserServer) }
func pnJID(user string) types.JID  { return types.NewJID(user, types.DefaultUserServer) }

func rc10TextEvent(src types.MessageSource) *events.Message {
	return &events.Message{
		Info: types.MessageInfo{
			ID: "rc10-msg", Type: "text", PushName: "Cliente", Timestamp: time.Unix(1700000000, 0),
			MessageSource: src,
		},
		Message: &waE2E.Message{Conversation: proto.String("hola")},
	}
}

func webhookInfo(t *testing.T, data map[string]interface{}) map[string]interface{} {
	t.Helper()
	info, ok := data["Info"].(map[string]interface{})
	if !ok {
		t.Fatalf("webhook without Info: %v", data)
	}
	return info
}

func TestRC10InboundLIDOnlyGetsPhoneFromStore(t *testing.T) {
	event := rc10TextEvent(types.MessageSource{Chat: lidJID(rc10ContactLID), Sender: lidJID(rc10ContactLID)})
	handler, capture := editHandlerFixture(t, clientWithLIDs(map[string]string{rc10ContactLID: rc10ContactPhone}))

	handler.myEventHandler(event)
	info := webhookInfo(t, capturedEditWebhook(t, capture))

	if info["Sender"] != pnJID(rc10ContactPhone).String() || info["Chat"] != pnJID(rc10ContactPhone).String() {
		t.Fatalf("Sender/Chat must be the stored phone: sender=%v chat=%v", info["Sender"], info["Chat"])
	}
	if info["SenderAlt"] != lidJID(rc10ContactLID).String() {
		t.Fatalf("SenderAlt must keep the @lid: %v", info["SenderAlt"])
	}
}

func TestRC10InboundUnknownLIDIsSentAsBefore(t *testing.T) {
	event := rc10TextEvent(types.MessageSource{Chat: lidJID(rc10ContactLID), Sender: lidJID(rc10ContactLID)})
	handler, capture := editHandlerFixture(t, clientWithLIDs(map[string]string{}))

	handler.myEventHandler(event)
	info := webhookInfo(t, capturedEditWebhook(t, capture))

	if info["Sender"] != lidJID(rc10ContactLID).String() || info["Chat"] != lidJID(rc10ContactLID).String() {
		t.Fatalf("unknown LID must be forwarded unchanged: sender=%v chat=%v", info["Sender"], info["Chat"])
	}
}

func TestRC10OwnMessageLIDOnlyGetsPhonesFromStore(t *testing.T) {
	event := rc10TextEvent(types.MessageSource{
		Chat: lidJID(rc10ContactLID), Sender: lidJID(rc10OwnerLID), IsFromMe: true,
	})
	handler, capture := editHandlerFixture(t, clientWithLIDs(map[string]string{
		rc10ContactLID: rc10ContactPhone,
		rc10OwnerLID:   rc10OwnerPhone,
	}))

	handler.myEventHandler(event)
	info := webhookInfo(t, capturedEditWebhook(t, capture))

	if info["Chat"] != pnJID(rc10ContactPhone).String() || info["RecipientAlt"] != lidJID(rc10ContactLID).String() {
		t.Fatalf("own message: Chat must be the contact phone and RecipientAlt its @lid: chat=%v alt=%v", info["Chat"], info["RecipientAlt"])
	}
	if info["Sender"] != pnJID(rc10OwnerPhone).String() || info["SenderAlt"] != lidJID(rc10OwnerLID).String() {
		t.Fatalf("own message: Sender must be the owner phone and SenderAlt its @lid: sender=%v alt=%v", info["Sender"], info["SenderAlt"])
	}
}

// connectedRepo records UpdateConnected; every other method panics (not used by these events).
type connectedRepo struct {
	instance_repository.InstanceRepository
	connected *bool
	reason    string
}

func (r *connectedRepo) UpdateConnected(_ string, status bool, reason string) error {
	r.connected, r.reason = &status, reason
	return nil
}

type rawWebhookCapture struct {
	WhatsmeowService
	data chan []byte
}

func (c *rawWebhookCapture) CallWebhook(_ *instance_model.Instance, _ string, payload []byte) {
	c.data <- append([]byte(nil), payload...)
}

func TestRC10ClientOutdatedSendsEventAndMarksDisconnected(t *testing.T) {
	handler, _ := editHandlerFixture(t, &whatsmeow.Client{})
	capture := &rawWebhookCapture{data: make(chan []byte, 1)}
	repo := &connectedRepo{}
	handler.service = capture
	handler.instanceRepository = repo
	handler.userInfoCache = cache.New(time.Minute, time.Minute)
	handler.Instance.Connected = true

	handler.myEventHandler(&events.ClientOutdated{})

	var post map[string]interface{}
	select {
	case raw := <-capture.data:
		if err := json.Unmarshal(raw, &post); err != nil {
			t.Fatal(err)
		}
	case <-time.After(3 * time.Second):
		t.Fatal("no webhook for ClientOutdated")
	}
	if post["event"] != "ClientOutdated" {
		t.Fatalf("unexpected event: %v", post["event"])
	}
	data, _ := post["data"].(map[string]interface{})
	if data["code"] != float64(405) || data["reason"] != "client outdated" || data["waVersion"] == "" {
		t.Fatalf("unexpected data: %v", data)
	}
	if repo.connected == nil || *repo.connected || handler.Instance.Connected {
		t.Fatal("instance must be marked disconnected")
	}
	if !strings.Contains(repo.reason, "405") {
		t.Fatalf("disconnect reason must mention 405: %q", repo.reason)
	}
}

func TestRC10UndecryptableMessageLogHasNoPhone(t *testing.T) {
	handler, _ := editHandlerFixture(t, &whatsmeow.Client{})
	handler.myEventHandler(&events.UndecryptableMessage{
		Info: types.MessageInfo{
			ID: "3EB0UNDECRYPTABLE", PushName: "Cliente Secreto",
			MessageSource: types.MessageSource{
				Chat: pnJID(rc10ContactPhone), Sender: pnJID(rc10ContactPhone),
				SenderAlt: lidJID(rc10ContactLID),
			},
		},
	})

	logged, err := os.ReadFile(filepath.Join(handler.config.LogDirectory, editTestInstanceID, "instance.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{rc10ContactPhone, rc10ContactLID, "Cliente Secreto"} {
		if strings.Contains(string(logged), secret) {
			t.Fatalf("log leaks %q:\n%s", secret, logged)
		}
	}
	if !strings.Contains(string(logged), "3EB0UNDECRYPTABLE") {
		t.Fatalf("log must keep the message id:\n%s", logged)
	}
}

type pairRepo struct {
	instance_repository.InstanceRepository
	instance *instance_model.Instance
}

func (r *pairRepo) GetInstanceByID(string) (*instance_model.Instance, error) { return r.instance, nil }
func (r *pairRepo) Update(*instance_model.Instance) error                    { return nil }

// Pairing used to dump the whole instance: phone, webhook URL, token and proxy credentials.
func TestRC10PairSuccessLogHasNoInstanceSecrets(t *testing.T) {
	jid := pnJID(rc10OwnerPhone)
	handler, _ := editHandlerFixture(t, &whatsmeow.Client{Store: &store.Device{ID: &jid}})
	capture := &rawWebhookCapture{data: make(chan []byte, 1)}
	handler.service = capture
	handler.userInfoCache = cache.New(time.Minute, time.Minute)
	handler.passkeyCeremony = ceremony.NewStore()
	handler.instanceRepository = &pairRepo{instance: &instance_model.Instance{
		Id: editTestInstanceID, Token: "INSTANCE-TOKEN", Proxy: "PROXY-PASSWORD",
		Webhook: "https://example.com/hook/WEBHOOK-SECRET",
	}}

	handler.myEventHandler(&events.PairSuccess{ID: jid})
	select {
	case <-capture.data:
	case <-time.After(3 * time.Second):
		t.Fatal("no PairSuccess webhook")
	}

	logged, err := os.ReadFile(filepath.Join(handler.config.LogDirectory, editTestInstanceID, "instance.log"))
	if err != nil {
		t.Fatal(err)
	}
	for _, secret := range []string{rc10OwnerPhone, "INSTANCE-TOKEN", "PROXY-PASSWORD", "WEBHOOK-SECRET"} {
		if strings.Contains(string(logged), secret) {
			t.Fatalf("pairing log leaks %q", secret)
		}
	}
}
