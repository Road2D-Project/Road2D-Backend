# Social module

Social is split into six submodules. Each follows the existing
controller → service → repository layout; its `model/request` and
`model/response` directories are reserved for HTTP DTOs.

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

This increment supplies models, directory boundaries, and the Social foundation
migration. All five persistence models are registered in `configuration.AutoMigrate`;
`V14_AddSocialFoundation` runs in the post-model migration hook. Routes and workers
remain subsequent work.
Empty layers are retained with `.gitkeep`; they do not contain placeholder
controllers, repositories, or services with invented interfaces.

## Model boundaries

- `PostAudience` supports `authenticated`, `followers`, and `private`.
  Friendship remains independent of Follow and does not grant Social access.
- A trip attachment belongs to an ordinary post. `TripID` and
  `HasTripAttachment` are server-owned and excluded from direct model JSON;
  a future response mapper must authorize a trip card or return an unavailable
  placeholder. Physical Trip deletion sets the FK to null and retains the flag.
- Media uses the shared media lifecycle. Social defines no `PostMedia` table,
  storage-key copy, or alternative upload pipeline. The media implementation
  must supply its post relationship and attachment ordering when integrated.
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

The shared media module is absent from this checkout. Its post FK and deferrable
`(post_id, post_position)` unique constraint remain part of the later media
integration, rather than creating a second asset table here. `FeedQuery` has no
table. Run the registered migration with `go run . migrate` against the intended
PostgreSQL configuration.

PostgreSQL integration checks use `ROAD2D_TEST_POSTGRES_DSN` and disposable schemas:
`go test ./module/share/configuration/... ./module/social/... ./utils/enum`.

Services will enforce audience checks, nonempty text/media/trip content, live
root-only replies, attachment claims, immutable authorship/operation identity,
revision comparisons, locking order, and durable cleanup. These rules require
transactions and cannot be inferred from GORM associations.

Design references: `docs/prompt/social-chat-plan.md` Phase 4,
`docs/prompt/road2d_social_media_specification.md` §18, and
`docs/prompt/social-phase-4-erd.md`.
