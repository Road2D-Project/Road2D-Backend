# Text polls in trip conversations

This increment implements the text-only subset of Phase 3 in
`docs/prompt/social-chat-plan.md`. Destination/mixed options, location attachments,
draft-pin validation and route/planning hooks are deferred. Polls never change a Trip.

Run `go run . migrate` before starting the updated API. Models create `polls`,
`poll_options` and `poll_votes`; V16 adds cross-poll vote protection, matching
Trip/Conversation/Message constraints, lifecycle checks and query indexes. Migration
is idempotent and does not publish application polls.

## Rules

- Any current active Trip member can publish a poll in that Trip's Conversation.
  Public Trip visibility, friendships and Social follows grant no Poll access.
- Require `clientMessageId`, a nonempty question (at most 500 Unicode characters),
  a future RFC3339 `endsAt`, and 2–10 `{kind:"text", label:"..."}` options.
  Labels are trimmed, limited to 200 characters, and deduplicated using Unicode
  normalization, case folding and collapsed whitespace. Options/deadline/question
  cannot be edited after publication; cancel and create another poll instead.
- Each member has one ballot. PUT replaces it; repeated identical PUT and absent
  DELETE are no-ops while open. The option must belong to this Poll. A current
  member can read counts and their own choice; voter lists and anonymous mode
  are not exposed.
- Open counts include only active members. Stored ballots from departed members
  are excluded; rejoining before close restores their eligibility. At close,
  counts, eligible-voter count, turnout and option results are frozen in JSONB.
  Later membership changes or physical voter deletion cannot rewrite that result.
- Creator, leader or admin can close/cancel. Close is idempotent; cancel is
  idempotent and retains its first reason. Closing a cancelled Poll or cancelling
  a closed Poll returns 409. There is no reopening, quorum or automatic majority.
  Zero votes produce no winner; equal positive top counts produce a tie.
- PostgreSQL `clock_timestamp()` after acquiring locks determines deadline
  eligibility. Votes/withdrawals/cancellation at or after `endsAt` return 409,
  even if the worker is delayed. Manual close after the deadline uses reason
  `deadline`. Text polls remain usable after Trip activation as chat does.

## API

All routes use `/v1`, Bearer authentication, `share.ErrorResponse` and
`Cache-Control: private, no-store`. Writes use the existing per-user limiter.

- POST `/conversations/:conversationId/polls`: publish Poll/options/chat message/
  outbox event atomically. Returns 201; same normalized retry returns 200 with
  `replayed:true`. The key shares the existing Message retry namespace; changing
  payload or colliding with an ordinary Message returns 409.
- GET `/conversations/:conversationId/polls?status=open&limit=20&beforeId=...`:
  newest first; optional status, limit 1–50 and UUID boundary. Returns `items`,
  `hasMore` and `nextBeforeId`. A boundary must belong to this Conversation.
- GET `/polls/:pollId`: ordered options/counts, `viewerOptionId`, permissions,
  deadline, revision and frozen `result` when closed.
- PUT `/polls/:pollId/vote` with `{"optionId":"<uuid>"}`: cast/replace.
- DELETE `/polls/:pollId/vote`: withdraw while open; returns updated Poll.
- POST `/polls/:pollId/close`: close and return the frozen result.
- POST `/polls/:pollId/cancel` with optional `{"reason":"..."}` (max 500 chars).

Example creation (choose a timestamp still in the future):

```json
{
  "clientMessageId": "7bf62e32-197d-4dd4-a9fa-a73f738435e1",
  "question": "Mấy giờ mình xuất phát?",
  "endsAt": "2030-01-01T18:00:00+07:00",
  "options": [
    { "kind": "text", "label": "07:00" },
    { "kind": "text", "label": "08:00" }
  ]
}
```

Malformed input returns 400, inaccessible Poll/Conversation 404, unauthorized
management 403, terminal/deadline/idempotency conflict 409, oversized JSON 413,
and temporary infrastructure errors 503. Foreign option IDs return 400 and are
also blocked by the composite database FK.

## Conversation integration and automatic closure

`service/PollTransaction.go` defines Poll's consumer capabilities. Its
`integration/ConversationAdapter` consumes `conversation/access/PollContext`;
services know neither GORM nor Trip repositories. The shared Conversation lock
capability takes Trip → current membership → Conversation, followed by Poll and
ballot operations. DB-only transaction callbacks retry deadlocks/serialization
failures up to three times. Membership changes use the same Trip serialization.

A published Poll adds a `kind=poll` Message to chat ordering/unread state.
Conversation's `PollCardReader` is its own consumer interface; an adapter batches
authorized Poll projections into `MessageResponse.poll` (question, options/counts,
deadline, status, viewer choice and revision). Poll messages have no ordinary text
body. Existing text Message edit/delete endpoints reject Poll messages; cancel
retains the card as history.

Creation emits `chat.messageCreated` including `pollId`. Changes emit
`poll.updated`, `poll.closed` or `poll.cancelled`. These are durable conversation
outbox/replay events containing IDs/revisions only. The existing chat/personal
delivery handles them; clients refresh via HTTP, without new socket types or
database reads inside room callbacks.

The API process runs the deadline worker immediately and every five seconds,
independently of sockets or the chat/tracking outbox flag. Multiple workers may
see the same due row; locked/idempotent closure publishes a single final event.
Failed work remains `open` and is retried. A delayed read may show `status:open`,
`isExpired:true`, `canVote:false` until closure. Eligibility is frozen against the
active roster when the closing transaction acquires its lock.

## Verification and local client

`go test ./module/poll/... ./module/conversation/... ./module/chatting/...`
runs stub/HTTP validation checks. Set `ROAD2D_TEST_POSTGRES_DSN` to run isolated
PostgreSQL integration tests for migration reruns/FKs, atomic publication,
idempotency, replace/withdraw, membership eligibility, frozen results, chat cards,
replay, deadlines and concurrent vote/close. Tests never connect to the application
database automatically.

The local `docs/prompt/r2-upload.html` playground also includes a Poll panel:
load Conversations, choose a Trip's Conversation, create a text Poll with a local
deadline, vote/change/withdraw, and close/cancel/read results. Run
`node docs/prompt/social-test-server.mjs`; no additional browser dependencies.
