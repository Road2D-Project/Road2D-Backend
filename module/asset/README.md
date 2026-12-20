# Asset

## Overview

Asset owns upload reservations, byte inspection, promotion to a server-only key, delegated authorization and retryable cleanup. Social and Conversation own attachment relations and parent permissions. ObjectStorage owns R2 operations. Bucket setup remains in [R2 media](../../docs/operations/r2-media.md).

## Terminology

`MediaAsset` maps to `media_asset` (singular). Asset ID identifies a database record; filename is display metadata; object path identifies storage bytes. `claimed_at` records a permanent claim: detached assets cannot be reused.

- `PENDING`: reserved; client can upload to staging through a 15-minute PUT URL.
- `PROCESSING`: confirmed metadata; queued or leased for byte inspection.
- `READY`: inspected final copy; eligible for claims and viewing URLs.
- `REJECTED`: invalid media; metadata includes a rejection reason, never a viewing URL.
- `DELETING` / `DELETED`: durable deletion intent / completed primary deletion. A final sweep still handles outstanding PUTs and orphan attempts.
- `CONFIRMED`: legacy metadata-only state. V18 queues path-bearing rows for inspection, including claimed rows; it never labels them READY without inspection.

## Design

`AssetMediaService` consumes repository/storage contracts plus `AttachmentReadAuthorizer` and `MessageUploadAuthorizer`. `access/ContentAssets` exposes transaction-bound claim/read/retire methods. Social and Conversation adapters implement their consumer-owned contracts. Parent mutation transactions perform no R2 calls.

Processing and cleanup workers run inside the API process. A processing lease has a token, three-minute expiry and a distinct final path per attempt. Stale workers cannot publish their results or overwrite another attempt's adopted object.

## Data Model

```mermaid
erDiagram
    MEDIA_ASSET ||--o{ ASSET_PROCESSING_ATTEMPTS : tracks
    MEDIA_ASSET ||--o| POST_ASSETS : referenced_by
    MEDIA_ASSET ||--o| COMMENT_ASSETS : referenced_by
    MEDIA_ASSET ||--o| MESSAGE_ATTACHMENTS : referenced_by
    POSTS ||--o{ POST_ASSETS : orders
    POST_COMMENTS ||--o{ COMMENT_ASSETS : orders
    MESSAGES ||--o{ MESSAGE_ATTACHMENTS : orders
```

Attempt-to-asset and reservation-to-conversation edges are logical, without cascade FKs: cleanup identities survive parent deletion. Parent attachment tables own FKs and order. Cross-kind exclusivity uses `claimed_at` under row locks. `UploaderId` has no declared User FK. Legacy `ReferenceId`, `OrderInStorage` and `Url` do not establish new authority/linkage.

`StagingPath` preserves the upload key. `ObjectPath` initially equals staging and changes to the adopted final key only on READY. Processing tokens, inspection timestamps and cleanup markers are internal. `asset_processing_attempts` records each final key before copying; `keep=true` protects the adopted final from orphan cleanup.

## Workflows

1. `POST /assets/upload` validates policy, reserves quota and persists PENDING. Only then return AssetId and signed staging PUT. Key: `asset/staging/<SUPPORT>/<assetUUID>.<extension>`; original filename stays in `AssetName`.
2. Client PUTs raw bytes with returned headers, then POSTs `/assets/:id/confirm`. The API checks ownership/reservation and HEAD size/MIME, queues PROCESSING, and returns 202 AssetResponse. Repeated confirmation is safe; already READY returns 200.
3. Worker leases a row, records an attempt and copies staging to `asset/final/<assetUUID>/<attemptUUID>.<extension>`. It downloads and inspects that copy. A still-valid staging PUT cannot change the inspected final bytes.
4. Atomic adoption checks current status, token and DB-time lease expiry, then marks the attempt kept and asset READY. Invalid media becomes REJECTED. Storage/disk errors or missing ffprobe retry after five minutes.
5. Client polls GET `/assets/:id`. Only READY supplies a viewing URL and can be claimed by a Post, Comment or Message transaction.

## Algorithms and Business Rules

Per-file defaults: image 50,000,000 bytes, video 25,000,000, audio 5,000,000. PNG/JPEG/WebP must fully decode as the declared format, with each dimension at most 8192 and at most 50 million pixels (including 24 MP and 48 MP phone photos). Geometry is checked before full decode.

Audio/video uses ffprobe: validate metadata before decoding frames, then check decoded timestamps as well as declared duration. Video is at most 60 seconds, each dimension at most 4096 and at most 8,294,400 pixels. MP4 requires H.264 with optional AAC; WebM permits VP8/VP9/AV1 with optional Opus/Vorbis. Audio is at most 300 seconds: MP3, AAC in MP4/M4A or AAC, Opus/Vorbis in Ogg/WebM, and supported PCM WAV. At most one video and one audio stream are accepted; subtitles, unknown streams and audio cover-art streams are rejected. No transcoding.

