# Social

## Overview

Social owns publishing, interactions and directed discovery. Friendship and Trip membership remain independent of Post visibility.

## Terminology

Audience is `authenticated`, `followers` or `private`. Post type is stored as `normal`, `recruitment` or `trip`. A Trip card is permission-scoped context on an attached post. A root Comment may have direct replies only. A Bookmark is private saved state, not a visibility grant.

## Design

Social is split into seven submodules. Each follows the existing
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

The module now provides authenticated REST operations through `social.NewSocialModule`,
registered in `cmd/server/run`. Each submodule has a controller, service with
consumer-defined interfaces, and PostgreSQL repository. Common DTOs, validation,
and signed cursors live in `internal/common`; shared HTTP/persistence adapters live in
`internal`. Persistence models are registered in `configuration.AutoMigrate`;
V14 adds Social indexes/constraints and V15 adds Asset cleanup indexes/backfill.


## Data Model

```mermaid
erDiagram
    USERS o|--o{ POSTS : authors
    POSTS ||--o{ POST_COMMENTS : receives
    POST_COMMENTS o|--o{ POST_COMMENTS : replies
    POSTS ||--o{ POST_REACTIONS : receives
    POSTS ||--o{ POST_BOOKMARKS : saved
    USERS ||--o{ USER_FOLLOWS : follower
    USERS ||--o{ USER_FOLLOWS : following
    USERS ||--o{ POST_REACTIONS : reacts
    USERS ||--o{ POST_BOOKMARKS : saves
    USERS o|--o{ POST_COMMENTS : authors
    TRIPS o|--o{ POSTS : attachment
    LOCATIONS o|--o{ POSTS : context
    POSTS ||--o{ POST_ASSETS : orders
    POST_COMMENTS ||--o{ COMMENT_ASSETS : orders
    MEDIA_ASSET ||--o| POST_ASSETS : referenced_by
    MEDIA_ASSET ||--o| COMMENT_ASSETS : referenced_by
```

Self-replies are rejected by CHECK; a composite FK enforces same-Post parentage. Root-only/live-parent eligibility and Post nonempty-content rules are transactional. Unique keys enforce creation identity, reactions, bookmarks, directed follow pairs and attachment positions/asset ownership within each relation. Permanent Asset claims serialize cross-kind ownership.

## Workflows

All paths are under `/v1` and require Bearer authentication. Production wiring
applies the existing per-user limiter to writes. Responses use dedicated DTOs and
`Cache-Control: private, no-store`.

POST post/comment requests require `clientOperationId`. An identical retry returns
200 and `replayed=true`; a first creation returns 201. Reusing a UUID with different
normalized content returns 409, including a comment operation reused on a different
post. Tombstones retain retry identity and cannot be resurrected by a retry.
PATCH requires `expectedRevision`; concurrent writes against the same revision
have one winner. Omitted Post fields are preserved. Post type and attached Trip identity are immutable. Explicit null clears `locationId`; body/audience/assetIds/archive/display fields cannot be null. An empty replacement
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
Only active members can publish attached Trip/recruitment posts. Viewers without Trip access receive only an unavailable card; recruitment posts are hidden entirely when their Trip is unavailable. Trip post cards expose only the selected `tripDisplayFields`, plus the authorized trip id/name. Route endpoints refer to the ordered main branch, never the draft/subbranches. Cards exclude membership, invite tokens, chat, tracking, storage keys and private image URLs. Verified catalog locations can be linked independently; a location tag does not change the stored post type and does not by itself count as content.

Posts accept up to six confirmed, owned image/video `assetIds` in display order.
An asset-only post is valid. Creation claims assets in the same transaction as
the post; a failed claim rolls back everything. An identical creation retry does
not claim twice. PATCH `assetIds` replaces the whole list; omit it to preserve
attachments. Reordering retained assets is allowed. Removed assets cannot be
reused and are queued for deletion. Comment/reply media uses the same lifecycle;
Conversation also integrates Message attachments through its own consumer adapter. No Social notification worker is introduced.

Comments/replies still require nonempty text, with optional ordered `assetIds`
(up to six READY owned images/videos, at most 100,000,000 combined bytes). Their responses include `assets`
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
headers, then POST `/v1/assets/:assetId/confirm`. Confirmation returns 202 while
byte inspection runs; poll GET by ID until READY before Post creation/editing.
The upload response currently names its UUID field `AssetId`.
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

