# Implementation status

## Implemented

- Conversation text/media messages, conversation-reserved uploads, parent-authorized attachments, read/preferences state, durable event replay and chat/personal sockets: [Conversation](../../module/conversation/README.md), [socket contract](../architecture/chatting.md).
- Persistent Asset reservations, asynchronous byte/codec/duration inspection, unique final-key promotion, upload quotas, five-minute GET URLs, Post/Comment/Message claims and durable cleanup: [Asset](../../module/asset/README.md).
- Social Post CRUD, one-level comments/replies, likes, private bookmarks, follows and chronological feeds: [Social](../../module/social/README.md).
- Post/Feed/Bookmark responses and Comment/Reply responses include ordered media; Post/Comment creation and edits accept READY owned `assetIds`, with atomic claims, ordering and retirement. The former media-integration placeholder that rejected nonempty `assetIds` with 503 has been removed. See [Social media contracts](../../module/social/README.md) and [Asset claims](../../module/asset/access/ContentAssets.go).
- Text-only single-choice Polls, deadlines, replace/withdraw, management, frozen results, chat cards and outbox invalidations: [Poll](../../module/poll/README.md).

## In Progress

No additional feature is classified as in progress solely from a historical proposal. Deployment acceptance remains an environment-specific activity; unit/integration coverage is not proof that a production bucket or worker is configured.

## Planned

- Destination/location Polls and mixed text/destination options remain deferred; the implemented increment is text-only Polls with deadlines.
- Poll links to draft pins and planning mutation hooks (candidate edits/removal and Trip activation) remain deferred with destination Polls.
- Notification inbox persistence remains optional Phase 5; existing chat summaries/personal sockets do not imply a persistent inbox.
- Media transcoding remains future work.

These are agreed deferred scopes, not delivery-date commitments. Historical plan A (`docs/prompt/social-chat-plan.md`) must be read with the implemented media status above: its old Post/Comment `assetIds` 503 restriction no longer applies. The local historical plan has been aligned; this tracked status document and module contracts remain canonical.

## Known Limitations

- Message attachment IDs are immutable after send; caption edits use the Message endpoint. No media transcoding or malware scanning.
- Asset confirmation queues PROCESSING. Only READY final copies can be claimed/signed; audio/video needs ffprobe. Missing inspection infrastructure remains retryable and does not publish uninspected bytes.
- Asset viewing URLs last five minutes; avatar/Trip URLs retain one hour. Permission changes prevent new URLs but cannot revoke an issued URL before expiry/object deletion.
- Migration V18 requeues legacy CONFIRMED assets; existing media temporarily disappears until inspection succeeds. Pathless legacy rows require reconciliation.
- Chat socket ownership, access gates and delivery deduplication are process-local. Multiple competing outbox claimers do not supply cross-server socket routing.
- Deadline reads may show an expired OPEN Poll pending the worker; voting is still rejected immediately by database time.

## Technical Debt

Legacy Asset rows without an object path or with unknown references need reconciliation. Claims are permanent; detached assets cannot be reused. Historical plans contain stale assumptions about `media_assets`, inspection states and completed phase totals. Do not interpret them as the current schema.

## Dependencies and Blockers

Apply registered migrations before using new endpoints. PostgreSQL owns durable state and Asset reservation quotas; Redis supports other quotas/cache and tracking streams. Configure R2 credentials/policy/CORS and ffprobe for audio/video (included in the Docker runtime). Compose does not currently forward R2 variables to its app service; configure that environment through an explicit deployment override. Destination Polls require future Trip integration.

## Evidence

[Message service](../../module/conversation/service/MessageService.go), [Asset service](../../module/asset/service/MediaAssetService.go), [Asset claim API](../../module/asset/access/ContentAssets.go), [Social adapter](../../module/social/internal/integration/AssetAdapter.go), [storage TTLs](../../module/objectStorage/Client.go), [Poll service](../../module/poll/service/PollService.go), [migration registry](../../module/share/configuration/version/Steps.go), [Compose](../../docker-compose.yml).
