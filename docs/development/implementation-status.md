# Implementation status

## Implemented

- Conversation text messages, read/preferences state, trip-derived access, durable event replay and chat/personal sockets: [Conversation](../../module/conversation/README.md), [socket contract](../architecture/chatting.md).
- Persistent Asset upload/metadata confirmation, temporary GET URLs, Post/Comment claims, parent-derived reads and cleanup: [Asset](../../module/asset/README.md).
- Social Post CRUD, one-level comments/replies, likes, private bookmarks, follows and chronological feeds: [Social](../../module/social/README.md).
- Text-only single-choice Polls, deadlines, replace/withdraw, management, frozen results, chat cards and outbox invalidations: [Poll](../../module/poll/README.md).

## In Progress

No additional feature is classified as in progress solely from a historical proposal. Deployment acceptance remains an environment-specific activity; unit/integration coverage is not proof that a production bucket or worker is configured.

## Planned

Historical plans defer destination/mixed Poll options and planning hooks, Message attachments, media inspection/final-key promotion and optional notification inbox persistence. These are scope descriptions, not delivery-date commitments.

## Known Limitations

- `MessageService` creates text messages; Asset claim/read integration currently covers Post and Comment, not Message.
- Asset CONFIRMED verifies HEAD metadata, not decoded bytes, codecs or duration. A presigned PUT can overwrite its key until expiry. There is no final-key promotion operation in the current Asset flow.
- Viewing URLs last one hour; permission changes prevent new URLs but cannot revoke an already issued URL before expiry/object deletion.
- Social accepts up to six image/video assets, but combined 40 MB Post quotas from the historical specification are not enforced by the current claim adapter. Per-file policy remains enforced.
- Chat socket ownership, access gates and delivery deduplication are process-local. Multiple competing outbox claimers do not supply cross-server socket routing.
- Deadline reads may show an expired OPEN Poll pending the worker; voting is still rejected immediately by database time.

## Technical Debt

Legacy Asset rows without an object path or with unknown references need reconciliation. Claims are permanent; detached assets cannot be reused. Historical plans contain stale assumptions about `media_assets`, inspection states and completed phase totals. Do not interpret them as the current schema.

## Dependencies and Blockers

Apply registered migrations before using new endpoints. PostgreSQL owns durable state; Redis supports quotas/cache and tracking streams. Configure R2 credentials/policy/CORS for browser uploads. Compose does not currently forward the R2 variables to its app service; configure that environment through an explicit deployment override. Destination Polls require future Trip integration rather than changes to the text-only lifecycle.

## Evidence

[Message service](../../module/conversation/service/MessageService.go), [Asset service](../../module/asset/service/MediaAssetService.go), [Asset claim API](../../module/asset/access/ContentAssets.go), [Social adapter](../../module/social/internal/integration/AssetAdapter.go), [storage TTLs](../../module/objectStorage/Client.go), [Poll service](../../module/poll/service/PollService.go), [migration registry](../../module/share/configuration/version/Steps.go), [Compose](../../docker-compose.yml).
