# Social module

Social is split into six submodules. Each follows the existing
controller → service → repository layout; its `model/request` and
`model/response` directories contain HTTP DTOs where the submodule needs them.

```text
module/social/
├── post/       # model/Post.go → posts
├── comment/    # model/PostComment.go → post_comments
├── reaction/   # model/PostReaction.go → post_reactions
├── bookmark/   # model/PostBookmark.go → post_bookmarks
├── follow/     # model/UserFollow.go → user_follows
└── feed/       # model/FeedQuery.go; query only, no table
    (each submodule)
    ├── controller/
    ├── model/
    │   ├── request/
    │   └── response/
    ├── repository/
    └── service/
```

The module now provides 20 authenticated REST operations through `social.NewSocialModule`,
registered in `cmd/server/run`. Each submodule has a controller, service with
consumer-defined interfaces, and PostgreSQL repository. Common DTOs, validation,
and signed cursors live in `internal/common`; shared HTTP/persistence adapters live in
`internal`. Persistence models are registered in `configuration.AutoMigrate`;
V14 adds Social indexes/constraints and V15 adds Asset cleanup indexes/backfill.

## Basic API

All paths are under `/v1` and require Bearer authentication. Production wiring
applies the existing per-user limiter to writes. Responses use dedicated DTOs and
`Cache-Control: private, no-store`.

- Post: POST/GET `/posts`; GET/PATCH/DELETE `/posts/:postId`. List filters are
  optional `authorId` and `tripId`; the latter also requires Trip read access.
- Comment: POST/GET `/posts/:postId/comments`; PATCH/DELETE
  `/posts/:postId/comments/:commentId`; GET `.../:commentId/replies`.
- Reaction: PUT/DELETE `/posts/:postId/reaction`, with PUT body `{"kind":"like"}`.
- Bookmark: PUT/DELETE `/posts/:postId/bookmark`; GET `/me/bookmarks`.
- Follow: PUT/DELETE `/users/:userId/follow`; GET `/users/:userId/followers`
  and `/users/:userId/following`.
- Feed: GET `/feed?mode=home|explore`. Home selects self/followed authors;
  Explore selects authenticated-audience posts. Both apply current visibility.

POST post/comment requests require `clientOperationId`. An identical retry returns
200 and `replayed=true`; a first creation returns 201. Reusing a UUID with different
normalized content returns 409, including a comment operation reused on a different
post. Tombstones retain retry identity and cannot be resurrected by a retry.
PATCH requires `expectedRevision`; concurrent writes against the same revision
have one winner. Omitted Post fields are preserved. Explicit null clears `tripId`
or `locationId`, while body/audience/assetIds cannot be null. An empty replacement
must still leave text, a trip attachment, or at least one media attachment. Text
limits count Unicode characters.

Every list supports `cursor` and `limit` (default 20, maximum 50). Cursors are HMAC
signed, versioned, and scoped to viewer/resource/mode/filters. The signing key is
derived from `SECRET_JWT` with a Social-specific domain separator; rotating that
secret invalidates old cursors. Posts and saved edges sort newest first; root/reply
threads sort oldest first. Current visibility is applied before LIMIT. Bookmark
pagination uses the saved edge's timestamp/ID, not the post's creation time.

Trip cards are resolved through the Trip-owned `module/trip/access` query facade.
Social defines the write capabilities in `post/service/ContextLinks.go` and the
read projection capabilities in `internal/persistence/ContextReader.go`.
`internal/integration/TripAdapter` translates the provider's cards/errors into
Social-owned contracts. Only the adapter and composition root reference Trip's
public API; Post/Feed/Bookmark repositories and read projections do not.
The composition root in `Social.go` injects factories that bind each adapter to
the current GORM transaction/snapshot. This preserves Trip-before-Post lock order,
atomic rollback, and consistent batched context reads without leaking GORM into
service interfaces.
Only active members can attach a trip. Viewers without Trip access receive only
`{"type":"trip","available":false}`, including after Trip deletion. A trip-only
post is valid. Verified catalog locations can be linked; a catalog link alone
does not count as post content. Cards return minimal metadata, with no routes,
roster, invite token, chat, tracking data, storage keys, or private image URLs.

Posts accept up to six confirmed, owned image/video `assetIds` in display order.
An asset-only post is valid. Creation claims assets in the same transaction as
the post; a failed claim rolls back everything. An identical creation retry does
not claim twice. PATCH `assetIds` replaces the whole list; omit it to preserve
attachments. Reordering retained assets is allowed. Removed assets cannot be
reused and are queued for deletion. Comment/reply media uses the same lifecycle;
Message attachment integration remains a later increment. No Social notification worker is introduced.

Comments/replies still require nonempty text, with optional ordered `assetIds`
(up to six confirmed owned images/videos). Their responses include `assets`
using the same media projection as Posts. Comment PATCH accepts `body`, `assetIds`,
or both plus `expectedRevision`; omit a field to preserve it, use `assetIds: []`
to detach all, and never send null. Only the comment author can edit; the Post
owner can delete a comment for moderation. A root tombstone exposes no assets
and preserves live replies and their assets. Deleting the Post retires assets of
all its comments/replies in the Post transaction. Text-only creation retries
retain the pre-media request hash for compatibility.

Post, Feed and Bookmark responses include `assets: [{assetId, url, assetName,
contentType, sizeBytes, position}]`, with `[]` when empty. Metadata is loaded in
batches in the same visibility-filtered read snapshot; signing is local.

Use POST `/v1/assets/upload`, PUT the raw file to the returned URL with the supplied
headers, then POST `/v1/assets/:assetId/confirm`. Pass the returned asset UUID to
Post creation/editing. The upload response currently names this field `AssetId`.
`referenceId`, `orderInStorage` and `uploaderId` in upload input are ignored; only
the authenticated identity and the parent transaction establish ownership/order.
`access_support` selects a storage prefix, never a permission.

