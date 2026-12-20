# Conversation

## Overview

Conversation owns persisted Trip chat, message ordering, read/preferences state and authorized event replay. Chatting owns sockets; Poll owns ballots. Each Conversation has exactly one Trip FK and Trip has at most one Conversation through its unique key. Migration backfills missing Conversations for existing Trips.

## Terminology

Message sequence orders durable messages. Event sequence orders durable invalidations and summary versions. A room is temporary and does not replace the Conversation record.

## Design

Controllers bind bounded JSON and authenticated identities. Services consume transaction capabilities. `MutationRepository` locks Trip, active membership and Conversation before mutation; `AppendEvent` persists watermarks and the outbox row. Reads derive access from current active Trip membership, not Trip visibility or cached roles. `PollCardReader` is a consumer-owned projection injected by the composition root.

## Data Model

```mermaid
erDiagram
    TRIPS ||--o| CONVERSATIONS : scopes
    CONVERSATIONS ||--o{ MESSAGES : orders
    CONVERSATIONS ||--o{ CONVERSATION_USER_STATES : stores
    USERS ||--o{ CONVERSATION_USER_STATES : owns
    USERS o|--o{ MESSAGES : sends
    MESSAGES o|--o{ MESSAGES : replies
    MESSAGES ||--o| POLLS : embeds
    MESSAGES ||--o{ MESSAGE_ATTACHMENTS : orders
    MEDIA_ASSET ||--o| MESSAGE_ATTACHMENTS : referenced_by
```

Unique `(conversation_id, seq)` orders messages; unique `(conversation_id, sender_id, client_message_id)` guards creation identity. The composite reply FK prevents cross-conversation replies. Nullable sender FKs use SET NULL. Tombstones retain sequence/reply identity and clear text. Conversation/Trip removal cascades durable dependent rows; independent removal events survive outside that FK.

Conversation has a nullable custom `name` and `avt_url`. Until a custom name is set, responses use the current Trip name. Renaming chat does not rename Trip. `avt_url` is a supplied HTTP(S) URL, returned as null when unset; use a durable URL rather than an expiring asset download URL.

## Workflows

Assign the next sequence, persist the Message/request hash, claim READY assets and append `chat.messageCreated` in one transaction. Reusing the same key/payload returns the original Message; different payload conflicts. Media sends have `kind: "media"`; attachment-only sends are valid and text-only retry identity is preserved. Responses/history return ordered `assets`, or `[]` for empty/deleted media. Edit/delete enforce author/moderator rules and revision/lifecycle checks. Poll publication uses its owning facade in the same transaction.

After upload, confirm and polling READY, send to `/v1/conversations/:conversationId/messages`:

```json
{
  "clientMessageId": "2b2c6e90-1f38-4e9e-bf10-656136026905",
  "text": "Optional caption",
  "assetIds": ["ce080930-299a-4e7f-9e4f-8870045f8b89"]
}
```

## Algorithms and Business Rules

`MessageService` accepts text (up to 4,000 Unicode characters), ordered `assetIds`, or both. Media permits at most six READY owned images/videos/audio and 100,000,000 combined bytes. Upload with `access_support: "message"` and this `conversationId`; wait for READY before sending. Assets reserved for other Conversations or general Post/Comment uploads cannot be claimed. Claims and Message attachment relations commit in the same transaction. Retries preserve legacy text-only hashes and compare ordered media IDs for media messages.

PATCH edits a text body or media caption with revision checks; attachment replacement is not part of that endpoint. Sender/moderator deletion tombstones the Message and retires its attachments. Trip/Conversation cascade deletion also retires assets through the registered DB trigger. Poll cancellation retains its card and uses Poll endpoints. Read cursors advance monotonically through displayed sequences. SQL unread counts exclude own/system/deleted messages; sequence subtraction is not the unread algorithm. Summary version is the event watermark. Preview is returned only when no unread messages remain.

## API Reference

All routes require Bearer authentication and current active Trip membership.

| Method | Path | Access | Operation |
|---|---|---|---|
| GET | `/v1/conversations` | Current user's accessible Trips | List summaries |
| GET | `/v1/conversations/:conversationId` | Active member | Detail/summary |
| PATCH | `/v1/conversations/:conversationId` | Active member | Change shared chat name/avatar |
| GET | `/v1/conversations/:conversationId/media` | Active member | Shared images/videos, filter by type/sender |
| GET | `/v1/conversations/:conversationId/links` | Active member | Shared web links from live messages and media captions |
| GET | `/v1/conversations/:conversationId/messages` | Active member | Before/after sequence history |
| POST | `/v1/conversations/:conversationId/messages` | Active member | Retry-safe text/media send |
| PATCH | `/v1/conversations/:conversationId/messages/:messageId` | Sender | Revision-checked text edit |
| DELETE | `/v1/conversations/:conversationId/messages/:messageId` | Sender or member manager | Message tombstone and attachment retirement |
| PUT | `/v1/conversations/:conversationId/read` | Active member, own state | Advance read marker |
| PATCH | `/v1/conversations/:conversationId/preferences` | Active member, own state | Update mute |
| GET | `/v1/conversations/:conversationId/events` | Active member | Replay visible events |

