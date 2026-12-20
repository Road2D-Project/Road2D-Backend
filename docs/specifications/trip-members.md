# Trip membership

A trip is its own roster. It does not store a `groupId`, and deleting a standing group does not look at trips.

The invite token is never returned on the trip payload. `POST /trips/{tripId}/invite-link` mints it. The seeder prints that token next to the rest of the trip.

## Create

`POST /trips`

The caller becomes the leader. `memberUserIds` is required and those accounts are seated immediately as members. Each id besides the caller must already be an accepted friend. Optional `mainBranch` is the response of `POST /planning/preview`. That reviewed location route becomes the trip's initial main branch.

`idempotencyKey` is a client UUID, unique per owner. The wizard keeps that same key across reload and back. The same key and the same trip (name, note, times, type, visibility, seated members, reviewed main branch) returns the existing trip with 200 and does not insert again. The same key with a different body returns 409. A new attempt needs a new key. The invite token is still only the join link.

`tripType` freezes `memberLimit`. Today only `bronze` has a policy: 15 seats, counting the leader. `silver`, `gold`, and `diamond` are reserved names; creating or forking them returns 400 until a subscription policy sets their cap. `PATCH /trips/{tripId}` can change name, note, times, and `visibility`. It cannot change `tripType` or `memberLimit`.

`visibility=true` lets any authenticated user read `GET /trips/{tripId}`, including after recruitment closes. `GET /trips/public` is the discovery list: it only returns public trips in `planning` with active membership below `memberLimit`. Those predicates apply before the 50-row limit. `visibility=false` keeps trip details hidden from everyone except active members; non-members get 404.

The detail response includes `origin` and `destination` from the main branch ordered by stop order (null before routing). It adds `activeMemberCount`, `myMembershipStatus` (null if the caller has no membership row), and `canRequestJoin`. The latter describes the public join-by-id action: true only for a public planning trip with room, when the caller has no row or a left/rejected/kicked row. Pending, invited and active callers receive false. This is an advisory snapshot; writes check again under the trip lock. Invite tokens and conversation access are never granted through discovery.

## Adding someone later

Joining later needs staff approval or a staff invitation. An invitee must consent before receiving a seat.

| Path | Who calls it | First status | Who finishes it |
| --- | --- | --- | --- |
| Public trip `POST /trips/{tripId}/join` | The person browsing a public trip | `pending` | Leader/admin approval activates them |
| Invite link `POST /trips/join/{token}` | The person with the link | `pending` | Leader or admin `POST /trips/{tripId}/join-requests/{userId}?action=accept` |
| Member invite `POST /trips/{tripId}/invite/{userId}` | Any active member | `pending` | Staff approval changes it to `invited`; the invitee then accepts |
| Leader or admin invite | Leader or admin | `invited` | The invitee `POST /trips/{tripId}/invitations?action=accept` |

All membership mutations require `planning`. Locked, active, stay and completed trips return 409. Public join-by-id returns 404 for private/missing trips. A valid invite link can open a pending request for either a public or a private planning trip.

Pending and invited rows do not reserve seats. Sending an invitation/request, approving a suggestion, accepting an invitation and approving a self-request refuse with 409 when the active roster is already at `memberLimit`. Rejection while planning is allowed even if the trip is full. A left, rejected, or kicked row is reused instead of inserting a second membership. Reusing it for a self-request clears the previous inviter, so staff approval activates the applicant directly.

Every admission operation locks the parent trip before reading current role, membership, token/visibility and capacity. The decision, membership write and chat outbox event share one PostgreSQL transaction. Concurrent requests cannot consume the same final seat; repeated acceptance cannot overwrite an already-decided row. Staff roles are checked again inside the transaction rather than relying on the HTTP role cache.

`GET /trips/invitations` is the caller's invited rows. `GET /trips/{tripId}/join-requests` is the pending queue.

## Edit, kick, leave

- `PATCH /trips/{tripId}/members/{userId}` — nickname is only your own. The leader may set another member's role to `admin` or `member`. Leadership is not assigned here.
- `DELETE /trips/{tripId}/members/{userId}` — leader or admin kicks. Nobody kicks the leader. An admin does not kick another admin. The row stays `kicked`.
- `POST /trips/{tripId}/leave` — a leader's seat moves to the earliest-joined admin, otherwise the earliest-joined member. The last person deletes the trip instead.

## Fork

`POST /trips/{tripId}/fork`

Any active member may fork. The caller is the leader of the new trip. Other active members are copied as members, unless their ids are in `excludeUserIds`. The caller cannot be dropped. Omitted name, note, times, type, and visibility are copied from the source. The new `memberLimit` is computed from the new trip's type, not sent by the client. If the copied roster does not fit, exclude more people. The route graph is not copied; the new trip starts with an empty draft branch.

## Implementation status

### Friend system

Create rejects a member who is not an accepted friend of the caller. A later invite by user id does not check that yet.

### Trip chat foundation

Creating or forking a trip now creates one conversation in the same database
transaction as the trip, roster, and initial branches. Retrying trip creation
returns the existing trip without adding another conversation. Forking creates
an independent, empty conversation. Migration backfills existing trips.

Chat membership will derive from active `trip_members`; there is no duplicate
chat roster to synchronize on invitations, approvals, kick, or leave. This also
keeps the feature independent of the legacy group module.

Active members can now list their conversations with `GET /conversations`, read
one summary with `GET /conversations/{conversationId}`, and page its history with
`GET /conversations/{conversationId}/messages`. Conversation IDs are exposed only
through these authorized chat reads; public trip discovery grants no chat access.
History reads do not mark messages read. Active members can create text/reply
messages, edit their own text with `expectedRevision`, and tombstone their own
messages. Leaders/admins can also tombstone another member's text. Repeated
`clientMessageId` requests return the existing message; a changed request body
with the same key returns 409, and a stale edit revision also returns 409.

`PUT /conversations/{conversationId}/read` monotonically advances the caller's
`lastReadSeq`. `PATCH /conversations/{conversationId}/preferences` accepts a future
`mutedUntil` timestamp or null to unmute; it does not mark messages read. Both
return an authoritative summary. Writes and their outbox event commit together;
read/preference events are addressed only to that caller.

`GET /conversations/{conversationId}/events?afterEventSeq=...` replays seven days
of public/own events. It returns 410 with `syncRequired` and sequence bounds for
an expired cursor. Internal cleanup jobs and other users' private events are
excluded. Apply the normal migration command before running this version: the
outbox now includes nullable recipient metadata. Outbox dispatch, socket delivery,
and live revocation remain subsequent implementation steps.


## Optional introduction

Both `POST /trips/{tripId}/join` and `POST /trips/join/{token}` accept an optional JSON body `{ "message": "Please let me join" }`. Omit the body or send `{}` for an empty introduction. Text is trimmed and limited to 500 Unicode characters; null, non-text, unknown fields and multiple JSON documents are rejected. The same body is supported by `POST /groups/{groupId}/join`.

Trip/Group pending-request lists include the introduction only for reviewing staff. Public/member rosters and trip cards omit it. A new self-request replaces the old message; a reused direct invitation clears it. It is membership metadata and does not create a chat message.
