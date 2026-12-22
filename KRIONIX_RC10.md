# Krionix 0.7.3-community.1-calls-rc10.1 (0.7.3 + calls)

**Do not use the image `0.7.3-community.1-calls-rc10`**: when a number is paired it still logs the whole instance (phone,
webhook URL, token, proxy). `rc10.1` is the same code with that fixed.

Image (Docker Hub, linux/amd64), git tag `0.7.3-community.1-calls-rc10.1` → `cb4de53`:

```
docker.io/c4rlosmor4n/evolution-go-krionix:0.7.3-community.1-calls-rc10.1@sha256:601e14ed0414da3d0d100db23baacfd79597eeea8392340bb01cca5be1a5e1a9
```

Base: tag `0.7.2-community.1-calls-rc9` (`0068db9`). Branch `krionix/calls-0.7.3-rc10`.

## What it includes

1. **Official 0.7.3** (merge `42f56a5`): whatsmeow `54038813c47f`, Go 1.26.10 and the 0.7.3 fixes. Kept:
   - the calls engine (`third_party/meowcaller`, `pkg/call*`) and all community/Krionix patches;
   - **our auth container** (the dedicated, capped pool from rc9 that already runs in production) instead of the 0.7.3 one;
   - Dockerfile `golang:1.26.10-alpine` with `opus-dev`/`pkgconf` for calls.
2. **Phone from `@lid`.** Before the `Message` webhook:
   - Inbound, with only `@lid` (no `sender_pn`): the phone is looked up with `Store.LIDs.GetPNForLID`. When it is known, the
     existing swap runs: `Sender` and `Chat` = phone, `SenderAlt` = `@lid`.
   - Own messages (sent from the phone) with only `@lid`: `Sender` = owner's phone and `SenderAlt` = their `@lid`.
     `Chat` = contact's phone and `RecipientAlt` = their `@lid`.
   - If the phone is not known, the event goes out exactly as before.
   - The lookup is a single query to the auth DB, with a 2 s timeout.
3. **`ClientOutdated` (405).** whatsmeow does not emit `Disconnected` or reconnect on a 405, so the instance stayed "connected".
   Now a new `ClientOutdated` event is sent (subscription `CONNECTION`), and the instance is marked `Connected=false`
   with `DisconnectReason = "client outdated (405)"`. It does not reconnect automatically: it would fail again until the image is updated.
4. **Logs without phone numbers or webhook URLs:**
   - The webhook producer only logs `scheme://host`, both in the message and in the `net/http` error (which used to include
     the path and query with tokens).
   - An undecryptable message no longer dumps the whole event (phone, LID, name). It logs ID, masked chat/sender and the type.
   - Pairing no longer dumps the instance (phone, webhook URL, token, proxy credentials).
   - `MaskID` is applied in: group ids (old ones contain the creator's phone), the send `Recipient validated` / carousel lines, `DestinationJID` parse errors,
     `ParseJID` without user, and the poll debug lines.
5. **No changes to routes, fields or existing events.** The 0.7.3 changes the blocklist response (`JIDs` → `Items`); here
   **`JIDs` is kept** (phone, or LID if the phone is unknown), and `Items` and `AddressingMode` are added. `POST /user/lid`
   is not touched.

## New event: `ClientOutdated`

```json
{
  "event": "ClientOutdated",
  "data": { "code": 405, "reason": "client outdated", "waVersion": "2.3000.1052556849" },
  "instanceId": "00000000-0000-0000-0000-000000000000",
  "instanceName": "mi-instancia",
  "instanceToken": "<token de la instancia>"
}
```

Queue/routing key: `<instanceId>.clientoutdated`. In RabbitMQ's `AMQP_GLOBAL_EVENTS` mode it is created inside `CONNECTION`.

`Message` with a phone resolved from `@lid` (fictitious data, only `Info` changes compared with before):
```json
{ "Info": { "Chat": "593991112233@s.whatsapp.net", "Sender": "593991112233@s.whatsapp.net",
            "SenderAlt": "123456789012345@lid", "IsFromMe": false, "IsGroup": false, "ID": "3EB0...", "PushName": "Cliente" } }
```

## Tests

`go test ./...` → all `ok`. The new tests are in `pkg/whatsmeow/service/krionix_rc10_test.go`,
`pkg/events/webhook/webhook_redaction_test.go` and `pkg/user/service/blocklist_response_test.go`.

Run against rc9 (in a separate worktree):
- 6 of the 8 new tests fail on behaviour.
- The test for an unknown LID passes on both versions: it guards that nothing changes.
- The blocklist test does not compile on rc9 (the function does not exist).

## Not verified

- **Real calls** (answer, two-way audio, hang up) with the new whatsmeow: the engine uses internals in 11 places.
- Logs written by the whatsmeow library itself (`WA_DEBUG`), and media URLs, which are still logged (signed S3 links included).
- The real `ClientOutdated` (no way to force a 405), and resolution with a real auth DB.
- `pkg/core/c0.go` (the license core, obfuscated) comes as-is from 0.7.3. The license gate already existed in rc9.

## Rolling back

Point the compose at the previous image again:
```
docker.io/c4rlosmor4n/evolution-go-krionix:0.7.2-community.1-calls-rc9@sha256:c77ffe4f1aea171c32450afc0aa720e7becd5fc1b486afaccb1b53c1e261bf45
```
0.7.3 adds two columns to the whatsmeow store (schema v16), compatible with the previous version, so the rollback needs no
migration. Do not restore the sessions DB unless it is damaged.
