# Asset

## Overview

Asset owns persistent media reservations, authenticated upload/metadata confirmation, authorization delegation and asynchronous storage cleanup. Social owns content attachment relations; ObjectStorage owns R2 operations. This is the canonical persistent Asset contract; bucket setup remains in [R2 media](../../docs/operations/r2-media.md).

## Terminology

`MediaAsset` maps to `media_asset` (singular). Asset ID identifies a database record; object path identifies storage bytes. CONFIRMED means metadata checked, not decoded/inspected or immutable. `claimed_at` records a permanent, server-established claim.

## Design

`AssetMediaService` consumes repository/storage interfaces and `AttachmentReadAuthorizer`. `access/ContentAssets` exposes transaction-bound claim/read/retire capabilities. Social's adapter translates these into its consumer contracts. No R2 calls occur in parent mutation transactions.

## Data Model

```mermaid
erDiagram
    MEDIA_ASSET ||--o| POST_ASSETS : referenced_by
    MEDIA_ASSET ||--o| COMMENT_ASSETS : referenced_by
    POSTS ||--o{ POST_ASSETS : orders
    POST_COMMENTS ||--o{ COMMENT_ASSETS : orders
```

The relation FKs/unique asset IDs live in Social models. `MediaAsset.UploaderId` is a nullable UUID without a declared GORM User FK; do not infer a user cascade. `ReferenceId` and `OrderInStorage` are legacy fields. New upload input does not establish those references. Cross-kind exclusive ownership is enforced by the permanent claim under row locks, not a cross-table SQL uniqueness constraint. Object path/claim/cleanup metadata are excluded from public DTOs; the legacy URL column is retained but unused by new writes.

## Workflows

```mermaid
sequenceDiagram
    participant Browser
    participant Asset
    participant DB as PostgreSQL
    participant R2
    participant Social
    Browser->>Asset: Reserve MIME, bytes and filename
    Asset->>DB: Persist PENDING and object path
    Asset-->>Browser: Signed PUT and AssetId
    Browser->>R2: PUT raw file with signed headers
    Browser->>Asset: Confirm Asset ID
    Asset->>R2: HEAD metadata
    Asset->>DB: Conditional CONFIRMED
    Browser->>Social: Publish with ordered assetIds
    Social->>DB: Lock parent and claim assets atomically
```

Signing is local and occurs before insert, but the URL is returned only after persistence succeeds. Paths are server-generated from support prefix, UUID and MIME extension. Filename is retained as metadata. `uploaderId`, `referenceId`, and `orderInStorage` request fields are ignored for authority/linkage. Upload response currently spells its ID `AssetId`.

## Algorithms and Business Rules

Confirm checks uploader ownership, object path, actual HEAD size/MIME and storage policy. A repeated confirmed request is safe; missing upload or incompatible metadata/state conflicts. A claim requires uploader ownership, CONFIRMED, no prior claim/legacy reference, and a path. UUID-sorted row locks serialize competing claims. Social additionally permits images/videos and at most six attachments per content item.

Unbound GET requires ownership. Claimed GET delegates to Social: a live visible Post or a live authored Comment under a visible Post is required. The uploader has no bypass. DELETING/DELETED rows are not signed. Direct DELETE rejects claimed/legacy-referenced assets; remove them through their parent.

## API Reference

| Method | Path | Access | Operation |
|---|---|---|---|
| POST | `/v1/assets/upload` | Authenticated uploader | Reserve and sign PUT |
| POST | `/v1/assets/:assetsId/confirm` | Uploader | Validate HEAD and confirm |
| GET | `/v1/assets/:assetsId` | Uploader if unbound; parent reader if claimed | Metadata and optional GET URL |
| DELETE | `/v1/assets/:assetsId` | Uploader, unclaimed | Retryable deletion |

Foreign/missing IDs return 404. Pending GET returns no URL. State/legacy-path/attachment conflicts return 409. Direct deletion returns 204 for completion or its tombstone. See [OpenAPI](../../docs/swagger.json) for DTO/error schemas.

## Integration

Social stores ordered `post_assets` and `comment_assets`; it does not duplicate object keys. Post deletion retires its own assets and those of all comments/replies. Comment root deletion preserves other authors' live replies. Message integration is not yet wired. [ObjectStorage](../objectStorage/README.md) supplies policy/signing/HEAD/delete; [runtime operations](../../docs/operations/runtime.md) owns worker procedures.

## Consistency and Reliability

Parent detach records DELETING and `cleanup_after` in the same DB transaction. The worker performs exact-path deletion afterward and records DELETED. Direct Asset DELETE commits intent, performs deletion synchronously, then completes; failures retain retry state. Its cleanup marker also permits a later final sweep. Unclaimed pending/confirmed records older than 24 hours are queued under the same locks as claim. Legacy reference/pathless rows require reconciliation.

The worker waits past PUT expiry plus one hour before final cleanup, retries storage failures after five minutes and never reuses keys. Concurrent deletion is idempotent at the object boundary, not an exactly-once external transaction. Keep an R2 lifecycle backstop for unusually long in-flight uploads.

## Configuration

Per-file defaults: image 5,000,000 bytes, video 25,000,000, audio 5,000,000. `MEDIA_MAX_IMAGE_BYTES`, `MEDIA_MAX_VIDEO_BYTES`, `MEDIA_MAX_AUDIO_BYTES` override policy. PUT TTL is 15 minutes and GET TTL one hour, currently constants. Shared R2 configuration is documented in [R2 setup](../../docs/operations/r2-media.md).

## Limitations

No byte/codec/duration inspection, final-key promotion, aggregate upload quotas or immediate revocation of issued URLs. A valid PUT may replace bytes until expiry. CONFIRMED is not safe to describe as an inspected/immutable READY state. Historical plans using `media_assets`, PROCESSING/READY or outbox cleanup do not describe this implementation.

## References

[Model](model/Asset.go), [service](service/MediaAssetService.go), [claims](access/ContentAssets.go), [cleanup queries](repository/CleanupAssets.go), [worker](worker/CleanupWorker.go), [Social authorizer](../social/AssetAccess.go), [repository tests](repository/AssetPostgres_test.go).