Per-uploader reservations serialize with a transaction advisory lock: at most 20 unclaimed non-DELETED assets, 100,000,000 outstanding bytes, and 500,000,000 reserved bytes over the last 24 hours. Deleted rows still count toward the daily budget. Excess returns 429. Post/Comment/Message adapters enforce at most six files and 100,000,000 combined bytes; Social permits images/videos, Conversation also permits audio.

Claims require uploader ownership, READY, a path and no prior claim/legacy reference. UUID-sorted locks serialize competing claims. Message uploads require `access_support: "message"` and `conversationId`; current active Trip membership is checked on reservation, confirmation and unbound GET. A reserved Message asset can only be claimed by that Conversation.

## API Reference

All routes are under `/v1` and require Bearer authentication.

- `POST /assets/upload`: reserve PENDING and sign staging PUT; response retains `AssetId` casing.
- `POST /assets/:assetsId/confirm`: 202 PROCESSING or 200 READY, both AssetResponse objects. Poll before publishing the parent.
- `GET /assets/:assetsId`: authorized metadata. READY includes `url` and `urlExpiresAt`; REJECTED includes `rejectionReason`. Other nondeleted states have no URL.
- `DELETE /assets/:assetsId`: uploader may delete an unclaimed asset; completion/tombstone returns 204. Claimed or legacy-referenced assets return 409 and must be removed through their parent.

Unbound GET requires uploader ownership and reservation access. Claimed GET delegates to parent policies, including for the uploader. Social applies Post visibility/live Comment rules; Conversation requires a live Message and active Trip membership. Missing/foreign/inaccessible assets return 404; infrastructure errors fail closed. DELETING/DELETED are never signed. See [OpenAPI](../../docs/swagger.json).

## Integration

Social stores `post_assets` / `comment_assets`; Conversation stores `message_attachments`. Adapters batch metadata and sign fresh URLs without duplicating keys. Claims and parent relations commit atomically. Detach/delete records retirement in the same transaction; Trip/Conversation message cascades use the registered retirement trigger. Legacy PROCESSING/REJECTED claimed links also retire correctly.

## Consistency and Reliability

Processing uses `FOR UPDATE SKIP LOCKED` and DB time for leasing/adoption. A crash can leave an unkept final copy; its recorded attempt makes it discoverable. Orphan copies become cleanup-eligible one hour after lease expiry. Kept copies use their asset's primary deletion flow. External calls have bounded contexts and happen outside DB transactions; object deletion is idempotent, not exactly once.

Cleanup runs at startup and every minute. It expires unclaimed PENDING/PROCESSING/READY/REJECTED rows after 24 hours, skipping live processing leases and ambiguous legacy references. Primary deletion includes current and staging paths. Final cleanup waits until PUT expiry plus one hour for in-flight uploads; storage failures retry after five minutes. READY staging copies and rejected uploads are also swept after that grace period. Direct DELETE persists intent before synchronous primary deletion and retains a final-sweep marker.

Use an R2 lifecycle backstop on staging only for unusually long uploads. Do not apply blanket expiry to `asset/final/`. GET URLs last five minutes; permission changes prevent new signing but cannot revoke an issued URL immediately.

## Configuration

Shared R2 settings and `MEDIA_MAX_*_BYTES` are in [R2 setup](../../docs/operations/r2-media.md). Local audio/video processing requires ffprobe in PATH or `FFPROBE_PATH`; Docker installs FFmpeg. Images use Go decoders. Missing ffprobe leaves audio/video PROCESSING and retryable. Workers start by default with the server; `go run . worker` is the separate redirect worker.

Run `go run . migrate` before server startup. V18 requeues legacy path-bearing CONFIRMED rows; existing attachments temporarily omit media until inspection succeeds. Pathless legacy rows need manual reconciliation.

## Limitations

No transcoding, antivirus scanning, moderation, immediate URL revocation or per-worker health endpoint. Attempt/tombstone records are retained for cleanup identity/accounting; history compaction is separate maintenance. Real R2 acceptance and production codec binaries remain deployment-specific checks.

## References

[Service](service/MediaAssetService.go), [claims](access/ContentAssets.go), [leases](repository/ProcessingAssets.go), [inspector](inspection/MediaInspector.go), [processing worker](worker/ProcessingWorker.go), [cleanup](worker/CleanupWorker.go), [V18](../share/configuration/version/V18_AddAssetProcessing.go), [runtime operations](../../docs/operations/runtime.md).
