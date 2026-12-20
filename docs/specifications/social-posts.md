# Typed Social publishing

All routes below have the `/v1` prefix and require Bearer authentication. Write routes use the existing account limiter.

## Types

| type | Required metadata | Meaning |
| --- | --- | --- |
| normal | nonempty body and/or READY assetIds | Ordinary text/media post; a verified locationId tag is allowed |
| recruitment | tripId, recruitmentType | Find a driver, passenger or group for a public planning trip with room |
| trip | tripId | Share a Trip with an optional card and per-post star ratings |

Type defaults to `normal` if omitted and is persisted. The poster must be an active member of the attached Trip. `type` and the attached Trip's identity are immutable after creation; create a new post to discuss a different Trip. Each creation needs a new clientOperationId; reuse it only for an identical retry. Audience remains authenticated/followers/private and never grants extra Trip access.

Example creation:

```json
{
  "clientOperationId": "<uuid>",
  "type": "trip",
  "audience": "authenticated",
  "body": "Our trip",
  "tripId": "<uuid>",
  "tripDisplayFields": ["status", "totalDistance", "startTime", "routeEndpoints"]
}
```

Recruitment uses `type: recruitment`, a tripId and `recruitmentType: driver|passenger|group`. The author must be an active Trip member. The server checks public visibility, planning state and capacity under the Trip lock.

## Trip card fields

`tripDisplayFields` is an allowlist of `status`, `totalDistance`, `startTime`, `endTime`, `routeEndpoints`, and `note`. Omitted/empty means no optional fields. Unknown or duplicate values are rejected. PATCH replaces this list, including `[]` to hide optional fields. The server uses current authorized Trip data; the client cannot supply card values.

The card always has its kind/availability and, when authorized, its id/name. Selecting routeEndpoints includes origin/destination with name, coordinates, destinationId and optional locationId from the first/last ordered stops of the main branch. Drafts and subbranches do not determine these endpoints. `GET /trips/{tripId}` returns null endpoints before a main route exists.

Post presentation settings do not alter the Trip endpoint or its access policy. A public Trip remains readable through its own API. Cards omit visibility, tripType, owner identity, viewer membership state, invite tokens and chat/tracking information. An unavailable Trip card has no id or selected details.

## Archive and discovery

`PATCH /posts/{postId}` accepts `{ "expectedRevision": 1, "archived": true }`. Set false to remove the manual archive. It preserves content, attachments, comments and ratings. This is available on all post types. `GET /posts?archived=true` lists the author's own archive; passing another authorId returns 403.

Recruitment also becomes automatically unavailable when its Trip is private, not planning, missing, or has reached memberLimit. This is evaluated consistently before pagination in Posts/Feed/Bookmarks and on direct/interaction/attachment reads. It is temporary: room reopening during planning makes recruitment eligible again unless manually archived. Removing a manual archive never overrides Trip state.

The author can directly read/manage an archived post. Other viewers receive 404. All regular lists omit archived posts even for the author. Responses include archived, optional archivedAt (the manual archive time), and optional archiveReason (manual/trip_unavailable/trip_private/trip_closed/trip_full).

`GET /posts`, `GET /feed` and `GET /me/bookmarks` filter by stored `type=normal|recruitment|trip`. `GET /posts` also supports `recruitmentType=driver|passenger|group`. Filters and archive state bind pagination cursors. Previous common/experiment filter values return 400.

## Ratings

`PUT /posts/{postId}/rating` accepts integer score 1..5 and returns 204. Only active participants of a completed Trip can rate a visible, unarchived post of type trip. An update replaces that user's existing score. A different post about the same Trip has independent ratings.

`DELETE /posts/{postId}/rating` returns 204 and removes only the caller's vote. It remains available after visibility loss and is idempotent.

Post responses include ratingAverage (null for no votes), ratingCount, viewerRating (null for no own vote) and canRate. Scores never become location ratings. Recommendations are outside this change.

## Deletion

Deleting a post tombstones it, retires its media and removes all its ratings; the Trip is retained. Deleting a Trip through the Trip API also tombstones its live Trip posts and removes their ratings, recording media retirement in the same transaction. Failure rolls the operation back. Retry identities remain on tombstones, so creation retries cannot resurrect removed content. Recruitment whose Trip is deleted is kept unavailable in the author's archive.

## Migration

Run `go run . migrate` with the intended database configuration before deploying. V19 introduces stored types, display fields, manual archives, rating rows, join introductions and indexes. Legacy posts with trip attachments are backfilled to trip, other posts to normal; subsequent migrations never infer the type again. Existing legacy unavailable attachments remain readable as unavailable until their author deletes them. Normal text/media requests may omit type; attached-post clients must send the intended type explicitly.
