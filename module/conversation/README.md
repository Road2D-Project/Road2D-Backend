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
```

Unique `(conversation_id, seq)` orders messages; unique `(conversation_id, sender_id, client_message_id)` guards creation identity. The composite reply FK prevents cross-conversation replies. Nullable sender FKs use SET NULL. Tombstones retain sequence/reply identity and clear text. Conversation/Trip removal cascades durable dependent rows; independent removal events survive outside that FK.

## Workflows

Create text, assign the next sequence, persist the request hash and append `chat.messageCreated` in one transaction. Reusing the same key/payload returns the original Message; different payload conflicts. Edit/delete enforce author/moderator rules and revision/lifecycle checks. Poll publication uses the owning facade in the same transaction but does not create an ordinary text body.

## Algorithms and Business Rules

Current `MessageService` sends text only (trimmed, nonempty, up to 4,000 Unicode characters). Only ordinary text messages are editable/deletable by those endpoints; Poll cancellation retains its chat card. Read cursors advance monotonically through displayed sequences. SQL unread counts exclude own/system/deleted messages; sequence subtraction is not the unread algorithm. Summary version is the event watermark. Preview is returned only when no unread messages remain.

## API Reference

All routes require Bearer authentication and current active Trip membership.

| Method | Path | Access | Operation |
|---|---|---|---|
| GET | `/v1/conversations` | Current user's accessible Trips | List summaries |
| GET | `/v1/conversations/:conversationId` | Active member | Detail/summary |
| GET | `/v1/conversations/:conversationId/messages` | Active member | Before/after sequence history |
| POST | `/v1/conversations/:conversationId/messages` | Active member | Retry-safe text send |
| PATCH | `/v1/conversations/:conversationId/messages/:messageId` | Sender | Revision-checked text edit |
| DELETE | `/v1/conversations/:conversationId/messages/:messageId` | Sender or member manager | Text tombstone |
| PUT | `/v1/conversations/:conversationId/read` | Active member, own state | Advance read marker |
| PATCH | `/v1/conversations/:conversationId/preferences` | Active member, own state | Update mute |
| GET | `/v1/conversations/:conversationId/events` | Active member | Replay visible events |

History defaults to 30 messages, maximum 100; before/after filters are mutually exclusive. Replay older than retained bounds returns 410 with resync information. See generated [OpenAPI](../../docs/swagger.json) for DTOs.

## Integration

Trip owns membership and Conversation creation/deletion integration. Poll's adapter calls `access/PollContext.go`; Conversation's card adapter maps batched Poll responses to its own card DTO. Socket protocol remains in [Chatting](../../docs/architecture/chatting.md); event acquisition and retention remain in [Outbox](../../docs/architecture/outbox.md).

## Consistency and Reliability

Database-only mutations retry serialization/deadlock failures at most three times. Reads use repeatable-read snapshots where implemented. Poll card projection is a separate authorized read after Message history; it is not one snapshot with the history query. Events contain IDs/revisions, not message or Poll bodies. At-least-once handoff is distinct from client delivery; reconnect uses HTTP state/replay and event deduplication.

## Configuration

No separate chat database or roster cache is authoritative. Use the shared PostgreSQL configuration and [runtime operations](../../docs/operations/runtime.md).

## Limitations

Message media claims, attachment URL authorization and media removal are not implemented by `MessageService`. Poll cards are readable, but their lifecycle changes use Poll endpoints. Replay is bounded; a live socket is not proof that content was read.

## References

[Routes](controller/ChatController.go), [message rules](service/MessageService.go), [summary SQL](repository/ConversationSummary.go), [mutations](repository/MutationRepository.go), [replay](repository/EventReplay.go), [Poll cards](integration/PollCardAdapter.go), [migration constraints](../share/configuration/version/V12_AddChatFoundation.go).
