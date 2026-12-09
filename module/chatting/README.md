# Chatting

## Overview

Chatting coordinates live chat/personal connections. Conversation owns durable messages and current Trip membership; Realtime owns generic room execution. The canonical wire/admission/lifecycle contract remains [Chatting sockets](../../docs/architecture/chatting.md), avoiding a second copy here.

## Terminology

A Conversation is a PostgreSQL record. A conversation room is its temporary process-local socket runtime. A personal room carries the current user's summaries across conversations.

## Design

`ChattingHubs` separates conversation and personal hubs. `AccessLifecycle` coordinates admission, post-commit eviction and delivery through the process gate. `Delivery` resolves current recipients and summaries before enqueueing bounded frames. Room callbacks and factories do not query PostgreSQL.

## Workflows

```mermaid
sequenceDiagram
    participant Client
    participant REST as Conversation or Poll API
    participant DB as PostgreSQL
    participant Relay as Outbox dispatcher
    participant Rooms as Chatting hubs
    Client->>REST: Authenticated mutation
    REST->>DB: Domain change and event in one transaction
    Relay->>DB: Claim committed event
    Relay->>Rooms: Queue authorized invalidation
    Rooms-->>Client: Event when connected
    Client->>REST: Refresh authorized state
```

## API Reference

| Method | Path | Access | Operation |
|---|---|---|---|
| GET / Upgrade | `/v1/realtime/conversations/:conversationId` | Current active Trip member and allowed origin | Active conversation socket |
| GET / Upgrade | `/v1/realtime/me` | Authenticated user and allowed origin | Personal summary socket |

See the canonical socket document for commands, event schemas, limits and reconnect procedure.

## Integration

Poll publication uses `chat.messageCreated`; vote/lifecycle changes use `poll.updated`, `poll.closed`, `poll.cancelled`. Delivery handles these alongside Message/read/preferences events. Payloads invalidate HTTP state, not embed Poll questions or ballots. [Outbox](../../docs/architecture/outbox.md) owns leasing/retention, not this module.

## Consistency and Reliability

Queued frames are not proof of client receipt. Offline rooms are skipped; REST/replay repairs missed events. Process-local deduplication is bounded and disappears on restart. Horizontal socket ownership needs additional routing/revocation coordination.

## Configuration

`CHAT_ALLOWED_ORIGINS` controls upgrade admission; `CHAT_ROOM_IDLE_TIMEOUT_SECONDS` defaults to 60. See [runtime operations](../../docs/operations/runtime.md).

## References

[Hubs](ChattingHubs.go), [delivery](Delivery.go), [access lifecycle](AccessLifecycle.go), [upgrade routes](controller/ChattingController.go), [Realtime](../../docs/architecture/realtime.md).
