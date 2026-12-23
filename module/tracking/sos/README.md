# Tracking SOS

SOS commands use authenticated REST. PostgreSQL is authoritative; the SOS row
and `tracking.sos.changed` outbox event commit in one transaction. The existing
outbox dispatcher delivers only to an existing tracking room. Offline delivery
does not create a room or wait for a rider to reconnect.

## REST

All paths below are under `/v1`. Only active trip members can read signals.
Creation and extension require an active/stay trip. A rider can modify only
their own signals. Resolution remains available after trip completion.

### Create

`POST /trips/{tripId}/sos`

```json
{"clientMessageId":"<uuid>","sosType":"breakdown","durationSeconds":null}
```

- Types: `breakdown`, `accident`, `health`.
- Omitted/null duration uses the default for the type; zero/negative is invalid.
- The server supplies `userId`, `startAt`, and `endAt` in UTC.
- A new operation replaces the rider's previous open SOS and retains that row.
- HTTP 201 means created; HTTP 200 means the same operation was replayed.
- Retrying the same operation does not renew its lifetime or reopen a closed SOS.
- Reusing the operation UUID with a different normalized type/duration is a 409.

### Resolve or extend

`PATCH /trips/{tripId}/sos/{sosId}`

```json
{"action":"resolve","expectedVersion":1}
```

```json
{"action":"extend","expectedVersion":1,"durationSeconds":300}
```

Extension adds time to the existing `endAt`. Remaining lifetime cannot exceed
the configured maximum. Omitted/null duration uses the type's default. An
expired/closed SOS cannot be extended. A stale version returns 409, preventing
retry from extending twice. Resolving an already resolved row is idempotent.
Resolution retains history; there is no destructive delete endpoint.

### List

`GET /trips/{tripId}/sos?status=active&limit=50&offset=0`

Omit status for history, or filter `active`, `expired`, `resolved`, `replaced`.
The response is `{items: [], limit, offset}`, newest start time first. Limit is
1–100 (default 50); offset is 0–10000.

Expiration follows `endAt` even when no room or worker is running. History can
therefore show an expired row without a persisted `closedAt`. Expired does not
mean the incident was resolved. A subsequent replacement closes an expired
open row with reason `expired`.

## WebSocket and recovery

The server sends `tracking.sos.changed` with `{eventId, sos}`. `sos` contains
`id`, `tripId`, `userId`, `sosType`, `version`, `startAt`, `endAt`, `status`,
and optional `closedAt`, `closeReason`.

- Version is scoped to `(tripId, userId)`, including replacements. Ignore lower
  versions. An expiration notification may have the same version: it reflects
  the existing `endAt`, rather than a new REST mutation.
- Outbox delivery reloads latest committed state and may coalesce intermediate
  changes. A room drops duplicate/older versions before updating or broadcasting.
- `tracking.snapshot.sos` maps user UUIDs to active signals, including riders
  who have not joined WS. Clients replace this map when applying a snapshot.
- Room initialization loads latest database state after checkpoint restoration.
  Join/resync also refresh asynchronously to cover a change during initialization.
- Ticks remove expired signals from the active view and notify connected clients
  once. Disconnect, GPS, deviation and stay mode do not renew or resolve SOS.
- Checkpoints retain latest state/version markers, never an unbounded history.
- `PublishToRoom(..., ApplyToModule: true)` applies trusted server state on the
  room goroutine before broadcast. Client WS frames cannot enter that callback.
- Outbox completion acknowledges handoff, not receipt by every socket. Clients
  use REST/snapshots to recover after disconnect.

## Configuration and migration

| Environment variable | Default seconds |
|---|---:|
| `SOS_BREAKDOWN_TTL_SECONDS` | 900 |
| `SOS_ACCIDENT_TTL_SECONDS` | 1800 |
| `SOS_HEALTH_TTL_SECONDS` | 900 |
| `SOS_MAX_TTL_SECONDS` | 86400 |

All values must be positive. Defaults must fit the maximum, which cannot exceed
86400 seconds. Invalid configuration fails server startup. Run the existing
database migration command before deploying; AutoMigrate creates `tracking_sos`
with operation/version uniqueness, time checks, and one open row per trip/rider.