The current API process starts an Asset cleanup worker unconditionally.
Post detach/delete records DELETING plus `cleanup_after` atomically; the
worker deletes the exact stored key outside the transaction and marks DELETED.
Failures retry after five minutes. Unbound uploads in nondeleted lifecycle states expire after
24 hours. Claims and expiry contend on row locks. Cleanup waits until the signed
PUT expires plus one hour for in-flight uploads; direct deletes get a final sweep
after that window. Keep an R2 lifecycle policy as a backstop for unusually long
in-flight uploads. Legacy reference-bearing/pathless rows need manual reconciliation.

Asset GET URLs live for five minutes. Changing audience/follow state blocks new
URLs immediately; already issued URLs remain valid until expiry or object deletion.
Confirmation queues inspection of a server-only final copy. A signed staging PUT
remains reusable until expiry but cannot replace inspected final bytes. Processing,
rejection, quotas and staging/orphan cleanup belong to [Asset](../asset/README.md).


## Algorithms and Business Rules

- `PostAudience` supports `authenticated`, `followers`, and `private`.
  Friendship remains independent of Follow and does not grant Social access.
- `Post.Type` is explicit. Recruitment and Trip posts require a trip; ordinary posts may carry a catalog location tag. The server authorizes every card. Trip deletion through the domain API tombstones associated Trip posts, removes their per-post ratings and queues attachment retirement in the same transaction. Recruitment posts become unavailable and remain in the author's archive. Deleting a post never deletes its Trip.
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


## API Reference

`GET /v1/users/:userId/followers` and `GET /v1/users/:userId/following`
accept optional `q` (at most 100 Unicode characters after trimming). Search is
a case-insensitive literal substring of username or display name, limited to the
target user's followers/following; `%`, `_`, and backslash are treated literally.
Omit `q` or send whitespace for the complete list. Use your own user ID for your
lists, or another user ID for theirs. No new `/me` alias is required.

Both routes return `{items, hasMore, nextCursor}`. Each item includes
`user: {id, username, displayName, avatarUrl?}` and `followedAt`; an unset display
name falls back to username, and avatar URLs are freshly signed. Contact
details, bio, vehicle notes, and storage keys are excluded. Filtering occurs
before pagination (default 20, maximum 50), and cursors are scoped to the viewer,
target, direction, and trimmed search query. A different query requires a fresh
cursor; repeated `q` parameters return 400. Follow search is separate from
Friend search and does not create a friendship. Profile GET endpoints expose
follower/following counts and the viewer's follow state.

`GET /v1/posts`, `GET /v1/feed` (home/explore), and `GET /v1/me/bookmarks`
accept optional `type=normal|recruitment|trip`. The filter uses the stored type. Omitting it returns all currently published types; archived and unavailable recruitment posts are omitted. The old `common`/`experiment` values are no longer accepted.
Empty, unknown, or repeated types return 400. Visibility and type filtering run
before pagination; changing type requires a fresh cursor.

`GET /v1/posts` also accepts `authorId`, `tripId`, and `locationId` UUID filters.
Filters combine with AND; normal posts may carry a location tag without changing type.
Trip filters still require Trip read permission. A cursor is scoped to the
viewer and all supplied filters, including location and type. These endpoints
list posts; there is no keyword/body search parameter.

All paths include `/v1`. The table identifies the read scope; mutation-specific authorship/moderation rules are described above and enforced in services. Removing one's reaction/bookmark does not return inaccessible Post data.

