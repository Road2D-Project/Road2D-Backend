# Discovery phrase search

## My trips

`GET /v1/trips` also accepts `q` using the same normalized phrase match on
trip name or the current main route's first/last destination. Personal active
membership and `hidden` still apply; private trips are visible to their members.
`status` accepts `planning`, `locked`, `active`, `stay`, `completed`.
`timePhase` accepts `upcoming`, `ongoing`, `past`, using the same schedule rules
as the returned `timePhase`; trips with incomplete/invalid dates do not match.

Pagination is opt-in: `limit=1..100` requests a page with `hasMore` and an
optional `nextCursor`; the next request passes that value as `cursor` with the
same search, filters, sort and user. A cursor without limit uses 20. The cursor
freezes the time used for the `timePhase` filter across the pages; data edits
can still change results. Without either parameter, the previous full-list
response is preserved. Search and filtering happen before pagination, with
null schedule sort keys last in both directions.

All endpoints below require authentication and accept an optional `q`:

```http
GET /v1/trips/public?q=G%C3%B2%20C%C3%B4ng&sortBy=updatedTime&sortOrder=desc
GET /v1/posts?type=trip&q=G%C3%B2%20C%C3%B4ng&limit=20
GET /v1/feed?mode=explore&type=trip&q=G%C3%B2%20C%C3%B4ng&limit=20
```

The keyword is one phrase, not two directional inputs. It matches when it is
contained in any one of the trip name, actual main-branch origin name, or actual
main-branch destination name. Fields are checked independently; words from
different fields are never combined. Search excludes authors, notes, post bodies,
catalog location tags, middle stops, subbranches and drafts. Endpoint names come
from the trip's destination pins, including custom pins and name overrides.

Vietnamese accents (including `đ`), case, decomposed Unicode, and repeated/outer
whitespace are normalized. `%`, `_`, and `\` are literal input. Up to 256
characters are accepted after normalization. Duplicate `q` parameters and invalid
UTF-8 are rejected with 400. Omitted, empty or whitespace-only queries preserve
normal listing and cursor behavior. Matching remains phrase containment;
installing `pg_trgm` does not automatically enable typo/fuzzy matching.

## Visibility, limits and map data

Public trips keep their existing discovery policy: visible, planning, and below
the active member limit. Filtering happens across that eligible set before the
server's 50-result limit. Existing time sorting is retained. No matches return
HTTP 200 with `{"trips":[]}`.

Public list entries now include optional `origin` and `destination`, each with
`destinationId`, optional `locationId`, `name`, `lat`, and `lng`. Results without
a route can still match by trip name and have no endpoint marker. Clients should
draw list entries and markers from the same returned result set, drawing markers
only when coordinates are present. Search filtering, endpoint loading and total
distance loading share one read snapshot.

Social keeps its own post/audience/archive and attached-trip read permissions.
It does not inherit public-trip planning/capacity restrictions: an eligible
community post may describe a completed trip. For `type=trip` posts, endpoint
matching requires `routeEndpoints` in `tripDisplayFields`; search never turns
hidden fields back on. Readable trip names remain searchable. With nonempty
`q`, only readable trip-linked posts can match; standalone post bodies and
location tags do not participate.

Posts and feeds filter before cursor pagination. Their cursors are scoped to the
normalized keyword in addition to existing viewer/mode/filter scope. Start a new
page sequence when changing the keyword; equivalent Vietnamese-normalized
keywords can reuse a cursor. Empty searches retain existing cursor scope.

## Database prerequisites

Run `go run . migrate` (or the deployed binary's `migrate` subcommand) against the
target database before deploying this change:

1. `V22_RequireSearchExtensions` requires `unaccent` and `pg_trgm`, installing
   missing extensions in `public`. Failure aborts migration with the extension
   name; it is not ignored. Existing installations in other schemas are retained.
2. `V23_AddRouteSearch` installs the normalization and literal-pattern functions,
   using `unaccent` in its discovered schema. These functions are `STABLE`, since
   unaccent dictionary rules can change.

The extension step is idempotent and serializes concurrent database-wide
installation. The migration role must be allowed to install missing extensions.
No new trip/destination columns or denormalized endpoint snapshots are introduced.
`pg_trgm` is required and available for future trigram indexes or explicitly
specified fuzzy behavior; current results follow the phrase-search contract.