History defaults to 30 messages, maximum 100; before/after filters are mutually exclusive. Replay older than retained bounds returns 410 with resync information. See generated [OpenAPI](../../docs/swagger.json) for DTOs.

PATCH the Conversation with `{"name":"Chuyến đi tuyệt vời","avt_url":"https://example.com/chat.png"}`. Both fields are optional, but at least one must be supplied. Name is trimmed and must contain 1–255 Unicode characters. `avt_url` accepts at most 2,048 bytes; null or an empty string removes it. Omitted fields stay unchanged. Every active member can update shared information. Changed values append a public `chat.conversationInfoUpdated` invalidation in the same transaction; clients refetch detail/list. An unchanged patch emits no event.

`GET /v1/conversations/:conversationId/media?type=video&senderId=<uuid>&limit=30` returns `{media, hasMore, nextCursor}`. Omit `type` for both images and videos; supported values are `image` and `video`. Each item contains `assetId`, fresh signed `url`, file metadata, `position`, `messageId`, `messageSeq`, `senderId`, `senderUsername` and `createdTime`. Sender fields are null if the sender account was deleted. Results order by newest Message sequence, then attachment position; pages can split a multi-file Message without skipping files. Pass `nextCursor` as `cursor` with the same filters. Default limit is 30, maximum 100. Deleted Messages, audio and non-READY assets are excluded; inaccessible Conversations return 404 even when the result would be empty.

`GET /v1/conversations/:conversationId/links?limit=30` returns
`{links, hasMore, nextCursor}`. Each item groups the URLs from one live text
message or media caption: `messageId`, `messageSeq`, `text`, `urls`, `senderId`,
`senderUsername`, `createdTime`, and optional `editedAt`. Recognized links start
with `http://`, `https://`, or `www.` (case-insensitive); `www.` links receive an
`https://` prefix. Repeated URLs within one message are returned once, in text
order. Surrounding punctuation is removed and balanced brackets are preserved.
Bare domains, email addresses, and other URI schemes are not extracted.

Messages sort newest first by sequence. Filtering happens before pagination;
default limit is 30, maximum 100. Pass `nextCursor` as `cursor` with the same
viewer and Conversation. Deleted/system Messages are excluded, while edits
immediately add, remove, or update shared links. Sender fields are null after
sender deletion. Current active membership is required, including for empty
results. The response contains no media attachments and does not use R2 signing
or fetch external pages for link previews. Existing messages work immediately;
there is no new table, migration, or link backfill.

## Integration

Trip owns membership and Conversation creation/deletion integration. Poll's adapter calls `access/PollContext.go`; Conversation's card adapter maps batched Poll responses to its own card DTO. Socket protocol remains in [Chatting](../../docs/architecture/chatting.md); event acquisition and retention remain in [Outbox](../../docs/architecture/outbox.md).

`service/MessageAssets` defines the consumer contract; `integration/AssetMediaAdapter` delegates to Asset's transaction-bound API and storage signer. History/detail responses batch `assets` with asset ID, metadata, position and fresh five-minute URLs. Asset GET delegates to `access/AssetAuthorizer`: even the uploader must retain active Trip membership and the Message must be live. Message upload reservations remain separate from public Social audience. [Asset](../asset/README.md) owns processing, expiry and deletion retries.

## Consistency and Reliability

Database-only mutations retry serialization/deadlock failures at most three times. Reads use repeatable-read snapshots where implemented. Poll card projection is a separate authorized read after Message history; it is not one snapshot with the history query. Events contain IDs/revisions, not message or Poll bodies. At-least-once handoff is distinct from client delivery; reconnect uses HTTP state/replay and event deduplication.

## Configuration

No separate chat database or roster cache is authoritative. Use the shared PostgreSQL configuration and [runtime operations](../../docs/operations/runtime.md).

Run `go run . migrate` before deployment to add the nullable Conversation name/avatar columns. Existing Conversations retain Trip-name fallback and a null avatar; repeated migrations preserve custom values.

## Limitations

Attachment IDs are immutable after send; PATCH changes captions only. No transcoding or guaranteed revocation of issued viewing URLs. Poll cards are readable, but lifecycle changes use Poll endpoints. Replay is bounded; a live socket is not proof that content was read.

## References

[Routes](controller/ChatController.go), [message rules](service/MessageService.go), [summary SQL](repository/ConversationSummary.go), [mutations](repository/MutationRepository.go), [replay](repository/EventReplay.go), [Poll cards](integration/PollCardAdapter.go), [migration constraints](../share/configuration/version/V12_AddChatFoundation.go).