| Method | Path | Access | Operation |
|---|---|---|---|
| GET | `/v1/feed` | Authenticated; visible Post scope | Read the chronological home or explore feed |
| GET | `/v1/me/bookmarks` | Own saved list, filtered by current visibility | List own saved posts that remain visible |
| GET | `/v1/posts` | Authenticated; visible Post scope | List currently visible posts |
| POST | `/v1/posts` | Authenticated author | Publish a text, media or trip post |
| GET | `/v1/posts/{postId}` | Authenticated; visible Post scope | Read a visible post |
| DELETE | `/v1/posts/{postId}` | Post author | Tombstone an owned post |
| PATCH | `/v1/posts/{postId}` | Post author | Edit an owned post with an expected revision |
| PUT | `/v1/posts/{postId}/bookmark` | Authenticated; visible Post scope | Privately save a visible post |
| DELETE | `/v1/posts/{postId}/bookmark` | Owner of bookmark; visibility loss allowed | Remove an own bookmark including after access loss |
| GET | `/v1/posts/{postId}/comments` | Authenticated; visible Post scope | List root comments and retained root placeholders |
| POST | `/v1/posts/{postId}/comments` | Authenticated; visible Post scope | Create a comment or reply to a live root |
| DELETE | `/v1/posts/{postId}/comments/{commentId}` | Comment author or Post owner | Tombstone a comment as its author or post owner |
| PATCH | `/v1/posts/{postId}/comments/{commentId}` | Comment author under visible Post | Edit an owned comment with an expected revision |
| GET | `/v1/posts/{postId}/comments/{commentId}/replies` | Authenticated; visible Post scope | List live replies to a root |
| PUT | `/v1/posts/{postId}/reaction` | Authenticated; visible Post scope | Like a visible post idempotently |
| DELETE | `/v1/posts/{postId}/reaction` | Owner of reaction; visibility loss allowed | Remove an own reaction including after access loss |
| PUT | `/v1/users/{userId}/follow` | Authenticated; own outgoing follow edge | Follow another user idempotently |
| DELETE | `/v1/users/{userId}/follow` | Authenticated; own outgoing follow edge | Remove own directed follow idempotently |
| GET | `/v1/users/{userId}/followers` | Authenticated; minimal relationship profiles | List a user's followers |
| GET | `/v1/users/{userId}/following` | Authenticated; minimal relationship profiles | List a user's following |

## Integration

Post/Comment services define write consumer interfaces. Transaction-bound `ContentAttachments` maintains each owning relation, and `AssetAdapter` consumes shared Asset capabilities. Trip summaries/link checks use the Trip-owned access facade. Feed and Bookmark reuse the Post projection, including current authorized assets. No separate Social socket or notification subsystem is introduced.

## Consistency and Reliability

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

Services enforce current audience checks, nonempty text/media/trip Post content and nonempty Comment text, live-root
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

## Configuration

The composition root supplies the configured JWT secret for signed cursor derivation, current authentication middleware, rate limiter and storage signer. Page defaults are 20 and maximum 50. Storage policy belongs to [Asset](../asset/README.md), not Feed configuration.

## Limitations

The adapter enforces 100,000,000 combined media bytes; Asset owns upload quotas and inspection. Signed URLs remain bearer capabilities until expiry/deletion. There is no inbox notification implementation, friendship-based audience, deep reply nesting or alternative reaction kind. Historical proposals are context rather than guarantees.

## References

[Composition](Social.go), [visibility SQL](internal/persistence/Access.go), [projection](internal/persistence/PostViews.go), [shared attachments](internal/persistence/ContentAttachments.go), [Asset authorizer](AssetAccess.go), [integration tests](post/repository/CommentAssetsPostgres_test.go), [runtime operations](../../docs/operations/runtime.md).


## Typed publishing, archive and ratings

See [the publishing contract](../../docs/specifications/social-posts.md) for request examples, all Trip display fields, archive management, per-post ratings and deletion behavior. V19 backfills legacy types once, then preserves explicit types. Run the normal migration command before deploying this API version.

`GET /posts?archived=true` is restricted to the caller's own posts; an optional `authorId` must be their id. Published feeds, saved posts and normal post lists omit manual archives and recruitment whose trip is private, closed, full or missing, including for the author. Direct GET is retained for the author to manage those posts; other viewers get 404. `PATCH /posts/{postId}` with `archived` and `expectedRevision` changes only the manual flag. Opening a manual archive does not override Trip eligibility.

`PUT /posts/{postId}/rating` accepts `{ "score": 1..5 }`, returns 204 and upserts one vote per `(postId,userId)`. Eligible voters are active participants in the attached completed Trip and must have Post visibility. Normal/recruitment posts do not accept ratings. `DELETE /posts/{postId}/rating` idempotently removes only the caller's vote, even after access loss. Post responses expose nullable `ratingAverage`, `ratingCount`, nullable `viewerRating`, and `canRate`. Archive preserves votes; deletion removes them.