GET `/v1/assets/:assetId` checks uploader ownership for unbound files. Once claimed,
it delegates to `AttachmentReadAuthorizer`: Social checks the committed `post_assets`
or `comment_assets` relation and the same Post visibility predicate used by normal
reads. Comment assets additionally require a live comment with an existing author. Uploaders
have no bypass. DELETING/DELETED assets are never signed. Asset DELETE rejects
claimed files with 409; remove them through the Post API instead.

`post/service/PostAssets` and `comment/service/CommentAssets` are write consumer
contracts. Their transaction-bound repositories delegate relation replacement,
batch reads and retirement to `internal/persistence/ContentAttachments`, using
`post_assets` and `comment_assets` respectively. `internal/integration/AssetAdapter`
implements `ClaimMedia`, `RetireMedia` and `ReadMedia` using Asset's public API.
Image/video policy belongs to Social,
while Asset's claim, metadata and deletion lifecycle can be reused by other content.

The API process runs an Asset cleanup worker independently of the chat outbox
flag. Post detach/delete records DELETING plus `cleanup_after` atomically; the
worker deletes the exact stored key outside the transaction and marks DELETED.
Failures retry after five minutes. Unbound pending/confirmed uploads expire after
24 hours. Claims and expiry contend on row locks. Cleanup waits until the signed
PUT expires plus one hour for in-flight uploads; direct deletes get a final sweep
after that window. Keep an R2 lifecycle policy as a backstop for unusually long
in-flight uploads. Legacy reference-bearing/pathless rows need manual reconciliation.

GET URLs currently live for one hour. Changing audience/follow state blocks new
URLs immediately; already issued URLs remain valid until expiry or object deletion.
Confirmation checks object metadata, not decoded bytes. A signed PUT is reusable
until expiry; immutable final-key promotion and byte inspection are separate work.

## Model boundaries

- `PostAudience` supports `authenticated`, `followers`, and `private`.
  Friendship remains independent of Follow and does not grant Social access.
- A trip attachment belongs to an ordinary post. `TripID` and
  `HasTripAttachment` are server-owned and excluded from direct model JSON;
  the response mapper authorizes a trip card or returns an unavailable
  placeholder. Physical Trip deletion sets the FK to null and retains the flag.
- `media_asset` owns object keys and upload state. Social's `post_assets`/`comment_assets` own
  parent linkage and display order; it stores no URL or duplicate storage key.
- Comments keep tombstones so deleting a root preserves other authors' replies.
  `*time.Time` deletion fields deliberately do not enable GORM soft-delete
  filtering: repositories must explicitly select the permitted live/tombstone rows.
- Reaction, bookmark, and follow models use composite unique indexes. Nullable
  post/comment authors preserve records on physical identity removal; post
  visibility must fail closed for a null author.
- HTTP responses must use dedicated DTOs, not serialize persistence models or
  their GORM associations. `FeedQuery.ViewerID` comes from authenticated identity.

## Migration and remaining integration

The migration adds the same-post comment constraint explicitly: unique
`(post_id, id)` and composite FK
`(post_id, parent_comment_id) -> post_comments(post_id, id)` with
`ON DELETE NO ACTION`. `ParentCommentID` intentionally has no ID-only GORM
association that would permit cross-post replies.

V14 creates partial live-post timelines, root/reply comment indexes, and
saved/follow timelines. It is transactional and safe to rerun; missing custom
indexes or the parent FK are recreated without resetting stored posts or edges.
The model tags supply ownership FKs, row checks, and retry/interaction uniqueness.

`post_assets` and `comment_assets` have parent/Asset foreign keys, unique asset
ownership per relation, and unique `(parent_id, position)` with positions 0..5.
The Asset claim lock prevents reuse across both relation tables.
Replacements delete/reinsert the ordered
links inside one transaction, so swaps need no deferrable constraint. Foreign keys
restrict physical parent/asset deletion; normal deletion uses tombstones and retires
attachments first. `FeedQuery` has no table. Run `go run . migrate` against the
intended PostgreSQL configuration before starting the updated API.

PostgreSQL integration checks use `ROAD2D_TEST_POSTGRES_DSN` and disposable schemas:
`go test ./module/share/configuration/... ./module/social/... ./utils/enum`.

Services enforce current audience checks, nonempty text/trip content, live-root
reply depth, immutable authorship/operation identity, expected revisions, and
moderation. A comment author edits their own content; the post owner may delete
others' comments. Root tombstones preserve other authors' replies. Users may
remove their own reaction/bookmark after losing post access, receiving no private
post data. Saves never extend visibility and there are no public bookmark counts.

Mutation callbacks are database-only, lock Post before child rows, and retry
bounded serialization/deadlock failures. New Trip/catalog links are validated
before locking Post. Reads use one repeatable-read snapshot and batch safe profiles,
counts, viewer flags, and permitted context; there are no per-item queries or
serialized feed caches.

HTTP/PostgreSQL checks cover all 20 auth boundaries, audience changes/unfollow,
retry/revision races, same-post/root-only replies, moderation/tombstones,
trip privacy/deletion, invalid input, signed cursor scopes/ties, and bookmark
ordering/filtering. Service unit tests cover replay and lock ordering. Generate
Swagger from handler annotations; do not edit the generated JSON/YAML by hand.

Design references: `docs/prompt/social-chat-plan.md` Phase 4,
`docs/prompt/road2d_social_media_specification.md` §18, and
`docs/prompt/social-phase-4-erd.md`.
