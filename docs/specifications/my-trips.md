# Personal My Trips visibility and schedule

## Hide or restore a trip

`PATCH /v1/trips/{tripId}/preferences` accepts `{"hidden":true}` to hide or
`{"hidden":false}` to restore. It returns `{"tripId":"...","hidden":true}`.
The field is required; null, unknown fields and multiple JSON documents are rejected.

Any active member, including a regular member, may change only their own setting.
The setting is stored on `trip_members.hidden`. It does not change trip status,
public visibility, membership, roster, tracking or conversation access. The trip
remains readable by ID and other members keep their own list. Trip detail also
returns `hidden` for the current active member. Repeating the same
PATCH succeeds. Invited, pending, left, kicked and unrelated users cannot mutate it.

## List and sort My Trips

`GET /v1/trips` still returns `{"trips":[...]}` with active memberships only.
Each item uses `MyTripResponse`, which includes the caller's `hidden` boolean.
Public lists use `TripResponse`, whose schema has no `hidden` property. Trip detail
has a separate optional personal flag for the active viewer.

| Parameter | Values | Default |
| --- | --- | --- |
| `hidden` | `exclude`, `only`, `include` | `exclude` |
| `sortBy` | `startTime`, `endTime`, `createdTime`, `updatedTime` | `updatedTime` |
| `sortOrder` | `asc`, `desc` | `desc` |

`exclude` returns visible trips, `only` returns hidden trips, and `include`
returns both. Parameters compose, for example:

```http
GET /v1/trips?hidden=only&sortBy=startTime&sortOrder=asc
```

Missing dates sort last for both directions. Ties use trip UUID in the same
direction for deterministic ordering. Invalid values, repeated parameters and
unsupported parameter names return 400.

## Public trip list

`GET /v1/trips/public` supports the same `sortBy` and `sortOrder` values/defaults:

```http
GET /v1/trips/public?sortBy=startTime&sortOrder=asc
```

The response is still `{"trips":[...]}`. Public items contain schedule-derived
`timePhase` and their image URL, with no personal `hidden` property in JSON or
Swagger. The endpoint rejects `hidden`, including `hidden=include` or an empty
value. It also rejects attempts to supply server-owned policy such as `scope`,
`userId`, `visibility`, `status` or `limit`.

Discovery still requires public visibility, planning status and available active
member capacity. These rules are applied before sorting and the maximum 50-row
limit. A user's personal hiding does not remove a trip from public discovery.

Both endpoints use one `TripListQuery` and repository `ListTrips` implementation.
The service sets the scope and actor; each controller permits only its own query
parameters. Sorting, null placement and tie-breaking are shared; response DTOs
keep personal preferences outside the public schema.

## Server-derived schedule phase

Trip response DTOs expose nullable `timePhase`. It is computed when the response
is built using the server's current instant and the trip's absolute timestamps.
It is independent of the operational `status` (planning/active/completed/etc.).

| `timePhase` | Suggested UI label | Condition |
| --- | --- | --- |
| `upcoming` | Sắp tới | now < startTime |
| `ongoing` | Đang diễn ra | startTime <= now < endTime |
| `past` | Đã qua | now >= endTime |
| `null` | No schedule label | Missing startTime or endTime, or endTime < startTime |

All entries in a list use one server instant. No phase is persisted or supplied
by the client. Refetch to refresh the label when a time boundary passes.

## Migration

Run the normal migration command before deploying. V21 adds the non-null boolean
with default false; existing trips initially remain visible. Re-running migration
preserves each member's hidden setting.
